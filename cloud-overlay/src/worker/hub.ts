import {parseGoalMetric, parseScreenNumber, parseWidgetKind} from '../route-validation';
import {widgetKindValues as allWidgetKinds, type GoalMetric, type WidgetAppearance, type WidgetEntry, type WidgetKind, type WidgetState} from '../types';
import {parseWorkerWebSocketRoute, type WorkerWebSocketRoute} from './route';
import {decodeMediaData, parseWorkerMediaRoute, type MediaResponseMessage, type WorkerMediaRoute} from './media';

type SocketAttachment =
  | {role: 'publisher'; expiresAt: number; publisherSessionId?: string}
  | {role: 'goal'; metric: GoalMetric}
  | {role: 'widget'; widget: WidgetKind}
  | {role: 'screen'; screen: number; status: ScreenRuntimeStatus; queueDepth: number};

type ScreenRuntimeStatus = 'ready' | 'queued' | 'playing';

type PublisherMessage = Record<string, unknown> & {type: string};
type RealtimeMetadata = {sessionId?: string; publisherSessionId?: string; roomId: string; sequence?: number};
type GoalStoredState = {goal: Record<string, unknown>} & RealtimeMetadata;
type WidgetStoredState = {
  roomId: string;
  streamSessionId?: string;
  active: Record<WidgetKind, boolean>;
  appearance: Record<WidgetKind, WidgetAppearance>;
  chats: WidgetEntry[];
  gifts: WidgetEntry[];
  gifters: Record<string, WidgetEntry>;
  likers: Record<string, WidgetEntry>;
};
type PendingMediaRequest = {resolve: (response: MediaResponseMessage | null) => void; timer: ReturnType<typeof setTimeout>};
type MediaChunk = {message: MediaResponseMessage; bytes: Uint8Array};

const maximumPictureBytes = 25 * 1024 * 1024;
export const publisherConnectionLifetimeMs = 5 * 60 * 1000;
export const publisherReplacedCloseCode = 4001;
export const publisherReplacedCloseReason = 'This login was replaced by a newer session.';
const publisherExpiredCloseCode = 1008;
const publisherExpiredCloseReason = 'Publisher authorization expired; reconnect.';
export const publisherReconnectCloseCode = 1012;
export const publisherReconnectCloseReason = 'Publisher connection replaced by reconnect.';

function jsonMessage(value: unknown): string {
  return JSON.stringify(value);
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return value != null && typeof value === 'object' && !Array.isArray(value);
}

function emptyWidgetState(roomId = ''): WidgetStoredState {
  return {
    roomId,
    active: {chat: true, 'gift-feed': true, 'top-gifter': true, 'top-liker': true},
    appearance: {
      chat: defaultWidgetAppearance(),
      'gift-feed': defaultWidgetAppearance(),
      'top-gifter': defaultWidgetAppearance(),
      'top-liker': defaultWidgetAppearance(),
    },
    chats: [], gifts: [], gifters: {}, likers: {},
  };
}

function selectedWidgetKinds(value: unknown): WidgetKind[] {
  if (!Array.isArray(value)) return [];
  return value.map(parseWidgetKind).filter((item): item is WidgetKind => item != null);
}

function normalizeWidgetState(value: WidgetStoredState | undefined, roomId = ''): WidgetStoredState {
  const empty = emptyWidgetState(roomId);
  if (!value) return empty;
  const storedAppearance = value.appearance ?? {} as Record<WidgetKind, WidgetAppearance>;
  const storedRoomId = cleanText(value.roomId || value.streamSessionId, 120);
  return {
    ...empty,
    ...value,
    roomId: storedRoomId || roomId,
    streamSessionId: undefined,
    active: {...empty.active, ...(value.active ?? {})},
    appearance: Object.fromEntries(allWidgetKinds.map((kind) => [
      kind,
      normalizeWidgetAppearance(storedAppearance[kind], empty.appearance[kind]),
    ])) as Record<WidgetKind, WidgetAppearance>,
  };
}

function defaultWidgetAppearance(): WidgetAppearance {
  return {textColor: '#ffffff', backgroundColor: 'rgba(15, 18, 24, 0.82)', accentColor: '#e33b6b', maxItems: 8};
}

function safeColor(value: unknown, fallback: string): string {
  const candidate = cleanText(value, 80);
  return /^(?:#[0-9a-f]{6}|rgba?\([\d\s.,%]+\))$/i.test(candidate) ? candidate : fallback;
}

function normalizeWidgetAppearance(value: unknown, fallback = defaultWidgetAppearance()): WidgetAppearance {
  if (!isRecord(value)) return {...fallback};
  const maximum = Number(value.maxItems);
  return {
    textColor: safeColor(value.textColor, fallback.textColor),
    backgroundColor: safeColor(value.backgroundColor, fallback.backgroundColor),
    accentColor: safeColor(value.accentColor, fallback.accentColor),
    maxItems: Number.isFinite(maximum) ? Math.min(20, Math.max(1, Math.trunc(maximum))) : fallback.maxItems,
  };
}

function cleanText(value: unknown, maximum = 200): string {
  return String(value ?? '').trim().slice(0, maximum);
}

function finitePositive(value: unknown): number {
  const parsed = Number(value);
  return Number.isFinite(parsed) ? Math.max(0, Math.trunc(parsed)) : 0;
}

function orderingMetadata(payload: PublisherMessage): RealtimeMetadata {
  const metadata: RealtimeMetadata = {roomId: cleanText(payload.roomId, 120)};
  if (typeof payload.sessionId === 'string' && payload.sessionId.trim()) metadata.sessionId = payload.sessionId.trim();
  if (typeof payload.publisherSessionId === 'string' && payload.publisherSessionId.trim()) metadata.publisherSessionId = payload.publisherSessionId.trim();
  const sequence = Number(payload.sequence);
  if (Number.isSafeInteger(sequence) && sequence >= 0) metadata.sequence = sequence;
  return metadata;
}

export class LiveFlowUserHub implements DurableObject {
  private readonly pendingMedia = new Map<string, PendingMediaRequest>();

  constructor(private readonly state: DurableObjectState) {}

  async fetch(request: Request): Promise<Response> {
    const url = new URL(request.url);
    const mediaRoute = parseWorkerMediaRoute(url.pathname);
    if (mediaRoute) return this.serveMedia(request, mediaRoute);
    if (request.headers.get('Upgrade')?.toLowerCase() !== 'websocket') {
      return new Response('WebSocket upgrade required.', {status: 426});
    }

    const route = parseWorkerWebSocketRoute(url.pathname);
    if (!route) return new Response('Unknown WebSocket route.', {status: 404});

    const pair = new WebSocketPair();
    const [client, server] = Object.values(pair);
    await this.acceptSocket(server, route, url.searchParams.get('publisherSessionId')?.trim() ?? '');
    return new Response(null, {status: 101, webSocket: client});
  }

  webSocketMessage(socket: WebSocket, message: string | ArrayBuffer): void | Promise<void> {
    const attachment = socket.deserializeAttachment() as SocketAttachment | null;
    if (attachment?.role === 'publisher' && !this.publisherIsActive(socket, attachment)) return;
    if (typeof message !== 'string') {
      socket.send(jsonMessage({type: 'error', code: 'binary_not_supported_yet'}));
      return;
    }

    let payload: unknown;
    try {
      payload = JSON.parse(message);
    } catch {
      socket.send(jsonMessage({type: 'error', code: 'invalid_json'}));
      return;
    }
    if (!isRecord(payload) || typeof payload.type !== 'string') {
      socket.send(jsonMessage({type: 'error', code: 'invalid_message'}));
      return;
    }
    if (attachment?.role === 'publisher' && payload.type === 'media.response') {
      this.acceptMediaResponse(payload);
      return;
    }
    if (attachment?.role === 'screen' && payload.type === 'screen.state') {
      this.acceptScreenState(socket, attachment, payload);
      return;
    }
    if (payload.type === 'ping') {
      socket.send(jsonMessage({type: 'pong'}));
      return;
    }
    if (attachment?.role !== 'publisher') {
      socket.send(jsonMessage({type: 'error', code: 'subscriber_read_only'}));
      return;
    }
    return this.handlePublisherMessage(socket, payload as PublisherMessage);
  }

  webSocketClose(socket: WebSocket): void {
    const attachment = socket.deserializeAttachment() as SocketAttachment | null;
    if (attachment?.role === 'screen') this.notifyScreenStatus(attachment.screen, socket);
  }

  webSocketError(): void {}

  private async acceptSocket(socket: WebSocket, route: WorkerWebSocketRoute, publisherSessionID = ''): Promise<void> {
    if (route.kind === 'publisher') {
      for (const existing of this.state.getWebSockets('publisher')) {
        const attachment = existing.deserializeAttachment() as SocketAttachment | null;
        const reconnectingSameRuntime = publisherSessionID !== ''
          && attachment?.role === 'publisher'
          && attachment.publisherSessionId === publisherSessionID;
        existing.close(
          reconnectingSameRuntime ? publisherReconnectCloseCode : publisherReplacedCloseCode,
          reconnectingSameRuntime ? publisherReconnectCloseReason : publisherReplacedCloseReason,
        );
      }
      this.state.acceptWebSocket(socket, ['publisher']);
      socket.serializeAttachment({
        role: 'publisher',
        expiresAt: Date.now() + publisherConnectionLifetimeMs,
        publisherSessionId: publisherSessionID,
      } satisfies SocketAttachment);
      for (let screen = 1; screen <= 8; screen += 1) this.notifyScreenStatus(screen);
      return;
    }

    if (route.kind === 'goal') {
      this.state.acceptWebSocket(socket, [`goal:${route.metric}`]);
      socket.serializeAttachment({role: 'goal', metric: route.metric} satisfies SocketAttachment);
      const activeRoomId = await this.activeRoomId();
      const current = await this.state.storage.get<unknown>(`goal:${route.metric}`);
      if (current !== undefined) {
        const stored = isRecord(current) && isRecord(current.goal)
          ? current as GoalStoredState
          : {goal: current as Record<string, unknown>, roomId: ''};
        if (cleanText(stored.roomId, 120) === activeRoomId) {
          socket.send(jsonMessage({type: 'goal.state', metric: route.metric, ...stored}));
        }
      }
      return;
    }

    if (route.kind === 'widget') {
      this.state.acceptWebSocket(socket, [`widget:${route.widget}`]);
      socket.serializeAttachment({role: 'widget', widget: route.widget} satisfies SocketAttachment);
      const activeRoomId = await this.activeRoomId();
      let stored = normalizeWidgetState(await this.state.storage.get<WidgetStoredState>('widgets'), activeRoomId);
      if (stored.roomId !== activeRoomId) {
        const reset = emptyWidgetState(activeRoomId);
        reset.active = stored.active;
        reset.appearance = stored.appearance;
        stored = reset;
      }
      socket.send(jsonMessage(this.widgetMessage(route.widget, stored)));
      return;
    }

    this.state.acceptWebSocket(socket, [`screen:${route.screen}`]);
    socket.serializeAttachment({role: 'screen', screen: route.screen, status: 'ready', queueDepth: 0} satisfies SocketAttachment);
    this.notifyScreenStatus(route.screen);
  }

  private async handlePublisherMessage(socket: WebSocket, payload: PublisherMessage): Promise<void> {
    switch (payload.type) {
      case 'stream.activate':
        await this.activateRoom(payload.roomId, payload.goals, payload);
        return;
      case 'stream.end':
        await this.endRoom(payload.roomId, payload.goals, payload);
        return;
      case 'goals.sync':
        if (!await this.acceptRoomMessage(socket, payload)) return;
        await this.syncGoals(payload.goals, payload);
        return;
      case 'goal.update':
        if (!await this.acceptRoomMessage(socket, payload)) return;
        await this.updateGoal(payload.metric, payload.goal, payload);
        return;
      case 'overlay.job':
        if (!await this.acceptRoomMessage(socket, payload)) return;
        this.publishScreenJob(payload.screen, payload.job, payload.queueLimit, payload);
        return;
      case 'overlay.clear':
        if (!await this.acceptRoomMessage(socket, payload)) return;
        this.clearScreen(payload.screen, payload);
        return;
      case 'widgets.reset':
        if (!await this.acceptRoomMessage(socket, payload)) return;
        await this.resetWidgets(payload.roomId, orderingMetadata(payload));
        return;
      case 'widgets.config':
        await this.configureWidgets(payload.widgets);
        return;
      case 'widget.config':
        await this.configureWidget(payload.widget);
        return;
      case 'widget.test':
        await this.testWidget(payload.widget);
        return;
      case 'widget.event':
        if (!await this.acceptRoomMessage(socket, payload)) return;
        await this.updateWidgets(payload.event, payload.widgets, payload);
        return;
      case 'widget.snapshot':
        if (!await this.acceptRoomMessage(socket, payload)) return;
        await this.updateWidgetSnapshot(payload.snapshot, payload);
        return;
      default:
        socket.send(jsonMessage({type: 'error', code: 'unknown_message_type'}));
    }
  }

  private async activeRoomId(): Promise<string> {
    const stored = cleanText(await this.state.storage.get<string>('activeRoomId'), 120);
    if (stored) return stored;
    const legacy = await this.state.storage.get<WidgetStoredState>('widgets');
    return cleanText(legacy?.roomId || legacy?.streamSessionId, 120);
  }

  private async acceptRoomMessage(socket: WebSocket, payload: PublisherMessage): Promise<boolean> {
    const roomId = cleanText(payload.roomId, 120);
    const activeRoomId = await this.activeRoomId();
    if (roomId === activeRoomId) return true;
    socket.send(jsonMessage({type: 'error', code: 'stale_room', roomId, activeRoomId}));
    return false;
  }

  private async activateRoom(roomValue: unknown, goals: unknown, source: PublisherMessage): Promise<void> {
    const roomId = cleanText(roomValue, 120);
    if (!roomId) return;
    const previousRoomId = await this.activeRoomId();
    const changed = previousRoomId !== roomId;
    await this.state.storage.put('activeRoomId', roomId);
    const metadata = orderingMetadata(source);
    if (changed) {
      await this.resetWidgets(roomId, metadata);
      this.clearAllScreens(source);
    }
    await this.syncGoals(goals, source);
  }

  private async endRoom(roomValue: unknown, goals: unknown, source: PublisherMessage): Promise<void> {
    const roomId = cleanText(roomValue, 120);
    if (!roomId || roomId !== await this.activeRoomId()) return;
    await this.state.storage.put('activeRoomId', '');
    const endedSource = {...source, roomId: ''} as PublisherMessage;
    await this.syncGoals(goals, endedSource);
    await this.resetWidgets('', orderingMetadata(endedSource));
    this.clearAllScreens(endedSource);
  }

  private async resetWidgets(roomId: unknown, metadata: RealtimeMetadata = {roomId: cleanText(roomId, 120)}): Promise<void> {
    const current = normalizeWidgetState(await this.state.storage.get<WidgetStoredState>('widgets'));
    const state = emptyWidgetState(cleanText(roomId, 120));
    state.active = current.active;
    state.appearance = current.appearance;
    await this.state.storage.put('widgets', state);
    this.broadcastWidgetStates(state, metadata);
  }

  private async configureWidgets(value: unknown): Promise<void> {
    if (!Array.isArray(value)) return;
    for (const widget of value) await this.configureWidget(widget);
  }

  private async configureWidget(value: unknown): Promise<void> {
    if (!isRecord(value)) return;
    const kind = parseWidgetKind(value.kind);
    if (!kind) return;
    const state = normalizeWidgetState(await this.state.storage.get<WidgetStoredState>('widgets'), await this.activeRoomId());
    const active = value.active !== false;
    if (state.active[kind] !== active) this.clearWidgetState(kind, state);
    state.active[kind] = active;
    state.appearance[kind] = normalizeWidgetAppearance(value, state.appearance[kind]);
    await this.state.storage.put('widgets', state);
    this.broadcast(`widget:${kind}`, this.widgetMessage(kind, state));
  }

  private async testWidget(value: unknown): Promise<void> {
    const kind = parseWidgetKind(value);
    if (!kind) return;
    const state = normalizeWidgetState(await this.state.storage.get<WidgetStoredState>('widgets'), await this.activeRoomId());
    if (!state.active[kind]) return;
    const entry: WidgetEntry = {id: crypto.randomUUID(), username: 'liveflow_test', nickname: 'LiveFlow Test', avatarUrl: ''};
    if (kind === 'chat') entry.text = 'This is a test chat message.';
    else if (kind === 'gift-feed') Object.assign(entry, {giftName: 'Rose', giftCount: 1, giftCoins: 1});
    else entry.value = kind === 'top-gifter' ? 1000 : 5000;
    this.broadcast(`widget:${kind}`, {...this.widgetMessage(kind, state), entries: [entry]});
  }

  private clearWidgetState(kind: WidgetKind, state: WidgetStoredState): void {
    if (kind === 'chat') state.chats = [];
    else if (kind === 'gift-feed') state.gifts = [];
    else if (kind === 'top-gifter') state.gifters = {};
    else state.likers = {};
  }

  private async updateWidgets(eventValue: unknown, widgetValue: unknown, source: PublisherMessage): Promise<void> {
    if (!isRecord(eventValue) || !isRecord(eventValue.user)) return;
    const requested = selectedWidgetKinds(widgetValue);
    if (requested.length === 0) return;
    const trigger = cleanText(eventValue.trigger, 40);
    const roomId = cleanText(source.roomId, 120);
    const eventRoomId = cleanText(eventValue.sessionId, 120);
    if (eventRoomId && eventRoomId !== roomId) return;
    const state = normalizeWidgetState(await this.state.storage.get<WidgetStoredState>('widgets'), roomId);
    if (state.roomId !== roomId) return;

    const widgets = requested.filter((kind) => state.active[kind]);
    if (widgets.length === 0) return;

    const user = eventValue.user;
    const userId = cleanText(user.id, 120);
    const username = cleanText(user.uniqueId, 80) || 'viewer';
    const nickname = cleanText(user.nickname, 100) || username;
    const avatarUrl = cleanText(user.avatarUrl, 1000);
    const id = `${cleanText(eventValue.providerMessageId, 80) || crypto.randomUUID()}`;
    const receivedAt = cleanText(eventValue.receivedAt, 50);
    const base = {id, userId, username, nickname, avatarUrl, receivedAt};
    const viewerKey = userId ? `id:${userId}` : `username:${username.toLowerCase()}`;
    const legacyKey = username.toLowerCase();

    if (widgets.includes('chat') && (trigger === 'chat' || trigger === 'command') && cleanText(eventValue.comment)) {
      state.chats = [{...base, text: cleanText(eventValue.comment, 300)}, ...state.chats].slice(0, 40);
    }
    if ((widgets.includes('gift-feed') || widgets.includes('top-gifter')) && trigger === 'gift-specific' && eventValue.giftFinal === true) {
      const giftCoins = finitePositive(eventValue.giftCoins);
      const giftCount = Math.max(1, finitePositive(eventValue.giftCount));
      if (widgets.includes('gift-feed')) state.gifts = [{...base, giftName: cleanText(eventValue.giftName, 100) || 'Gift', giftCount, giftCoins,
        giftImageUrl: cleanText(eventValue.giftImageUrl, 1000)}, ...state.gifts].slice(0, 30);
      if (widgets.includes('top-gifter')) {
        const current = state.gifters[viewerKey] ?? state.gifters[legacyKey];
        if (viewerKey !== legacyKey) delete state.gifters[legacyKey];
        state.gifters[viewerKey] = {...base, value: (current?.value ?? 0) + giftCoins};
      }
    }
    if (widgets.includes('top-liker') && trigger === 'likes') {
      const current = state.likers[viewerKey] ?? state.likers[legacyKey];
      if (viewerKey !== legacyKey) delete state.likers[legacyKey];
      state.likers[viewerKey] = {...base, value: (current?.value ?? 0) + finitePositive(eventValue.likeCount)};
    }

    await this.state.storage.put('widgets', state);
    const metadata = orderingMetadata(source);
    for (const widget of widgets) this.broadcast(`widget:${widget}`, this.widgetMessage(widget, state, metadata));
  }

  private async updateWidgetSnapshot(value: unknown, source: PublisherMessage): Promise<void> {
    if (!isRecord(value) || !Array.isArray(value.entries)) return;
    const kind = parseWidgetKind(value.kind);
    if (kind !== 'top-gifter' && kind !== 'top-liker') return;
    const roomId = cleanText(source.roomId, 120);
    const state = normalizeWidgetState(await this.state.storage.get<WidgetStoredState>('widgets'), roomId);
    if (state.roomId !== roomId) return;
    if (!state.active[kind]) return;
    const ranking: Record<string, WidgetEntry> = {};
    for (const raw of value.entries.slice(0, 20)) {
      if (!isRecord(raw)) continue;
      const username = cleanText(raw.username, 80);
      const userId = cleanText(raw.userId, 120);
      const total = finitePositive(raw.value);
      if (!username || total <= 0) continue;
      ranking[userId ? `id:${userId}` : `username:${username.toLowerCase()}`] = {
        id: cleanText(raw.id, 120) || crypto.randomUUID(),
        userId,
        username,
        nickname: cleanText(raw.nickname, 100) || username,
        avatarUrl: cleanText(raw.avatarUrl, 1000),
        receivedAt: cleanText(raw.receivedAt, 50),
        value: total,
      };
    }
    if (kind === 'top-gifter') state.gifters = ranking;
    else state.likers = ranking;
    await this.state.storage.put('widgets', state);
    this.broadcast(`widget:${kind}`, this.widgetMessage(kind, state, orderingMetadata(source)));
  }

  private widgetMessage(widget: WidgetKind, state: WidgetStoredState, metadata: RealtimeMetadata = {roomId: state.roomId}): WidgetState & {type: string} & RealtimeMetadata {
    let entries: WidgetEntry[];
    if (widget === 'chat') entries = state.chats;
    else if (widget === 'gift-feed') entries = state.gifts;
    else {
      const ranking = widget === 'top-gifter' ? state.gifters : state.likers;
      entries = Object.values(ranking).sort((left, right) => (right.value ?? 0) - (left.value ?? 0)).slice(0, 20);
    }
    return {type: 'widget.state', kind: widget, active: state.active[widget], appearance: state.appearance[widget], entries, ...metadata};
  }

  private broadcastWidgetStates(state: WidgetStoredState, metadata: RealtimeMetadata = {roomId: state.roomId}): void {
    for (const widget of allWidgetKinds) {
      this.broadcast(`widget:${widget}`, this.widgetMessage(widget, state, metadata));
    }
  }

  private async syncGoals(goals: unknown, source: PublisherMessage): Promise<void> {
    if (!isRecord(goals)) return;
    for (const [metricValue, goal] of Object.entries(goals)) {
      const metric = parseGoalMetric(metricValue);
      if (metric && isRecord(goal)) await this.updateGoal(metric, goal, source);
    }
  }

  private async updateGoal(metricValue: unknown, goal: unknown, source: PublisherMessage): Promise<void> {
    const metric = parseGoalMetric(metricValue);
    if (!metric || !isRecord(goal)) return;
    const metadata = orderingMetadata(source);
    await this.state.storage.put(`goal:${metric}`, {goal, ...metadata} satisfies GoalStoredState);
    this.broadcast(`goal:${metric}`, {type: 'goal.state', metric, goal, ...metadata});
  }

  private publishScreenJob(screenValue: unknown, job: unknown, queueLimitValue: unknown, source: PublisherMessage): void {
    const screen = parseScreenNumber(screenValue);
    if (screen == null || !isRecord(job)) return;
    const queueLimit = typeof queueLimitValue === 'number' && Number.isFinite(queueLimitValue)
      ? Math.max(0, Math.min(1000, Math.trunc(queueLimitValue)))
      : 20;
    this.broadcast(`screen:${screen}`, {
      type: 'overlay.job', screen, job, queueLimit, ...orderingMetadata(source),
    });
  }

  private clearScreen(screenValue: unknown, source: PublisherMessage): void {
    const screen = parseScreenNumber(screenValue);
    if (screen == null) return;
    this.broadcast(`screen:${screen}`, {type: 'overlay.clear', screen, ...orderingMetadata(source)});
  }

  private clearAllScreens(source: PublisherMessage): void {
    for (let screen = 1; screen <= 8; screen += 1) this.clearScreen(screen, source);
  }

  private broadcast(tag: string, payload: unknown): void {
    const message = jsonMessage(payload);
    for (const socket of this.state.getWebSockets(tag)) {
      try {
        socket.send(message);
      } catch {
        socket.close(1011, 'Delivery failed.');
      }
    }
  }

  private acceptScreenState(socket: WebSocket, attachment: Extract<SocketAttachment, {role: 'screen'}>, payload: Record<string, unknown>): void {
    const status = typeof payload.status === 'string' ? payload.status : '';
    if (status !== 'ready' && status !== 'queued' && status !== 'playing') return;
    const queueDepthValue = Number(payload.queueDepth);
    const queueDepth = Number.isFinite(queueDepthValue) ? Math.max(0, Math.min(1000, Math.trunc(queueDepthValue))) : 0;
    socket.serializeAttachment({...attachment, status, queueDepth} satisfies SocketAttachment);
    this.notifyScreenStatus(attachment.screen);
  }

  private notifyScreenStatus(screen: number, excluded?: WebSocket): void {
    const subscribers = this.state.getWebSockets(`screen:${screen}`).filter((socket) => socket !== excluded);
    let status: 'waiting' | ScreenRuntimeStatus = 'waiting';
    let queueDepth = 0;
    for (const subscriber of subscribers) {
      const attachment = subscriber.deserializeAttachment() as SocketAttachment | null;
      if (attachment?.role !== 'screen') continue;
      queueDepth = Math.max(queueDepth, attachment.queueDepth);
      if (attachment.status === 'playing') status = 'playing';
      else if (attachment.status === 'queued' && status !== 'playing') status = 'queued';
      else if (status === 'waiting') status = 'ready';
    }
    const message = jsonMessage({type: 'screen.status', screen, status, queueDepth, subscribers: subscribers.length});
    for (const publisher of this.state.getWebSockets('publisher')) {
      if (!this.publisherIsActive(publisher)) continue;
      try {
        publisher.send(message);
      } catch {
        publisher.close(1011, 'Screen status delivery failed.');
      }
    }
  }

  private async serveMedia(request: Request, route: WorkerMediaRoute): Promise<Response> {
    if (request.method !== 'GET' && request.method !== 'HEAD') {
      return new Response('Method not allowed.', {status: 405, headers: {Allow: 'GET, HEAD'}});
    }
    const publisher = this.activePublisher();
    if (!publisher) return new Response('The LiveFlow Studio publisher is offline.', {status: 503});

    if (route.kind === 'picture' && !request.headers.has('Range')) {
      return this.serveWholePicture(request, publisher, route);
    }

    const result = await this.requestMediaChunk(publisher, route, request.headers.get('Range') ?? '');
    if (result instanceof Response) return result;
    return this.mediaResponse(request.method, result.message, result.bytes);
  }

  private async serveWholePicture(request: Request, publisher: WebSocket, route: WorkerMediaRoute): Promise<Response> {
    const chunks: Uint8Array[] = [];
    let offset = 0;
    let total = 0;
    let contentType = '';

    while (total === 0 || offset < total) {
      const range = offset === 0 ? '' : `bytes=${offset}-`;
      const result = await this.requestMediaChunk(publisher, route, range);
      if (result instanceof Response) return result;

      const {message, bytes} = result;
      contentType ||= message.contentType ?? '';
      if (message.status === 200) {
        if (offset !== 0 || bytes.byteLength > maximumPictureBytes) {
          return new Response('The local picture response was invalid.', {status: 502});
        }
        chunks.push(bytes);
        total = bytes.byteLength;
        offset = total;
        break;
      }

      const parsedRange = parseContentRange(message.contentRange ?? '');
      if (!parsedRange || parsedRange.start !== offset || parsedRange.end - parsedRange.start + 1 !== bytes.byteLength) {
        return new Response('The local picture byte range was invalid.', {status: 502});
      }
      if ((total !== 0 && parsedRange.total !== total) || parsedRange.total > maximumPictureBytes) {
        return new Response('The local picture is larger than 25 MB.', {status: 413});
      }
      total = parsedRange.total;
      chunks.push(bytes);
      offset = parsedRange.end + 1;
    }

    if (total <= 0 || offset !== total) {
      return new Response('The local picture response was incomplete.', {status: 502});
    }
    const body = new Uint8Array(total);
    let written = 0;
    for (const chunk of chunks) {
      body.set(chunk, written);
      written += chunk.byteLength;
    }
    return this.mediaResponse(request.method, {
      type: 'media.response', requestId: '', status: 200, contentType,
    }, body);
  }

  private async requestMediaChunk(publisher: WebSocket, route: WorkerMediaRoute, range: string): Promise<MediaChunk | Response> {
    if (!this.publisherIsActive(publisher)) {
      return new Response('The LiveFlow Studio publisher is offline.', {status: 503});
    }

    const requestId = crypto.randomUUID();
    const reply = new Promise<MediaResponseMessage | null>((resolve) => {
      const timer = setTimeout(() => {
        this.pendingMedia.delete(requestId);
        resolve(null);
      }, 12_000);
      this.pendingMedia.set(requestId, {resolve, timer});
    });
    try {
      publisher.send(jsonMessage({
        type: 'media.request', requestId, kind: route.kind, assetId: route.assetId,
        range, maxBytes: 1_048_576,
      }));
    } catch {
      const pending = this.pendingMedia.get(requestId);
      if (pending) clearTimeout(pending.timer);
      this.pendingMedia.delete(requestId);
      return new Response('The local media publisher disconnected.', {status: 503});
    }

    const response = await reply;
    if (!response) return new Response('Timed out while reading local media.', {status: 504});
    if (response.status < 200 || response.status >= 300) {
      return new Response(response.error || 'Local media is unavailable.', {status: response.status || 502});
    }
    const bytes = decodeMediaData(response.data ?? '');
    if (!bytes) return new Response('The local media response was invalid.', {status: 502});
    return {message: response, bytes};
  }

  private mediaResponse(method: string, response: MediaResponseMessage, bytes: Uint8Array): Response {
    const headers = new Headers({
      'Accept-Ranges': 'bytes',
      'Cache-Control': 'no-store',
      'Content-Length': String(bytes.byteLength),
      'Content-Type': response.contentType || 'application/octet-stream',
      'X-Content-Type-Options': 'nosniff',
    });
    if (response.contentRange) headers.set('Content-Range', response.contentRange);
    const body = new ArrayBuffer(bytes.byteLength);
    new Uint8Array(body).set(bytes);
    return new Response(method === 'HEAD' ? null : body, {status: response.status, headers});
  }

  private activePublisher(): WebSocket | undefined {
    return this.state.getWebSockets('publisher').find((publisher) => this.publisherIsActive(publisher));
  }

  private publisherIsActive(
    socket: WebSocket,
    attachment = socket.deserializeAttachment() as SocketAttachment | null,
  ): boolean {
    if (attachment?.role !== 'publisher') return false;
    if (Number.isFinite(attachment.expiresAt) && Date.now() < attachment.expiresAt) return true;
    socket.close(publisherExpiredCloseCode, publisherExpiredCloseReason);
    return false;
  }

  private acceptMediaResponse(payload: Record<string, unknown>): void {
    const requestId = typeof payload.requestId === 'string' ? payload.requestId : '';
    const pending = this.pendingMedia.get(requestId);
    if (!pending) return;
    clearTimeout(pending.timer);
    this.pendingMedia.delete(requestId);
    pending.resolve({
      type: 'media.response', requestId,
      status: Number.isInteger(payload.status) ? Number(payload.status) : 502,
      contentType: typeof payload.contentType === 'string' ? payload.contentType : undefined,
      contentRange: typeof payload.contentRange === 'string' ? payload.contentRange : undefined,
      data: typeof payload.data === 'string' ? payload.data : undefined,
      error: typeof payload.error === 'string' ? payload.error : undefined,
    });
  }
}

function parseContentRange(value: string): {start: number; end: number; total: number} | null {
  const match = /^bytes (\d+)-(\d+)\/(\d+)$/.exec(value.trim());
  if (!match) return null;
  const start = Number(match[1]);
  const end = Number(match[2]);
  const total = Number(match[3]);
  if (!Number.isSafeInteger(start) || !Number.isSafeInteger(end) || !Number.isSafeInteger(total)
    || start < 0 || end < start || total <= end) return null;
  return {start, end, total};
}
