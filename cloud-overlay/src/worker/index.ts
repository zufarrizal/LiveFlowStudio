import {authorizeSupabasePublisher, extractBearerToken} from './auth';
import {LiveFlowUserHub} from './hub';
import {parseWorkerMediaRoute} from './media';
import {parseWorkerWebSocketRoute} from './route';

interface Env {
  USER_HUBS: DurableObjectNamespace;
  SUPABASE_URL?: string;
  SUPABASE_PUBLISHABLE_KEY?: string;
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
      return jsonResponse({ok: true, service: 'liveflow-overlay', realtime: 'durable-object', protocol: 2, sessionScope: 'tiktok-room-id'});
    }

    if (url.pathname.startsWith('/ws/')) {
      const route = parseWorkerWebSocketRoute(url.pathname);
      if (!route) return jsonResponse({error: 'not_found'}, 404);
      if (request.headers.get('Upgrade')?.toLowerCase() !== 'websocket') {
        return jsonResponse({error: 'websocket_upgrade_required'}, 426);
      }

      if (route.kind === 'publisher') {
        const suppliedToken = extractBearerToken(request.headers.get('Authorization'));
        const supabaseAuthorized = await authorizeSupabasePublisher(suppliedToken, route.username, env);
        if (!supabaseAuthorized) {
          return jsonResponse({error: suppliedToken ? 'unauthorized' : 'authentication_required'}, 401);
        }
      }

      const id = env.USER_HUBS.idFromName(route.username);
      return env.USER_HUBS.get(id).fetch(request);
    }

    const mediaRoute = parseWorkerMediaRoute(url.pathname);
    if (mediaRoute) {
      const id = env.USER_HUBS.idFromName(mediaRoute.username);
      return env.USER_HUBS.get(id).fetch(request);
    }

    return jsonResponse({error: 'not_found'}, 404);
  },
} satisfies ExportedHandler<Env>;
