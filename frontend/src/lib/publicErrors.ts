const urlPattern = /\b(?:https?|wss?):\/\/[^\s<>"']+/gi;
const authorizationHeaderPattern = /\bAuthorization\s*:\s*(?:Basic|Bearer)\s+[^\s,;]+/gi;
const bearerPattern = /\bBearer\s+[A-Za-z0-9._~+/=-]+/gi;
const cookieHeaderPattern = /\b(?:Set-Cookie|Cookie)\s*:[^\r\n]+/gi;
const supabaseKeyPattern = /\bsb_(?:secret|publishable)_[A-Za-z0-9_-]+/gi;
const jwtPattern = /\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\b/g;
const assignedSecretPattern = /\b(api[_-]?key|access[_-]?token|refresh[_-]?token|id[_-]?token|session[_-]?token|publisher[_-]?token|password|secret|stream[_-]?key|token)\s*[:=]\s*(?:"[^"]*"|'[^']*'|[^\s,;]+)/gi;
const windowsPathPattern = /(?:\b[A-Z]:\\|\\\\)[^\r\n<>"|]+/gi;
const posixPrivatePathPattern = /(?:\/Users\/|\/home\/|\/tmp\/|\/var\/tmp\/)[^\s<>"']+/g;
const networkFailurePattern = /failed to fetch|network error|dial tcp|no such host|connection refused|connectex|request failed|i\/o timeout|client\.do|is unavailable\. check your internet connection/i;

export function redactSensitiveText(value: unknown): string {
  return String(value ?? '')
    .replace(urlPattern, '[redacted URL]')
    .replace(authorizationHeaderPattern, 'Authorization: [redacted]')
    .replace(bearerPattern, 'Bearer [redacted]')
    .replace(cookieHeaderPattern, 'Cookie: [redacted]')
    .replace(supabaseKeyPattern, '[redacted credential]')
    .replace(jwtPattern, '[redacted token]')
    .replace(assignedSecretPattern, '$1=[redacted]');
}

export function redactDiagnosticText(value: unknown): string {
  return redactSensitiveText(value)
    .replace(windowsPathPattern, '[redacted path]')
    .replace(posixPrivatePathPattern, '[redacted path]');
}

export function publicErrorMessage(value: unknown, fallback = 'The operation could not be completed.'): string {
  const raw = String(value ?? '').replace(/^(?:Error:\s*)+/i, '').trim();
  if (!raw) return fallback;
  if (networkFailurePattern.test(raw)) {
    return 'The service could not be reached. Check your internet connection and try again.';
  }
  return redactDiagnosticText(raw).trim() || fallback;
}
