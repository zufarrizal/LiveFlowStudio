const maximumPayloadBytes = 32 * 1024;
const sessionPattern = /^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/i;

function json(body, status = 200) {
  return Response.json(body, {status, headers: {'Cache-Control': 'no-store'}});
}

function routeSession(pathname, prefix) {
  if (!pathname.startsWith(prefix)) return '';
  const candidate = decodeURIComponent(pathname.slice(prefix.length)).replace(/\/+$/, '');
  return sessionPattern.test(candidate) ? candidate.toLowerCase() : '';
}

export class SaweriaDemoHub {
  constructor(state) { this.state = state; }

  async fetch(request) {
    const url = new URL(request.url);
    if (url.pathname === '/connect') {
      if (request.headers.get('Upgrade')?.toLowerCase() !== 'websocket') return json({error: 'websocket_upgrade_required'}, 426);
      const pair = new WebSocketPair();
      const [client, server] = Object.values(pair);
      this.state.acceptWebSocket(server, ['viewer']);
      server.serializeAttachment({role: 'viewer'});
      server.send(JSON.stringify({type: 'demo.ready', connectedAt: new Date().toISOString()}));
      return new Response(null, {status: 101, webSocket: client});
    }

    if (url.pathname === '/ingest' && request.method === 'POST') {
      const rawBody = await request.text();
      const message = JSON.stringify({type: 'saweria.webhook', receivedAt: new Date().toISOString(), signature: request.headers.get('x-saweria-signature') || '', rawBody});
      const viewers = this.state.getWebSockets('viewer');
      for (const socket of viewers) {
        try { socket.send(message); } catch { /* Closed demo sockets are ignored. */ }
      }
      return json({ok: true, delivered: viewers.length});
    }
    return json({error: 'not_found'}, 404);
  }

  webSocketMessage(socket, message) { if (message === 'ping') socket.send('pong'); }
  webSocketClose() {}
  webSocketError() {}
}

export default {
  async fetch(request, env) {
    const url = new URL(request.url);
    if (url.pathname === '/api/health') return json({ok: true, service: 'liveflow-saweria-demo', storage: 'none'});

    const webSocketSession = routeSession(url.pathname, '/ws/sessions/');
    if (webSocketSession) {
      return env.SAWERIA_DEMO_HUBS.getByName(webSocketSession).fetch(new Request('https://demo-hub/connect', {headers: request.headers}));
    }

    const webhookSession = routeSession(url.pathname, '/hooks/saweria/');
    if (webhookSession) {
      if (request.method !== 'POST') return json({error: 'method_not_allowed'}, 405);
      const rawBody = await request.text();
      if (new TextEncoder().encode(rawBody).byteLength > maximumPayloadBytes) return json({error: 'payload_too_large'}, 413);
      return env.SAWERIA_DEMO_HUBS.getByName(webhookSession).fetch(new Request('https://demo-hub/ingest', {
        method: 'POST',
        headers: {'Content-Type': 'application/json', 'x-saweria-signature': request.headers.get('saweria-callback-signature') || ''},
        body: rawBody,
      }));
    }

    if (url.pathname.startsWith('/hooks/') || url.pathname.startsWith('/ws/') || url.pathname.startsWith('/api/')) return json({error: 'not_found'}, 404);
    return env.ASSETS.fetch(request);
  },
};
