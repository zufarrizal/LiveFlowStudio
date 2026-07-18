export function extractBearerToken(header: string | null): string {
  if (!header) return '';
  const match = /^Bearer\s+(.+)$/i.exec(header.trim());
  return match?.[1]?.trim() ?? '';
}

export function publisherTokenForUsername(serializedTokens: string | undefined, username: string): string {
  if (!serializedTokens) return '';
  try {
    const tokens = JSON.parse(serializedTokens) as unknown;
    if (!tokens || typeof tokens !== 'object' || Array.isArray(tokens)) return '';
    const token = (tokens as Record<string, unknown>)[username];
    return typeof token === 'string' ? token.trim() : '';
  } catch {
    return '';
  }
}

export function tokensMatch(actual: string, expected: string): boolean {
  if (!actual || !expected) return false;
  const length = Math.max(actual.length, expected.length);
  let difference = actual.length ^ expected.length;
  for (let index = 0; index < length; index += 1) {
    difference |= (actual.charCodeAt(index) || 0) ^ (expected.charCodeAt(index) || 0);
  }
  return difference === 0;
}
