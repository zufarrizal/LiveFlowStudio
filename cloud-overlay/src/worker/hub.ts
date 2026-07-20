import {goalMetrics, type GoalMetric, type WidgetAppearance, type WidgetEntry, type WidgetKind, type WidgetState} from '../types';
import {parseWorkerWebSocketRoute, type WorkerWebSocketRoute} from './route';
import {decodeMediaData, parseWorkerMediaRoute, type MediaResponseMessage, type WorkerMediaRoute} from './media';

type SocketAttachment =
  | {role: 'publisher'}
  | {role: 'goal'; metric: GoalMetric}
  | {role: 'widget'; widget: WidgetKind}
  | {role: 'screen'; screen: number; status: ScreenRuntimeStatus; queueDepth: number};

type ScreenRuntimeStatus = 'ready' | 'queued' | 'playing';

type PublisherMessage = Record<string, unknown> & {type: string};
type GoalStoredState = {goal: Record<string, unknown>; sessionId?: string; sequence?: number};
type WidgetStoredState = {
  streamSessionId: string;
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
const allWidgetKinds = ['chat', 'gift-feed', 'top-gifter', 'top-liker'] as const;

function jsonMessage(value: unknown): string {
  return JSON.stringify(value);
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return value != null && typeof value === 'object' && !Array.isArray(value);
}

function validScreen(value: unknown): value is number {
  return Number.isInteger(value) && Number(value) >= 1 && Number(value) <= 8;
}

function emptyWidgetState(streamSessionId = ''): WidgetStoredState {
  return {
    streamSessionId,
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
  return value.filter((item): item is WidgetKind => typeof item === 'string' && allWidgetKinds.includes(item as WidgetKind));
}

function normalizeWidgetState(value: WidgetStoredState | undefined, streamSessionId = ''): WidgetStoredState {
  const empty = emptyWidgetState(streamSessionId);
  if (!value) return empty;
  const storedAppearance = value.appearance ?? {} as Record<WidgetKind, WidgetAppearance>;
  return {
    ...empty,
    ...value,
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

function orderingMetadata(payload: PublisherMessage): {sessionId?: string; sequence?: number} {
  const metadata: {sessionId?: string; sequence?: number} = {};
  if (typeof payload.sessionId === 'string' && payload.sessionId.trim()) metadata.sessionId = payload.sessionId.trim();
  const sequence = Number(payload.sequence);
  if (Number.isSafeInteger(sequence) && sequence >= 0) metadata.sequence = sequence;
  return metadata;
}

export class LiveFlowUserHub implements DurableObject {
  private readonly pendingMedia = new Map<string, PendingMediaRequest>();

  constructor(private readonly state: DurableObjectState) {}

  async fetch(request: Request): Promise<Response> {
    const mediaRoute = parseWorkerMediaRoute(new URL(request.url).pathname);
    if (mediaRoute) return this.serveMedia(request, mediaRoute);
    if (request.headers.get('Upgrade')?.toLowerCase() !== 'websocket') {
      return new Response('WebSocket upgrade required.', {status: 426});
    }

    const route = parseWorkerWebSocketRoute(new URL(request.url).pathname);
    if (!route) return new Response('Unknown WebSocket route.', {status: 404});

    const pair = new WebSocketPair();
    const [client, server] = Object.values(pair);
    await this.acceptSocket(server, route);
    return new Response(null, {status: 101, webSocket: client});
  }

  webSocketMessage(socket: WebSocket, message: string | ArrayBuffer): void | Promise<void> {
    const attachment = socket.deserializeAttachment() as SocketAttachment | null;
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

  private async acceptSocket(socket: WebSocket, route: WorkerWebSocketRoute): Promise<void> {
    if (route.kind === 'publisher') {
      for (const existing of this.state.getWebSockets('publisher')) {
        existing.close(1012, 'Publisher replaced by a new connection.');
      }
      this.state.acceptWebSocket(socket, ['publisher']);
      socket.serializeAttachment({role: 'publisher'} satisfies SocketAttachment);
      socket.send(jsonMessage({type: 'publisher.ready'}));
      for (let screen = 1; screen <= 8; screen += 1) this.notifyScreenStatus(screen);
      return;
    }

    if (route.kind === 'goal') {
      this.state.acceptWebSocket(socket, [`goal:${route.metric}`]);
      socket.serializeAttachment({role: 'goal', metric: route.metric} satisfies SocketAttachment);
      const current = await this.state.storage.get<unknown>(`goal:${route.metric}`);
      if (current !== undefined) {
        const stored = isRecord(current) && isRecord(current.goal)
          ? current as GoalStoredState
          : {goal: current as Record<string, unknown>};
        socket.send(jsonMessage({type: 'goal.state', metric: route.metric, ...stored}));
      }
      return;
    }

    if (route.kind === 'widget') {
      this.state.acceptWebSocket(socket, [`widget:${route.widget}`]);
      socket.serializeAttachment({role: 'widget', widget: route.widget} satisfies SocketAttachment);
      const stored = normalizeWidgetState(await this.state.storage.get<WidgetStoredState>('widgets'));
      socket.send(jsonMessage(this.widgetMessage(route.widget, stored)));
      return;
    }

    this.state.acceptWebSocket(socket, [`screen:${route.screen}`]);
    socket.serializeAttachment({role: 'screen', screen: route.screen, status: 'ready', queueDepth: 0} satisfies SocketAttachment);
    this.notifyScreenStatus(route.screen);
  }

  private async handlePublisherMessage(socket: WebSocket, payload: PublisherMessage): Promise<void> {
    switch (payload.type) {
      case 'goals.sync':
        await this.syncGoals(payload.goals, payload);
        return;
      case 'goal.update':
        await this.updateGoal(payload.metric, payload.goal, payload);
        return;
      case 'overlay.job':
        this.publishScreenJob(payload.screen, payload.job, payload.queueLimit, payload);
        return;
      case 'overlay.clear':
        this.clearScreen(payload.screen, payload);
        return;
      case 'widgets.reset':
        await this.resetWidgets(payload.streamSessionId);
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
        await this.updateWidgets(payload.event, payload.widgets, payload);
        return;
      case 'widget.snapshot':
        await this.updateWidgetSnapshot(payload.snapshot, payload);
        return;
      default:
        socket.send(jsonMessage({type: 'error', code: 'unknown_message_type'}));
    }
  }

  private async resetWidgets(streamSessionId: unknown): Promise<void> {
    const current = normalizeWidgetState(await this.state.storage.get<WidgetStoredState>('widgets'));
    const state = emptyWidgetState(cleanText(streamSessionId, 120));
    state.active = current.active;
    state.appearance = current.appearance;
    await this.state.storage.put('widgets', state);
    this.broadcastWidgetStates(state);
  }

  private async configureWidgets(value: unknown): Promise<void> {
    if (!Array.isArray(value)) return;
    for (const widget of value) await this.configureWidget(widget);
  }

  private async configureWidget(value: unknown): Promise<void> {
    if (!isRecord(value) || typeof value.kind !== 'string' || !allWidgetKinds.includes(value.kind as WidgetKind)) return;
    const kind = value.kind as WidgetKind;
    const state = normalizeWidgetState(await this.state.storage.get<WidgetStoredState>('widgets'));
    const active = value.active !== false;
    if (state.active[kind] !== active) this.clearWidgetState(kind, state);
    state.active[kind] = active;
    state.appearance[kind] = normalizeWidgetAppearance(value, state.appearance[kind]);
    await this.state.storage.put('widgets', state);
    this.broadcast(`widget:${kind}`, this.widgetMessage(kind, state));
  }

  private async testWidget(value: unknown): Promise<void> {
    if (typeof value !== 'string' || !allWidgetKinds.includes(value as WidgetKind)) return;
    const kind = value as WidgetKind;
    const state = normalizeWidgetState(await this.state.storage.get<WidgetStoredState>('widgets'));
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
    const streamSessionId = cleanText(eventValue.sessionId, 120);
    let state = normalizeWidgetState(await this.state.storage.get<WidgetStoredState>('widgets'), streamSessionId);
    if (streamSessionId && state.streamSessionId && streamSessionId !== state.streamSessionId) {
      const active = state.active;
      const appearance = state.appearance;
      state = emptyWidgetState(streamSessionId);
      state.active = active;
      state.appearance = appearance;
    }
    if (streamSessionId && !state.streamSessionId) state.streamSessionId = streamSessionId;

    const widgets = requested.filter((kind) => state.active[kind]);
    if (widgets.length === 0) return;

    const user = eventValue.user;
    const username = cleanText(user.uniqueId, 80) || 'viewer';
    const nickname = cleanText(user.nickname, 100) || username;
    const avatarUrl = cleanText(user.avatarUrl, 1000);
    const id = `${cleanText(eventValue.providerMessageId, 80) || crypto.randomUUID()}`;
    const receivedAt = cleanText(eventValue.receivedAt, 50);
    const base = {id, username, nickname, avatarUrl, receivedAt};

    if (widgets.includes('chat') && (trigger === 'chat' || trigger === 'command') && cleanText(eventValue.comment)) {
      state.chats = [{...base, text: cleanText(eventValue.comment, 300)}, ...state.chats].slice(0, 40);
    }
    if ((widgets.includes('gift-feed') || widgets.includes('top-gifter')) && trigger === 'gift-specific' && eventValue.giftFinal === true) {
      const giftCoins = finitePositive(eventValue.giftCoins);
      const giftCount = Math.max(1, finitePositive(eventValue.giftCount));
      if (widgets.includes('gift-feed')) state.gifts = [{...base, giftName: cleanText(eventValue.giftName, 100) || 'Gift', giftCount, giftCoins,
        giftImageUrl: cleanText(eventValue.giftImageUrl, 1000)}, ...state.gifts].slice(0, 30);
      if (widgets.includes('top-gifter')) {
        const current = state.gifters[username];
        state.gifters[username] = {...base, value: (current?.value ?? 0) + giftCoins};
      }
    }
    if (widgets.includes('top-liker') && trigger === 'likes') {
      const current = state.likers[username];
      state.likers[username] = {...base, value: (current?.value ?? 0) + finitePositive(eventValue.likeCount)};
    }

    await this.state.storage.put('widgets', state);
    const metadata = orderingMetadata(source);
    for (const widget of widgets) this.broadcast(`widget:${widget}`, this.widgetMessage(widget, state, metadata));
  }

  private async updateWidgetSnapshot(value: unknown, source: PublisherMessage): Promise<void> {
    if (!isRecord(value) || (value.kind !== 'top-gifter' && value.kind !== 'top-liker') || !Array.isArray(value.entries)) return;
    const kind = value.kind;
    const state = normalizeWidgetState(await this.state.storage.get<WidgetStoredState>('widgets'));
    if (!state.active[kind]) return;
    const ranking: Record<string, WidgetEntry> = {};
    for (const raw of value.entries.slice(0, 20)) {
      if (!isRecord(raw)) continue;
      const username = cleanText(raw.username, 80);
      const total = finitePositive(raw.value);
      if (!username || total <= 0) continue;
      ranking[username.toLowerCase()] = {
        id: cleanText(raw.id, 120) || crypto.randomUUID(),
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

  private widgetMessage(widget: WidgetKind, state: WidgetStoredState, metadata: {sessionId?: string; sequence?: number} = {}): WidgetState & {type: string; sessionId?: string; sequence?: number} {
    let entries: WidgetEntry[];
    if (widget === 'chat') entries = state.chats;
    else if (widget === 'gift-feed') entries = state.gifts;
    else {
      const ranking = widget === 'top-gifter' ? state.gifters : state.likers;
      entries = Object.values(ranking).sort((left, right) => (right.value ?? 0) - (left.value ?? 0)).slice(0, 20);
    }
    return {type: 'widget.state', kind: widget, active: state.active[widget], appearance: state.appearance[widget], entries, ...metadata};
  }

  private broadcastWidgetStates(state: WidgetStoredState, metadata: {sessionId?: string; sequence?: number} = {}): void {
    for (const widget of allWidgetKinds) {
      this.broadcast(`widget:${widget}`, this.widgetMessage(widget, state, metadata));
    }
  }

  private async syncGoals(goals: unknown, source: PublisherMessage): Promise<void> {
    if (!isRecord(goals)) return;
    for (const [metric, goal] of Object.entries(goals)) {
      if (goalMetrics.has(metric as GoalMetric) && isRecord(goal)) {
        await this.updateGoal(metric, goal, source);
      }
    }
  }

  private async updateGoal(metricValue: unknown, goal: unknown, source: PublisherMessage): Promise<void> {
    if (typeof metricValue !== 'string' || !goalMetrics.has(metricValue as GoalMetric) || !isRecord(goal)) return;
    const metric = metricValue as GoalMetric;
    const metadata = orderingMetadata(source);
    await this.state.storage.put(`goal:${metric}`, {goal, ...metadata} satisfies GoalStoredState);
    this.broadcast(`goal:${metric}`, {type: 'goal.state', metric, goal, ...metadata});
  }

  private publishScreenJob(screenValue: unknown, job: unknown, queueLimitValue: unknown, source: PublisherMessage): void {
    if (!validScreen(screenValue) || !isRecord(job)) return;
    const queueLimit = typeof queueLimitValue === 'number' && Number.isFinite(queueLimitValue)
      ? Math.max(0, Math.min(1000, Math.trunc(queueLimitValue)))
      : 20;
    this.broadcast(`screen:${screenValue}`, {
      type: 'overlay.job', screen: screenValue, job, queueLimit, ...orderingMetadata(source),
    });
  }

  private clearScreen(screenValue: unknown, source: PublisherMessage): void {
    if (!validScreen(screenValue)) return;
    this.broadcast(`screen:${screenValue}`, {type: 'overlay.clear', screen: screenValue, ...orderingMetadata(source)});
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
    const publisher = this.state.getWebSockets('publisher')[0];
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
