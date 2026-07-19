import {createRemoteJWKSet, jwtVerify} from 'jose';

export interface SupabasePublisherEnv {
  SUPABASE_URL?: string;
  SUPABASE_PUBLISHABLE_KEY?: string;
}

const keySets = new Map<string, ReturnType<typeof createRemoteJWKSet>>();

export function extractBearerToken(header: string | null): string {
  if (!header) return '';
  const match = /^Bearer\s+(.+)$/i.exec(header.trim());
  return match?.[1]?.trim() ?? '';
}

export function normalizeTikTokUsername(value: string): string {
  return value.trim().replace(/^@+/, '').toLowerCase();
}

export async function authorizeSupabasePublisher(token: string, username: string, env: SupabasePublisherEnv): Promise<boolean> {
  const projectURL = env.SUPABASE_URL?.trim().replace(/\/+$/, '') ?? '';
  const publishableKey = env.SUPABASE_PUBLISHABLE_KEY?.trim() ?? '';
  if (!token || !projectURL || !publishableKey) return false;
  try {
    let keySet = keySets.get(projectURL);
    if (!keySet) {
      keySet = createRemoteJWKSet(new URL(`${projectURL}/auth/v1/.well-known/jwks.json`));
      keySets.set(projectURL, keySet);
    }
    const {payload} = await jwtVerify(token, keySet, {
      issuer: `${projectURL}/auth/v1`,
      audience: 'authenticated',
    });
    if (!payload.sub || payload.role !== 'authenticated') return false;

    const response = await fetch(`${projectURL}/rest/v1/rpc/get_my_tiktok_username`, {
      method: 'POST',
      headers: {
        apikey: publishableKey,
        Authorization: `Bearer ${token}`,
        'Content-Type': 'application/json',
      },
      body: '{}',
    });
    if (!response.ok) return false;
    const assignedUsername: unknown = await response.json();
    return typeof assignedUsername === 'string'
      && normalizeTikTokUsername(assignedUsername) === normalizeTikTokUsername(username);
  } catch {
    return false;
  }
}
