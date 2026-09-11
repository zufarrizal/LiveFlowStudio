import {afterEach, describe, expect, it, vi} from 'vitest';
import {LiveFlowUserHub, publisherConnectionLifetimeMs, publisherReconnectCloseCode, publisherReconnectCloseReason, publisherReplacedCloseCode, publisherReplacedCloseReason} from './hub';
import type {WorkerWebSocketRoute} from './route';

type PublisherRoute = Extract<WorkerWebSocketRoute, {kind: 'publisher'}>;
type TestHub = {acceptSocket: (socket: WebSocket, route: PublisherRoute, publisherSessionID?: string) => Promise<void>};

const activePublisherAttachment = () => ({role: 'publisher', expiresAt: Number.MAX_SAFE_INTEGER});

afterEach(() => {
  vi.restoreAllMocks();
});

describe('LiveFlow media relay', () => {
  it('relays a ranged video request through the active publisher', async () => {
    let hub: LiveFlowUserHub;
    const publisher = {
      deserializeAttachment: activePublisherAttachment,
      send: (encoded: string) => {
        const request = JSON.parse(encoded) as {type: string; requestId: string; range: string};
        expect(request.type).toBe('media.request');
        expect(request.range).toBe('bytes=0-2');
        queueMicrotask(() => void hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({
          type: 'media.response', requestId: request.requestId, status: 206,
          contentType: 'video/mp4', contentRange: 'bytes 0-2/10', data: 'AQID',
        })));
      },
    };
    const state = {getWebSockets: (tag: string) => tag === 'publisher' ? [publisher] : []};
    hub = new LiveFlowUserHub(state as unknown as DurableObjectState);
    const asset = `${'a'.repeat(64)}.mp4`;
    const response = await hub.fetch(new Request(`https://overlay.example/48372615/media/video/${asset}`, {
      headers: {Range: 'bytes=0-2'},
    }));

    expect(response.status).toBe(206);
    expect(response.headers.get('Content-Range')).toBe('bytes 0-2/10');
    expect([...new Uint8Array(await response.arrayBuffer())]).toEqual([1, 2, 3]);
  });

  it('returns an explicit offline response when no publisher is connected', async () => {
    const state = {getWebSockets: () => []};
    const hub = new LiveFlowUserHub(state as unknown as DurableObjectState);
    const asset = `${'b'.repeat(64)}.mp4`;
    const response = await hub.fetch(new Request(`https://overlay.example/48372615/media/video/${asset}`));
    expect(response.status).toBe(503);
    expect(await response.text()).toContain('publisher is offline');
  });

  it('assembles a complete Picture/GIF response from bounded publisher chunks', async () => {
    let hub: LiveFlowUserHub;
    const requests: Array<{requestId: string; kind: string; range: string}> = [];
    const publisher = {
      deserializeAttachment: activePublisherAttachment,
      send: (encoded: string) => {
        const request = JSON.parse(encoded) as {requestId: string; kind: string; range: string};
        requests.push(request);
        const first = request.range === '';
        queueMicrotask(() => void hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({
          type: 'media.response', requestId: request.requestId, status: 206,
          contentType: 'image/gif', contentRange: first ? 'bytes 0-2/6' : 'bytes 3-5/6',
          data: first ? 'R0lG' : 'ODlh',
        })));
      },
    };
    const state = {getWebSockets: (tag: string) => tag === 'publisher' ? [publisher] : []};
    hub = new LiveFlowUserHub(state as unknown as DurableObjectState);
    const asset = `${'c'.repeat(64)}.gif`;
    const response = await hub.fetch(new Request(`https://overlay.example/48372615/media/picture/${asset}`));

    expect(response.status).toBe(200);
    expect(response.headers.get('Content-Type')).toBe('image/gif');
    expect(requests.map((request) => [request.kind, request.range])).toEqual([
      ['picture', ''], ['picture', 'bytes=3-'],
    ]);
    expect(new TextDecoder().decode(await response.arrayBuffer())).toBe('GIF89a');
  });

  it('rejects media requests through an expired publisher connection', async () => {
    const closes: Array<[number, string]> = [];
    const publisher = {
      deserializeAttachment: () => ({role: 'publisher', expiresAt: 999}),
      close: (code: number, reason: string) => closes.push([code, reason]),
    };
    vi.spyOn(Date, 'now').mockReturnValue(1_000);
    const state = {getWebSockets: (tag: string) => tag === 'publisher' ? [publisher] : []};
    const hub = new LiveFlowUserHub(state as unknown as DurableObjectState);
    const asset = `${'d'.repeat(64)}.mp4`;

    const response = await hub.fetch(new Request(`https://overlay.example/48372615/media/video/${asset}`));

    expect(response.status).toBe(503);
    expect(closes).toEqual([[1008, 'Publisher authorization expired; reconnect.']]);
  });
});

describe('LiveFlow publisher connection lifetime', () => {
  it('stores a server deadline and gives a reconnect a fresh five-minute lifetime', async () => {
    type Attachment = {role: 'publisher'; expiresAt: number; publisherSessionId: string};
    type TestSocket = {
      attachment?: Attachment;
      closes: Array<[number, string]>;
      deserializeAttachment: () => Attachment | undefined;
      serializeAttachment: (attachment: Attachment) => void;
      send: () => void;
      close: (code: number, reason: string) => void;
    };
    let publishers: TestSocket[] = [];
    const makeSocket = (): TestSocket => {
      const socket: TestSocket = {
        closes: [],
        deserializeAttachment: () => socket.attachment,
        serializeAttachment: (attachment) => { socket.attachment = attachment; },
        send: () => undefined,
        close: (code, reason) => {
          socket.closes.push([code, reason]);
          publishers = publishers.filter((candidate) => candidate !== socket);
        },
      };
      return socket;
    };
    const state = {
      getWebSockets: (tag: string) => tag === 'publisher' ? publishers : [],
      acceptWebSocket: (socket: TestSocket, tags: string[]) => {
        if (tags.includes('publisher')) publishers.push(socket);
      },
    };
    const hub = new LiveFlowUserHub(state as unknown as DurableObjectState);
    // The test intentionally exercises the private socket admission boundary.
    const testHub = hub as unknown as TestHub;
    const first = makeSocket();
    vi.spyOn(Date, 'now').mockReturnValue(1_000_000);

    await testHub.acceptSocket(first as unknown as WebSocket, {kind: 'publisher', overlayID: '48372615'}, 'runtime-one');
    expect(first.attachment).toEqual({role: 'publisher', expiresAt: 1_000_000 + publisherConnectionLifetimeMs, publisherSessionId: 'runtime-one'});

    vi.mocked(Date.now).mockReturnValue(1_240_000);
    const replacement = makeSocket();
    await testHub.acceptSocket(replacement as unknown as WebSocket, {kind: 'publisher', overlayID: '48372615'}, 'runtime-two');

    expect(first.closes).toEqual([[publisherReplacedCloseCode, publisherReplacedCloseReason]]);
    expect(replacement.attachment).toEqual({role: 'publisher', expiresAt: 1_240_000 + publisherConnectionLifetimeMs, publisherSessionId: 'runtime-two'});

    const reconnect = makeSocket();
    await testHub.acceptSocket(reconnect as unknown as WebSocket, {kind: 'publisher', overlayID: '48372615'}, 'runtime-two');
    expect(replacement.closes).toEqual([[publisherReconnectCloseCode, publisherReconnectCloseReason]]);
    expect(reconnect.attachment).toEqual({role: 'publisher', expiresAt: 1_240_000 + publisherConnectionLifetimeMs, publisherSessionId: 'runtime-two'});
  });

  it.each([
    ['heartbeat', {type: 'ping'}],
    ['publisher message', {type: 'widget.config', widget: {kind: 'chat', active: true}}],
  ])('closes an expired publisher before processing its %s', (_label, payload) => {
    const sent: string[] = [];
    const closes: Array<[number, string]> = [];
    const publisher = {
      deserializeAttachment: () => ({role: 'publisher', expiresAt: 1_000}),
      send: (message: string) => sent.push(message),
      close: (code: number, reason: string) => closes.push([code, reason]),
    };
    vi.spyOn(Date, 'now').mockReturnValue(1_000);
    const hub = new LiveFlowUserHub({} as DurableObjectState);

    hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify(payload));

    expect(sent).toEqual([]);
    expect(closes).toEqual([[1008, 'Publisher authorization expired; reconnect.']]);
  });

  it('keeps subscriber heartbeats independent from the publisher lifetime', () => {
    const sent: Array<Record<string, unknown>> = [];
    const closes: Array<[number, string]> = [];
    const subscriber = {
      deserializeAttachment: () => ({role: 'goal', metric: 'likes'}),
      send: (message: string) => sent.push(JSON.parse(message) as Record<string, unknown>),
      close: (code: number, reason: string) => closes.push([code, reason]),
    };
    vi.spyOn(Date, 'now').mockReturnValue(Number.MAX_SAFE_INTEGER);
    const hub = new LiveFlowUserHub({} as DurableObjectState);

    hub.webSocketMessage(subscriber as unknown as WebSocket, JSON.stringify({type: 'ping'}));

    expect(sent).toEqual([{type: 'pong'}]);
    expect(closes).toEqual([]);
  });
});

describe('LiveFlow Screen status', () => {
  it('forwards browser playback state to the publisher', () => {
    const publisherMessages: Array<Record<string, unknown>> = [];
    const publisher = {
      deserializeAttachment: activePublisherAttachment,
      send: (message: string) => publisherMessages.push(JSON.parse(message) as Record<string, unknown>),
    };
    let attachment = {role: 'screen', screen: 3, status: 'ready', queueDepth: 0};
    const screen = {
      deserializeAttachment: () => attachment,
      serializeAttachment: (next: typeof attachment) => { attachment = next; },
    };
    const state = {getWebSockets: (tag: string) => tag === 'publisher' ? [publisher] : tag === 'screen:3' ? [screen] : []};
    const hub = new LiveFlowUserHub(state as unknown as DurableObjectState);

    hub.webSocketMessage(screen as unknown as WebSocket, JSON.stringify({type: 'screen.state', status: 'playing', queueDepth: 2}));

    expect(publisherMessages.at(-1)).toEqual({
      type: 'screen.status', screen: 3, status: 'playing', queueDepth: 2, subscribers: 1,
    });
  });
});

describe('LiveFlow publisher target validation', () => {
  it('normalizes supported targets and ignores unsupported targets', async () => {
    const stored = new Map<string, unknown>();
    const messages: Record<string, Array<Record<string, unknown>>> = {screen: [], goal: [], widget: []};
    const subscriber = (target: keyof typeof messages) => ({
      send: (message: string) => messages[target].push(JSON.parse(message) as Record<string, unknown>),
    });
    const publisher = {deserializeAttachment: activePublisherAttachment};
    const sockets: Record<string, unknown[]> = {
      'screen:3': [subscriber('screen')], 'goal:likes': [subscriber('goal')], 'widget:chat': [subscriber('widget')],
    };
    const state = {
      storage: {
        get: (key: string) => Promise.resolve(stored.get(key)),
        put: (key: string, value: unknown) => {stored.set(key, value); return Promise.resolve();},
      },
      getWebSockets: (tag: string) => sockets[tag] ?? [],
    };
    const hub = new LiveFlowUserHub(state as unknown as DurableObjectState);

    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({
      type: 'stream.activate', roomId: 'room-1', sessionId: 'publisher-1', sequence: 1, goals: {},
    }));
    for (const target of Object.values(messages)) target.length = 0;

    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({type: 'overlay.job', roomId: 'room-1', screen: '3', job: {id: 'job-1'}}));
    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({type: 'goal.update', roomId: 'room-1', metric: 'LIKES', goal: {current: 4, target: 10}}));
    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({type: 'widget.config', widget: {kind: 'CHAT', active: true}}));

    expect(messages.screen.at(-1)).toMatchObject({type: 'overlay.job', screen: 3, job: {id: 'job-1'}});
    expect(messages.goal.at(-1)).toMatchObject({type: 'goal.state', metric: 'likes'});
    expect(messages.widget.at(-1)).toMatchObject({type: 'widget.state', kind: 'chat', active: true});

    const counts = Object.fromEntries(Object.entries(messages).map(([key, value]) => [key, value.length]));
    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({type: 'overlay.job', roomId: 'room-1', screen: 9, job: {id: 'job-2'}}));
    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({type: 'goal.update', roomId: 'room-1', metric: 'unknown', goal: {current: 5}}));
    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({type: 'widget.config', widget: {kind: 'unknown', active: true}}));
    expect(Object.fromEntries(Object.entries(messages).map(([key, value]) => [key, value.length]))).toEqual(counts);
  });
});

describe('LiveFlow TikTok room isolation', () => {
  it('preserves one room on reconnect, resets a new room, and rejects stale updates', async () => {
    const stored = new Map<string, unknown>();
    const goalMessages: Array<Record<string, unknown>> = [];
    const chatMessages: Array<Record<string, unknown>> = [];
    const screenMessages: Array<Record<string, unknown>> = [];
    const publisherMessages: Array<Record<string, unknown>> = [];
    const publisher = {
      deserializeAttachment: activePublisherAttachment,
      send: (message: string) => publisherMessages.push(JSON.parse(message) as Record<string, unknown>),
    };
    const sockets: Record<string, unknown[]> = {
      'goal:likes': [{send: (message: string) => goalMessages.push(JSON.parse(message) as Record<string, unknown>)}],
      'widget:chat': [{send: (message: string) => chatMessages.push(JSON.parse(message) as Record<string, unknown>)}],
      'screen:1': [{send: (message: string) => screenMessages.push(JSON.parse(message) as Record<string, unknown>)}],
    };
    const state = {
      storage: {
        get: (key: string) => Promise.resolve(stored.get(key)),
        put: (key: string, value: unknown) => {stored.set(key, value); return Promise.resolve();},
      },
      getWebSockets: (tag: string) => sockets[tag] ?? [],
    };
    const hub = new LiveFlowUserHub(state as unknown as DurableObjectState);
    const activate = (roomId: string, current: number, sequence: number) => hub.webSocketMessage(
      publisher as unknown as WebSocket,
      JSON.stringify({
        type: 'stream.activate', roomId, sessionId: 'publisher-1', sequence,
        goals: {likes: {metric: 'likes', current, target: 100}},
      }),
    );

    await activate('room-1', 5, 1);
    goalMessages.length = 0;
    chatMessages.length = 0;
    screenMessages.length = 0;
    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({
      type: 'widget.event', roomId: 'room-1', sessionId: 'publisher-1', sequence: 2,
      widgets: ['chat'], event: {
        trigger: 'chat', comment: 'preserved', sessionId: 'room-1', providerMessageId: 'chat-1',
        user: {uniqueId: 'naya', nickname: 'Naya'},
      },
    }));
    expect(chatMessages.at(-1)?.entries).toEqual([expect.objectContaining({text: 'preserved'})]);

    await activate('room-1', 6, 3);
    expect(screenMessages).toHaveLength(0);
    expect(stored.get('widgets')).toMatchObject({roomId: 'room-1', chats: [expect.objectContaining({text: 'preserved'})]});
    expect(stored.get('goal:likes')).toMatchObject({roomId: 'room-1', goal: {current: 6}});

    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({
      type: 'goal.update', roomId: 'room-old', sessionId: 'publisher-old', sequence: 99,
      metric: 'likes', goal: {metric: 'likes', current: 99, target: 100},
    }));
    expect(publisherMessages.at(-1)).toMatchObject({type: 'error', code: 'stale_room', roomId: 'room-old', activeRoomId: 'room-1'});
    expect(stored.get('goal:likes')).toMatchObject({goal: {current: 6}});

    await activate('room-2', 0, 4);
    expect(stored.get('activeRoomId')).toBe('room-2');
    expect(stored.get('widgets')).toMatchObject({roomId: 'room-2', chats: []});
    expect(stored.get('goal:likes')).toMatchObject({roomId: 'room-2', goal: {current: 0}});
    expect(screenMessages.at(-1)).toMatchObject({type: 'overlay.clear', screen: 1, roomId: 'room-2'});

    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({
      type: 'stream.end', roomId: 'room-1', sessionId: 'publisher-old', sequence: 100,
      goals: {likes: {metric: 'likes', current: 0, target: 100}},
    }));
    expect(stored.get('activeRoomId')).toBe('room-2');

    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({
      type: 'stream.end', roomId: 'room-2', sessionId: 'publisher-1', sequence: 5,
      goals: {likes: {metric: 'likes', current: 0, target: 100}},
    }));
    expect(stored.get('activeRoomId')).toBe('');
    expect(stored.get('widgets')).toMatchObject({roomId: '', chats: []});
    expect(stored.get('goal:likes')).toMatchObject({roomId: '', goal: {current: 0}});
  });
});

describe('LiveFlow gallery widgets', () => {
  it('builds chat, gift, gifter, and liker state from transient LIVE events', async () => {
    const stored = new Map<string, unknown>();
    const messages: Record<string, Array<Record<string, unknown>>> = {
      chat: [], gift: [], gifter: [], liker: [],
    };
    const subscriber = (target: keyof typeof messages) => ({
      send: (message: string) => messages[target].push(JSON.parse(message) as Record<string, unknown>),
    });
    const publisher = {deserializeAttachment: activePublisherAttachment};
    const sockets: Record<string, unknown[]> = {
      'widget:chat': [subscriber('chat')],
      'widget:gift-feed': [subscriber('gift')],
      'widget:top-gifter': [subscriber('gifter')],
      'widget:top-liker': [subscriber('liker')],
    };
    const state = {
      storage: {
        get: (key: string) => Promise.resolve(stored.get(key)),
        put: (key: string, value: unknown) => {stored.set(key, value); return Promise.resolve();},
      },
      getWebSockets: (tag: string) => sockets[tag] ?? [],
    };
    const hub = new LiveFlowUserHub(state as unknown as DurableObjectState);
    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({
      type: 'stream.activate', roomId: 'stream-1', sessionId: 'publisher-1', sequence: 1, goals: {},
    }));
    for (const target of Object.values(messages)) target.length = 0;
    const sendEvent = (widgets: string[], event: Record<string, unknown>) => hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({
      type: 'widget.event', roomId: 'stream-1', sessionId: 'publisher-1', sequence: messages.chat.length + 2,
      widgets,
      event: {providerMessageId: crypto.randomUUID(), sessionId: 'stream-1', receivedAt: '2026-07-20T10:00:00Z', user: {id: 'user-1', uniqueId: 'naya', nickname: 'Naya'}, ...event},
    }));

    await sendEvent(['chat'], {trigger: 'chat', comment: 'Halo LIVE!'});
    expect([messages.chat.length, messages.gift.length, messages.gifter.length, messages.liker.length]).toEqual([1, 0, 0, 0]);
    await sendEvent(['gift-feed', 'top-gifter'], {trigger: 'gift-specific', giftFinal: true, giftName: 'Rose', giftCount: 2, giftCoins: 20});
    expect([messages.chat.length, messages.gift.length, messages.gifter.length, messages.liker.length]).toEqual([1, 1, 1, 0]);
    await sendEvent(['top-liker'], {trigger: 'likes', likeCount: 35});
    await sendEvent(['top-liker'], {trigger: 'likes', likeCount: 5, user: {id: 'user-1', uniqueId: 'naya-renamed', nickname: 'Naya'}});
    expect([messages.chat.length, messages.gift.length, messages.gifter.length, messages.liker.length]).toEqual([1, 1, 1, 2]);

    expect(messages.chat.at(-1)?.entries).toEqual([expect.objectContaining({username: 'naya', text: 'Halo LIVE!'})]);
    expect(messages.gift.at(-1)?.entries).toEqual([expect.objectContaining({giftName: 'Rose', giftCount: 2, giftCoins: 20})]);
    expect(messages.gifter.at(-1)?.entries).toEqual([expect.objectContaining({username: 'naya', value: 20})]);
    expect(messages.liker.at(-1)?.entries).toEqual([expect.objectContaining({userId: 'user-1', username: 'naya-renamed', value: 40})]);
  });

  it('does not store or broadcast events for a non-active widget', async () => {
    const stored = new Map<string, unknown>();
    const chatMessages: Array<Record<string, unknown>> = [];
    const chatSubscriber = {send: (message: string) => chatMessages.push(JSON.parse(message) as Record<string, unknown>)};
    const publisher = {deserializeAttachment: activePublisherAttachment};
    const state = {
      storage: {
        get: (key: string) => Promise.resolve(stored.get(key)),
        put: (key: string, value: unknown) => {stored.set(key, value); return Promise.resolve();},
      },
      getWebSockets: (tag: string) => tag === 'widget:chat' ? [chatSubscriber] : [],
    };
    const hub = new LiveFlowUserHub(state as unknown as DurableObjectState);

    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({
      type: 'stream.activate', roomId: 'stream-1', sessionId: 'publisher-1', sequence: 1, goals: {},
    }));
    chatMessages.length = 0;

    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({type: 'widget.config', widget: {kind: 'chat', active: false}}));
    expect(chatMessages.at(-1)).toMatchObject({kind: 'chat', active: false, entries: []});
    const broadcastsAfterDisable = chatMessages.length;

    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({
      type: 'widget.event', roomId: 'stream-1', widgets: ['chat'], event: {
        trigger: 'chat', comment: 'should be ignored', sessionId: 'stream-1', providerMessageId: 'chat-1',
        user: {uniqueId: 'naya', nickname: 'Naya'},
      },
    }));

    expect(chatMessages).toHaveLength(broadcastsAfterDisable);
    expect(stored.get('widgets')).toMatchObject({active: {chat: false}, chats: []});
  });

  it('stores non-font appearance settings in the widget state', async () => {
    const stored = new Map<string, unknown>();
    const messages: Array<Record<string, unknown>> = [];
    const publisher = {deserializeAttachment: activePublisherAttachment};
    const state = {
      storage: {
        get: (key: string) => Promise.resolve(stored.get(key)),
        put: (key: string, value: unknown) => {stored.set(key, value); return Promise.resolve();},
      },
      getWebSockets: (tag: string) => tag === 'widget:chat' ? [{send: (message: string) => messages.push(JSON.parse(message) as Record<string, unknown>)}] : [],
    };
    const hub = new LiveFlowUserHub(state as unknown as DurableObjectState);

    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({
      type: 'widget.config',
      widget: {
        kind: 'chat', active: true, font: 'ignored', fontSize: 64,
        textColor: '#abcdef', backgroundColor: 'rgba(1, 2, 3, 0.8)', accentColor: '#123456', maxItems: 12,
      },
    }));

    expect(messages.at(-1)?.appearance).toEqual({
      textColor: '#abcdef', backgroundColor: 'rgba(1, 2, 3, 0.8)', accentColor: '#123456', maxItems: 12,
    });
    expect(messages.at(-1)?.appearance).not.toHaveProperty('font');
    expect(messages.at(-1)?.appearance).not.toHaveProperty('fontSize');
  });

  it('replaces top-gifter with the current TikTok ranking snapshot', async () => {
    const stored = new Map<string, unknown>();
    const messages: Array<Record<string, unknown>> = [];
    const publisher = {deserializeAttachment: activePublisherAttachment};
    const state = {
      storage: {
        get: (key: string) => Promise.resolve(stored.get(key)),
        put: (key: string, value: unknown) => {stored.set(key, value); return Promise.resolve();},
      },
      getWebSockets: (tag: string) => tag === 'widget:top-gifter' ? [{send: (message: string) => messages.push(JSON.parse(message) as Record<string, unknown>)}] : [],
    };
    const hub = new LiveFlowUserHub(state as unknown as DurableObjectState);

    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({
      type: 'stream.activate', roomId: 'stream-1', sessionId: 'publisher-1', sequence: 1, goals: {},
    }));
    messages.length = 0;

    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({
      type: 'widget.snapshot', roomId: 'stream-1', sessionId: 'publisher-1', sequence: 7, snapshot: {kind: 'top-gifter', entries: [
        {id: 'rank-1', username: 'naya', nickname: 'Naya', avatarUrl: 'https://example.com/naya.jpg', value: 1250},
        {id: 'rank-2', username: 'raka', nickname: 'Raka', avatarUrl: 'https://example.com/raka.jpg', value: 700},
      ]},
    }));

    expect(messages.at(-1)).toMatchObject({kind: 'top-gifter', roomId: 'stream-1', sessionId: 'publisher-1', sequence: 7, entries: [
      expect.objectContaining({username: 'naya', value: 1250}),
      expect.objectContaining({username: 'raka', value: 700}),
    ]});
  });
});
