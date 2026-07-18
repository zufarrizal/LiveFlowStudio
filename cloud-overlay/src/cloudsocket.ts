type SocketStateHandler = (state: string) => void;
type SocketMessageHandler = (message: unknown) => void;

function isRecord(value: unknown): value is Record<string, unknown> {
  return value != null && typeof value === 'object' && !Array.isArray(value);
}

export function cloudWebSocketURL(origin: string, path: string): string {
  const url = new URL(path, origin);
  url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
  url.search = '';
  url.hash = '';
  return url.toString();
}

export class MessageOrder {
  private sessionID = '';
  private sequence = -1;

  accept(message: unknown): boolean {
    if (!isRecord(message)) return true;
    const sessionID = typeof message.sessionId === 'string' ? message.sessionId.trim() : '';
    const sequence = Number(message.sequence);
    if (!sessionID || !Number.isSafeInteger(sequence) || sequence < 0) return true;
    if (sessionID !== this.sessionID) {
      this.sessionID = sessionID;
      this.sequence = sequence;
      return true;
    }
    if (sequence <= this.sequence) return false;
    this.sequence = sequence;
    return true;
  }
}

export class CloudOverlaySocket {
  private socket: WebSocket | null = null;
  private retryTimer: number | undefined;
  private heartbeatTimer: number | undefined;
  private retryAttempt = 0;
  private lastMessageAt = 0;
  private stopped = false;

  constructor(
    private readonly path: string,
    private readonly onMessage: SocketMessageHandler,
    private readonly onState: SocketStateHandler,
  ) {}

  start(): void {
    if (!this.stopped && this.socket == null) this.connect();
  }

  stop(): void {
    this.stopped = true;
    this.clearTimers();
    const socket = this.socket;
    this.socket = null;
    if (socket && socket.readyState < WebSocket.CLOSING) socket.close(1000, 'Overlay closed.');
  }

  send(message: unknown): boolean {
    if (!this.socket || this.socket.readyState !== WebSocket.OPEN) return false;
    this.socket.send(JSON.stringify(message));
    return true;
  }

  private connect(): void {
    if (this.stopped) return;
    this.clearRetry();
    this.onState('Connecting to Cloudflare...');
    const socket = new WebSocket(cloudWebSocketURL(location.origin, this.path));
    this.socket = socket;

    socket.addEventListener('open', () => {
      if (socket !== this.socket) return;
      this.retryAttempt = 0;
      this.lastMessageAt = Date.now();
      this.onState('Connected to Cloudflare');
      this.startHeartbeat(socket);
    });
    socket.addEventListener('message', (event) => {
      if (socket !== this.socket) return;
      this.lastMessageAt = Date.now();
      if (typeof event.data !== 'string') return;
      try {
        const message: unknown = JSON.parse(event.data);
        if (isRecord(message) && message.type === 'pong') return;
        this.onMessage(message);
      } catch {
        this.onState('Cloudflare sent an invalid message.');
      }
    });
    socket.addEventListener('error', () => {
      if (socket === this.socket) this.onState('Cloudflare connection error.');
    });
    socket.addEventListener('close', () => {
      if (socket !== this.socket) return;
      this.socket = null;
      this.clearHeartbeat();
      this.scheduleReconnect();
    });
  }

  private startHeartbeat(socket: WebSocket): void {
    this.clearHeartbeat();
    this.heartbeatTimer = window.setInterval(() => {
      if (socket !== this.socket || socket.readyState !== WebSocket.OPEN) return;
      if (Date.now() - this.lastMessageAt > 60_000) {
        socket.close(4000, 'Heartbeat timeout.');
        return;
      }
      socket.send(JSON.stringify({type: 'ping'}));
    }, 20_000);
  }

  private scheduleReconnect(): void {
    if (this.stopped || this.retryTimer != null) return;
    const delay = Math.min(30_000, 1000 * 2 ** Math.min(this.retryAttempt, 5));
    this.retryAttempt += 1;
    this.onState(`Disconnected. Reconnecting in ${Math.ceil(delay / 1000)}s...`);
    this.retryTimer = window.setTimeout(() => {
      this.retryTimer = undefined;
      this.connect();
    }, delay);
  }

  private clearRetry(): void {
    if (this.retryTimer != null) window.clearTimeout(this.retryTimer);
    this.retryTimer = undefined;
  }

  private clearHeartbeat(): void {
    if (this.heartbeatTimer != null) window.clearInterval(this.heartbeatTimer);
    this.heartbeatTimer = undefined;
  }

  private clearTimers(): void {
    this.clearRetry();
    this.clearHeartbeat();
  }
}
