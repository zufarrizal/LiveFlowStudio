import {parseOverlayID} from '../route-validation';

export interface SupabasePublisherEnv {
  SUPABASE_URL?: string;
  SUPABASE_PUBLISHABLE_KEY?: string;
}


export interface LiveFlowAccountAccess {
  tiktok_username?: unknown;
  overlay_id?: unknown;
  active?: unknown;
  expired?: unknown;
  expires_at?: unknown;
  session_active?: unknown;
}

export type AccountResult =
  | {ok: true; access: LiveFlowAccountAccess}
  | {ok: false; error: string; status: number};

export function extractBearerToken(header: string | null): string {
  if (!header) return '';
  const match = /^Bearer\s+(.+)$/i.exec(header.trim());
  return match?.[1]?.trim() ?? '';
}

export async function authorizeSupabasePublisher(
  token: string,
  overlayID: string,
  env: SupabasePublisherEnv,
): Promise<boolean> {
  const context = accountContext(token, env);
  const normalizedOverlayID = parseOverlayID(overlayID);
  if (!context || !normalizedOverlayID) return false;
  try {
    if (!await authenticatedSupabaseUser(context)) return false;
    const assignedOverlayID = await supabaseRPC(context, 'get_my_liveflow_overlay_id', {});
    return typeof assignedOverlayID === 'string' && assignedOverlayID === normalizedOverlayID;
  } catch {
    return false;
  }
}

export async function activateLiveFlowSession(token: string, env: SupabasePublisherEnv): Promise<AccountResult> {
  const context = accountContext(token, env);
  if (!context) return {ok: false, error: 'authentication_required', status: 401};
  try {
    if (!await authenticatedSupabaseUser(context)) {
      return {ok: false, error: 'authentication_required', status: 401};
    }
    const access = await supabaseRPC(context, 'activate_my_liveflow_session', {});
    if (!isAccountAccess(access)) return {ok: false, error: 'account_not_enabled', status: 403};
    if (access.active === true && access.expired !== true && access.session_active !== true) {
      return {ok: false, error: 'session_replaced', status: 409};
    }
    if (access.active === true && access.expired !== true && access.session_active === true) {
      await revokeOtherSupabaseSessions(context);
    }
    return {ok: true, access};
  } catch {
    return {ok: false, error: 'account_service_unavailable', status: 503};
  }
}

export async function getLiveFlowAccount(token: string, env: SupabasePublisherEnv): Promise<AccountResult> {
  const context = accountContext(token, env);
  if (!context) return {ok: false, error: 'authentication_required', status: 401};
  try {
    if (!await authenticatedSupabaseUser(context)) {
      return {ok: false, error: 'authentication_required', status: 401};
    }
    const access = await supabaseRPC(context, 'get_my_liveflow_access', {});
    if (!isAccountAccess(access)) return {ok: false, error: 'account_not_enabled', status: 403};
    if (access.active === true && access.expired !== true && access.session_active !== true) {
      return {ok: false, error: 'session_replaced', status: 409};
    }
    return {ok: true, access};
  } catch {
    return {ok: false, error: 'account_service_unavailable', status: 503};
  }
}

export async function updateLiveFlowUsername(
  token: string,
  username: string,
  env: SupabasePublisherEnv,
): Promise<AccountResult> {
  const normalizedUsername = normalizeTikTokUsername(username);
  if (!/^[a-z0-9._]{2,24}$/.test(normalizedUsername)) {
    return {ok: false, error: 'invalid_tiktok_username', status: 400};
  }
  const context = accountContext(token, env);
  if (!context) return {ok: false, error: 'authentication_required', status: 401};
  try {
    if (!await authenticatedSupabaseUser(context)) {
      return {ok: false, error: 'authentication_required', status: 401};
    }
    const updated = await supabaseRPC(context, 'update_my_tiktok_username', {
      p_tiktok_username: normalizedUsername,
    });
    if (!isAccountAccess(updated) || updated.session_active !== true) {
      return {ok: false, error: 'session_replaced', status: 409};
    }
    if (normalizeTikTokUsername(typeof updated.tiktok_username === 'string' ? updated.tiktok_username : '') !== normalizedUsername) {
      return {ok: false, error: 'username_update_rejected', status: 403};
    }
    return {ok: true, access: updated};
  } catch (error) {
    const message = error instanceof Error ? error.message.toLowerCase() : '';
    if (message.includes('already linked') || message.includes('duplicate') || message.includes('unique')) {
      return {ok: false, error: 'tiktok_username_already_used', status: 409};
    }
    if (message.includes('replaced') || message.includes('session')) {
      return {ok: false, error: 'session_replaced', status: 409};
    }
    if (message.includes('inactive') || message.includes('expired')) {
      return {ok: false, error: 'account_not_enabled', status: 403};
    }
    return {ok: false, error: 'account_service_unavailable', status: 503};
  }
}

export function normalizeTikTokUsername(value: string): string {
  return value.trim().replace(/^@+/, '').toLowerCase();
}

type AccountContext = {
  token: string;
  projectURL: string;
  publishableKey: string;
};

function accountContext(token: string, env: SupabasePublisherEnv): AccountContext | null {
  const projectURL = env.SUPABASE_URL?.trim().replace(/\/+$/, '') ?? '';
  const publishableKey = env.SUPABASE_PUBLISHABLE_KEY?.trim() ?? '';
  if (!token || !projectURL || !publishableKey) return null;
  return {token, projectURL, publishableKey};
}

function isAccountAccess(value: unknown): value is LiveFlowAccountAccess {
  return value != null && typeof value === 'object' && !Array.isArray(value);
}

async function authenticatedSupabaseUser(context: AccountContext): Promise<boolean> {
  const response = await fetch(`${context.projectURL}/auth/v1/user`, {
    method: 'GET',
    headers: {apikey: context.publishableKey, Authorization: `Bearer ${context.token}`},
  });
  if (!response.ok) return false;
  const user: unknown = await response.json();
  return user != null
    && typeof user === 'object'
    && 'id' in user
    && typeof user.id === 'string'
    && Boolean(user.id.trim())
    && 'aud' in user
    && user.aud === 'authenticated'
    && 'role' in user
    && user.role === 'authenticated';
}

async function revokeOtherSupabaseSessions(context: AccountContext): Promise<void> {
  let lastStatus = 0;
  for (let attempt = 0; attempt < 3; attempt += 1) {
    const response = await fetch(`${context.projectURL}/auth/v1/logout?scope=others`, {
      method: 'POST',
      headers: {apikey: context.publishableKey, Authorization: `Bearer ${context.token}`},
    });
    if (response.ok) return;
    lastStatus = response.status;
  }
  throw new Error(`Supabase did not revoke older sessions (${lastStatus || 'network error'}).`);
}

async function supabaseRPC(context: AccountContext, name: string, body: Record<string, unknown>): Promise<unknown> {
  const response = await fetch(`${context.projectURL}/rest/v1/rpc/${name}`, {
    method: 'POST',
    headers: {
      apikey: context.publishableKey,
      Authorization: `Bearer ${context.token}`,
      'Content-Type': 'application/json',
    },
    body: JSON.stringify(body),
  });
  if (!response.ok) {
    const payload = await response.text();
    throw new Error(payload.slice(0, 512));
  }
  return response.json();
}
