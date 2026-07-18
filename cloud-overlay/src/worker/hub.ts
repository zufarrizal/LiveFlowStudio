import {goalMetrics, type GoalMetric} from '../types';
import {parseWorkerWebSocketRoute, type WorkerWebSocketRoute} from './route';

type SocketAttachment =
  | {role: 'publisher'}
  | {role: 'goal'; metric: GoalMetric}
  | {role: 'screen'; screen: number};

type PublisherMessage = Record<string, unknown> & {type: string};
type GoalStoredState = {goal: Record<string, unknown>; sessionId?: string; sequence?: number};

function jsonMessage(value: unknown): string {
  return JSON.stringify(value);
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return value != null && typeof value === 'object' && !Array.isArray(value);
}

function validScreen(value: unknown): value is number {
  return Number.isInteger(value) && Number(value) >= 1 && Number(value) <= 8;
}

function orderingMetadata(payload: PublisherMessage): {sessionId?: string; sequence?: number} {
  const metadata: {sessionId?: string; sequence?: number} = {};
  if (typeof payload.sessionId === 'string' && payload.sessionId.trim()) metadata.sessionId = payload.sessionId.trim();
  const sequence = Number(payload.sequence);
  if (Number.isSafeInteger(sequence) && sequence >= 0) metadata.sequence = sequence;
  return metadata;
}

export class LiveFlowUserHub implements DurableObject {
  constructor(private readonly state: DurableObjectState) {}

  async fetch(request: Request): Promise<Response> {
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

  webSocketClose(): void {}

  webSocketError(): void {}

  private async acceptSocket(socket: WebSocket, route: WorkerWebSocketRoute): Promise<void> {
    if (route.kind === 'publisher') {
      for (const existing of this.state.getWebSockets('publisher')) {
        existing.close(1012, 'Publisher replaced by a new connection.');
      }
      this.state.acceptWebSocket(socket, ['publisher']);
      socket.serializeAttachment({role: 'publisher'} satisfies SocketAttachment);
      socket.send(jsonMessage({type: 'publisher.ready'}));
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

    this.state.acceptWebSocket(socket, [`screen:${route.screen}`]);
    socket.serializeAttachment({role: 'screen', screen: route.screen} satisfies SocketAttachment);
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
      default:
        socket.send(jsonMessage({type: 'error', code: 'unknown_message_type'}));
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
}
