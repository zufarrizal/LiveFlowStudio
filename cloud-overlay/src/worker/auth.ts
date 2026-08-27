export interface SupabasePublisherEnv {
  SUPABASE_URL?: string;
  SUPABASE_PUBLISHABLE_KEY?: string;
}

interface SupabaseAuthUser {
  id?: unknown;
  aud?: unknown;
  role?: unknown;
}

export interface LiveFlowAccountAccess {
  tiktok_username?: unknown;
  active?: unknown;
  expired?: unknown;
  expires_at?: unknown;
  device_bound?: unknown;
}

export type AccountResult =
  | {ok: true; access: LiveFlowAccountAccess}
  | {ok: false; error: string; status: number};

export function extractBearerToken(header: string | null): string {
  if (!header) return '';
  const match = /^Bearer\s+(.+)$/i.exec(header.trim());
  return match?.[1]?.trim() ?? '';
}

export function extractDeviceToken(header: string | null): string {
  if (!header) return '';
  const token = header.trim();
  return /^[A-Za-z0-9_-]{43}$/.test(token) ? token : '';
}

export function extractClientIPAddress(request: Request): string {
  const value = request.headers.get('CF-Connecting-IP')?.trim() ?? '';
  return value.length >= 3 && value.length <= 64 && /^[0-9a-f:.]+$/i.test(value) ? value : '';
}

export function normalizeTikTokUsername(value: string): string {
  return value.trim().replace(/^@+/, '').toLowerCase();
}

export async function authorizeSupabasePublisher(
  token: string,
  deviceToken: string,
  ipAddress: string,
  username: string,
  env: SupabasePublisherEnv,
): Promise<boolean> {
  const projectURL = env.SUPABASE_URL?.trim().replace(/\/+$/, '') ?? '';
  const publishableKey = env.SUPABASE_PUBLISHABLE_KEY?.trim() ?? '';
  const normalizedDeviceToken = extractDeviceToken(deviceToken);
  if (!token || !normalizedDeviceToken || !ipAddress || !projectURL || !publishableKey) return false;
  try {
    const authResponse = await fetch(`${projectURL}/auth/v1/user`, {
      method: 'GET',
      headers: {
        apikey: publishableKey,
        Authorization: `Bearer ${token}`,
      },
    });
    if (!authResponse.ok) return false;

    const authUser = await authResponse.json() as SupabaseAuthUser;
    if (typeof authUser.id !== 'string' || !authUser.id.trim()) return false;
    if (authUser.aud !== 'authenticated' || authUser.role !== 'authenticated') return false;

    const response = await fetch(`${projectURL}/rest/v1/rpc/get_my_tiktok_username`, {
      method: 'POST',
      headers: {
        apikey: publishableKey,
        Authorization: `Bearer ${token}`,
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({p_device_token: normalizedDeviceToken, p_ip_address: ipAddress}),
    });
    if (!response.ok) return false;
    const assignedUsername: unknown = await response.json();
    return typeof assignedUsername === 'string'
      && normalizeTikTokUsername(assignedUsername) === normalizeTikTokUsername(username);
  } catch {
    return false;
  }
}

export async function claimLiveFlowAccount(
  token: string,
  deviceToken: string,
  ipAddress: string,
  env: SupabasePublisherEnv,
): Promise<AccountResult> {
  const context = accountContext(token, deviceToken, ipAddress, env);
  if (!context) return {ok: false, error: 'authentication_required', status: 401};
  try {
    if (!await authenticatedSupabaseUser(context)) {
      return {ok: false, error: 'authentication_required', status: 401};
    }
    const claimed = await supabaseRPC(context, 'claim_my_liveflow_device', {
      p_device_token: context.deviceToken,
      p_ip_address: context.ipAddress,
    });
    if (claimed !== true) {
      const unavailableAccess = await supabaseRPC(context, 'get_my_liveflow_access', {});
      if (unavailableAccess && typeof unavailableAccess === 'object' && !Array.isArray(unavailableAccess)) {
        const account = unavailableAccess as LiveFlowAccountAccess;
        if (account.active !== true || account.expired === true) {
          return {ok: true, access: account};
        }
      }
      return {ok: false, error: 'device_or_ip_mismatch', status: 403};
    }
    const access = await supabaseRPC(context, 'get_my_liveflow_access', {});
    if (!access || typeof access !== 'object' || Array.isArray(access)) {
      return {ok: false, error: 'account_not_enabled', status: 403};
    }
    return {ok: true, access: access as LiveFlowAccountAccess};
  } catch {
    return {ok: false, error: 'account_service_unavailable', status: 503};
  }
}

export async function updateLiveFlowUsername(
  token: string,
  deviceToken: string,
  ipAddress: string,
  username: string,
  env: SupabasePublisherEnv,
): Promise<AccountResult> {
  const normalizedUsername = normalizeTikTokUsername(username);
  if (!/^[a-z0-9._]{2,24}$/.test(normalizedUsername)) {
    return {ok: false, error: 'invalid_tiktok_username', status: 400};
  }
  const context = accountContext(token, deviceToken, ipAddress, env);
  if (!context) return {ok: false, error: 'authentication_required', status: 401};
  try {
    if (!await authenticatedSupabaseUser(context)) {
      return {ok: false, error: 'authentication_required', status: 401};
    }
    const updated = await supabaseRPC(context, 'update_my_tiktok_username', {
      p_tiktok_username: normalizedUsername,
      p_device_token: context.deviceToken,
      p_ip_address: context.ipAddress,
    });
    if (!updated || typeof updated !== 'object' || Array.isArray(updated)) {
      return {ok: false, error: 'username_update_rejected', status: 403};
    }
    const access = updated as LiveFlowAccountAccess;
    if (normalizeTikTokUsername(typeof access.tiktok_username === 'string' ? access.tiktok_username : '') !== normalizedUsername) {
      return {ok: false, error: 'username_update_rejected', status: 403};
    }
    return {ok: true, access};
  } catch (error) {
    const message = error instanceof Error ? error.message.toLowerCase() : '';
    if (message.includes('already linked') || message.includes('duplicate') || message.includes('unique')) {
      return {ok: false, error: 'tiktok_username_already_used', status: 409};
    }
    if (message.includes('inactive') || message.includes('another device')) {
      return {ok: false, error: 'device_or_ip_mismatch', status: 403};
    }
    return {ok: false, error: 'account_service_unavailable', status: 503};
  }
}

type AccountContext = {
  token: string;
  deviceToken: string;
  ipAddress: string;
  projectURL: string;
  publishableKey: string;
};

function accountContext(token: string, deviceToken: string, ipAddress: string, env: SupabasePublisherEnv): AccountContext | null {
  const projectURL = env.SUPABASE_URL?.trim().replace(/\/+$/, '') ?? '';
  const publishableKey = env.SUPABASE_PUBLISHABLE_KEY?.trim() ?? '';
  const normalizedDeviceToken = extractDeviceToken(deviceToken);
  if (!token || !normalizedDeviceToken || !ipAddress || !projectURL || !publishableKey) return null;
  return {token, deviceToken: normalizedDeviceToken, ipAddress, projectURL, publishableKey};
}

async function authenticatedSupabaseUser(context: AccountContext): Promise<boolean> {
  const response = await fetch(`${context.projectURL}/auth/v1/user`, {
    method: 'GET',
    headers: {apikey: context.publishableKey, Authorization: `Bearer ${context.token}`},
  });
  if (!response.ok) return false;
  const user = await response.json() as SupabaseAuthUser;
  return typeof user.id === 'string' && Boolean(user.id.trim()) && user.aud === 'authenticated' && user.role === 'authenticated';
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
