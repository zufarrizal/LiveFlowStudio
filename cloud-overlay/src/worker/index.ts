import {extractBearerToken, publisherTokenForUsername, tokensMatch} from './auth';
import {LiveFlowUserHub} from './hub';
import {parseWorkerWebSocketRoute} from './route';

interface Env {
  ASSETS: Fetcher;
  USER_HUBS: DurableObjectNamespace;
  PUBLISHER_TOKENS_JSON?: string;
}

function jsonResponse(body: unknown, status = 200): Response {
  return Response.json(body, {
    status,
    headers: {'Cache-Control': 'no-store'},
  });
}

export {LiveFlowUserHub};

export default {
  async fetch(request: Request, env: Env): Promise<Response> {
    const url = new URL(request.url);

    if (url.pathname === '/api/liveflow/health') {
      return jsonResponse({ok: true, service: 'liveflow-overlay', realtime: 'durable-object'});
    }

    if (url.pathname.startsWith('/ws/')) {
      const route = parseWorkerWebSocketRoute(url.pathname);
      if (!route) return jsonResponse({error: 'not_found'}, 404);
      if (request.headers.get('Upgrade')?.toLowerCase() !== 'websocket') {
        return jsonResponse({error: 'websocket_upgrade_required'}, 426);
      }

      if (route.kind === 'publisher') {
        const configuredToken = publisherTokenForUsername(env.PUBLISHER_TOKENS_JSON, route.username);
        if (!configuredToken) return jsonResponse({error: 'publisher_not_configured'}, 503);
        const suppliedToken = extractBearerToken(request.headers.get('Authorization'));
        if (!tokensMatch(suppliedToken, configuredToken)) return jsonResponse({error: 'unauthorized'}, 401);
      }

      const id = env.USER_HUBS.idFromName(route.username);
      return env.USER_HUBS.get(id).fetch(request);
    }

    return env.ASSETS.fetch(request);
  },
} satisfies ExportedHandler<Env>;
