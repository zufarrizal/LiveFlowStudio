import {authorizeSupabasePublisher, claimLiveFlowAccount, extractBearerToken, extractClientIPAddress, extractDeviceToken, updateLiveFlowUsername} from './auth';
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

function accountError(error: string, status: number): Response {
  const messages: Record<string, string> = {
    authentication_required: 'Sign in again before using this account.',
    device_or_ip_mismatch: 'This email is already linked to another device or public IP. Ask Admin to reset the device binding.',
    invalid_tiktok_username: 'TikTok username must contain 2-24 letters, numbers, dots, or underscores.',
    tiktok_username_already_used: 'This TikTok username is already linked to another account.',
    account_not_enabled: 'This account is not active or its access period has expired.',
    username_update_rejected: 'The TikTok username change was rejected.',
    account_service_unavailable: 'Account verification is temporarily unavailable. Try again.',
  };
  return jsonResponse({error, message: messages[error] ?? 'Account request failed.'}, status);
}

export {LiveFlowUserHub};

export default {
  async fetch(request: Request, env: Env): Promise<Response> {
    const url = new URL(request.url);

    if (url.pathname === '/api/liveflow/health') {
      return jsonResponse({ok: true, service: 'liveflow-overlay', realtime: 'durable-object', protocol: 2, sessionScope: 'tiktok-room-id'});
    }

    if (url.pathname === '/api/account/access' || url.pathname === '/api/account/username') {
      if (request.method !== 'POST') return jsonResponse({error: 'method_not_allowed'}, 405);
      const suppliedToken = extractBearerToken(request.headers.get('Authorization'));
      const suppliedDeviceToken = extractDeviceToken(request.headers.get('X-LiveFlow-Device'));
      const clientIP = extractClientIPAddress(request);
      if (!clientIP) return accountError('account_service_unavailable', 503);
      if (!suppliedToken || !suppliedDeviceToken) return accountError('authentication_required', 401);

      if (url.pathname === '/api/account/access') {
        const result = await claimLiveFlowAccount(suppliedToken, suppliedDeviceToken, clientIP, env);
        return result.ok ? jsonResponse(result.access) : accountError(result.error, result.status);
      }

      const contentLength = Number(request.headers.get('Content-Length') || '0');
      if (contentLength > 4096) return accountError('invalid_tiktok_username', 400);
      let username = '';
      try {
        const body = await request.json() as {tiktokUsername?: unknown};
        username = typeof body.tiktokUsername === 'string' ? body.tiktokUsername : '';
      } catch {
        return accountError('invalid_tiktok_username', 400);
      }
      const result = await updateLiveFlowUsername(suppliedToken, suppliedDeviceToken, clientIP, username, env);
      return result.ok ? jsonResponse(result.access) : accountError(result.error, result.status);
    }

    if (url.pathname.startsWith('/ws/')) {
      const route = parseWorkerWebSocketRoute(url.pathname);
      if (!route) return jsonResponse({error: 'not_found'}, 404);
      if (request.headers.get('Upgrade')?.toLowerCase() !== 'websocket') {
        return jsonResponse({error: 'websocket_upgrade_required'}, 426);
      }

      if (route.kind === 'publisher') {
        const suppliedToken = extractBearerToken(request.headers.get('Authorization'));
        const suppliedDeviceToken = extractDeviceToken(request.headers.get('X-LiveFlow-Device'));
        const clientIP = extractClientIPAddress(request);
        const supabaseAuthorized = await authorizeSupabasePublisher(suppliedToken, suppliedDeviceToken, clientIP, route.username, env);
        if (!supabaseAuthorized) {
          const error = !suppliedToken
            ? 'authentication_required'
            : !suppliedDeviceToken
              ? 'device_authentication_required'
              : 'unauthorized';
          return jsonResponse({error}, 401);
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
