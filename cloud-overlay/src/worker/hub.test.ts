import {describe, expect, it} from 'vitest';
import {LiveFlowUserHub} from './hub';

describe('LiveFlow media relay', () => {
  it('relays a ranged video request through the active publisher', async () => {
    let hub: LiveFlowUserHub;
    const publisher = {
      deserializeAttachment: () => ({role: 'publisher'}),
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
    const response = await hub.fetch(new Request(`https://overlay.example/waletagensi/media/video/${asset}`, {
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
    const response = await hub.fetch(new Request(`https://overlay.example/waletagensi/media/video/${asset}`));
    expect(response.status).toBe(503);
    expect(await response.text()).toContain('publisher is offline');
  });

  it('assembles a complete Picture/GIF response from bounded publisher chunks', async () => {
    let hub: LiveFlowUserHub;
    const requests: Array<{requestId: string; kind: string; range: string}> = [];
    const publisher = {
      deserializeAttachment: () => ({role: 'publisher'}),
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
    const response = await hub.fetch(new Request(`https://overlay.example/waletagensi/media/picture/${asset}`));

    expect(response.status).toBe(200);
    expect(response.headers.get('Content-Type')).toBe('image/gif');
    expect(requests.map((request) => [request.kind, request.range])).toEqual([
      ['picture', ''], ['picture', 'bytes=3-'],
    ]);
    expect(new TextDecoder().decode(await response.arrayBuffer())).toBe('GIF89a');
  });
});

describe('LiveFlow Screen status', () => {
  it('forwards browser playback state to the publisher', () => {
    const publisherMessages: Array<Record<string, unknown>> = [];
    const publisher = {send: (message: string) => publisherMessages.push(JSON.parse(message) as Record<string, unknown>)};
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
    const publisher = {deserializeAttachment: () => ({role: 'publisher'})};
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

    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({type: 'overlay.job', screen: '3', job: {id: 'job-1'}}));
    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({type: 'goal.update', metric: 'LIKES', goal: {current: 4, target: 10}}));
    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({type: 'widget.config', widget: {kind: 'CHAT', active: true}}));

    expect(messages.screen.at(-1)).toMatchObject({type: 'overlay.job', screen: 3, job: {id: 'job-1'}});
    expect(messages.goal.at(-1)).toMatchObject({type: 'goal.state', metric: 'likes'});
    expect(messages.widget.at(-1)).toMatchObject({type: 'widget.state', kind: 'chat', active: true});

    const counts = Object.fromEntries(Object.entries(messages).map(([key, value]) => [key, value.length]));
    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({type: 'overlay.job', screen: 9, job: {id: 'job-2'}}));
    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({type: 'goal.update', metric: 'unknown', goal: {current: 5}}));
    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({type: 'widget.config', widget: {kind: 'unknown', active: true}}));
    expect(Object.fromEntries(Object.entries(messages).map(([key, value]) => [key, value.length]))).toEqual(counts);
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
    const publisher = {deserializeAttachment: () => ({role: 'publisher'})};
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
    const sendEvent = (widgets: string[], event: Record<string, unknown>) => hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({
      type: 'widget.event', sessionId: 'publisher-1', sequence: messages.chat.length + 1,
      widgets,
      event: {providerMessageId: crypto.randomUUID(), sessionId: 'stream-1', receivedAt: '2026-07-20T10:00:00Z', user: {uniqueId: 'naya', nickname: 'Naya'}, ...event},
    }));

    await sendEvent(['chat'], {trigger: 'chat', comment: 'Halo LIVE!'});
    expect([messages.chat.length, messages.gift.length, messages.gifter.length, messages.liker.length]).toEqual([1, 0, 0, 0]);
    await sendEvent(['gift-feed', 'top-gifter'], {trigger: 'gift-specific', giftFinal: true, giftName: 'Rose', giftCount: 2, giftCoins: 20});
    expect([messages.chat.length, messages.gift.length, messages.gifter.length, messages.liker.length]).toEqual([1, 1, 1, 0]);
    await sendEvent(['top-liker'], {trigger: 'likes', likeCount: 35});
    expect([messages.chat.length, messages.gift.length, messages.gifter.length, messages.liker.length]).toEqual([1, 1, 1, 1]);

    expect(messages.chat.at(-1)?.entries).toEqual([expect.objectContaining({username: 'naya', text: 'Halo LIVE!'})]);
    expect(messages.gift.at(-1)?.entries).toEqual([expect.objectContaining({giftName: 'Rose', giftCount: 2, giftCoins: 20})]);
    expect(messages.gifter.at(-1)?.entries).toEqual([expect.objectContaining({username: 'naya', value: 20})]);
    expect(messages.liker.at(-1)?.entries).toEqual([expect.objectContaining({username: 'naya', value: 35})]);
  });

  it('does not store or broadcast events for a non-active widget', async () => {
    const stored = new Map<string, unknown>();
    const chatMessages: Array<Record<string, unknown>> = [];
    const chatSubscriber = {send: (message: string) => chatMessages.push(JSON.parse(message) as Record<string, unknown>)};
    const publisher = {deserializeAttachment: () => ({role: 'publisher'})};
    const state = {
      storage: {
        get: (key: string) => Promise.resolve(stored.get(key)),
        put: (key: string, value: unknown) => {stored.set(key, value); return Promise.resolve();},
      },
      getWebSockets: (tag: string) => tag === 'widget:chat' ? [chatSubscriber] : [],
    };
    const hub = new LiveFlowUserHub(state as unknown as DurableObjectState);

    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({type: 'widget.config', widget: {kind: 'chat', active: false}}));
    expect(chatMessages.at(-1)).toMatchObject({kind: 'chat', active: false, entries: []});
    const broadcastsAfterDisable = chatMessages.length;

    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({
      type: 'widget.event', widgets: ['chat'], event: {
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
    const publisher = {deserializeAttachment: () => ({role: 'publisher'})};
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
    const publisher = {deserializeAttachment: () => ({role: 'publisher'})};
    const state = {
      storage: {
        get: (key: string) => Promise.resolve(stored.get(key)),
        put: (key: string, value: unknown) => {stored.set(key, value); return Promise.resolve();},
      },
      getWebSockets: (tag: string) => tag === 'widget:top-gifter' ? [{send: (message: string) => messages.push(JSON.parse(message) as Record<string, unknown>)}] : [],
    };
    const hub = new LiveFlowUserHub(state as unknown as DurableObjectState);

    await hub.webSocketMessage(publisher as unknown as WebSocket, JSON.stringify({
      type: 'widget.snapshot', sessionId: 'publisher-1', sequence: 7, snapshot: {kind: 'top-gifter', entries: [
        {id: 'rank-1', username: 'naya', nickname: 'Naya', avatarUrl: 'https://example.com/naya.jpg', value: 1250},
        {id: 'rank-2', username: 'raka', nickname: 'Raka', avatarUrl: 'https://example.com/raka.jpg', value: 700},
      ]},
    }));

    expect(messages.at(-1)).toMatchObject({kind: 'top-gifter', sessionId: 'publisher-1', sequence: 7, entries: [
      expect.objectContaining({username: 'naya', value: 1250}),
      expect.objectContaining({username: 'raka', value: 700}),
    ]});
  });
});
