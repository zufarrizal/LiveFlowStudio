package redact

import (
	"regexp"
	"strings"
)

var (
	urlPattern                 = regexp.MustCompile(`(?i)\b(?:https?|wss?)://[^\s<>"']+`)
	authorizationHeaderPattern = regexp.MustCompile(`(?i)\bAuthorization\s*:\s*(?:Basic|Bearer)\s+[^\s,;]+`)
	bearerPattern              = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/=-]+`)
	cookieHeaderPattern        = regexp.MustCompile(`(?i)\b(?:Set-Cookie|Cookie)\s*:[^\r\n]+`)
	supabaseKeyPattern         = regexp.MustCompile(`(?i)\bsb_(?:secret|publishable)_[A-Za-z0-9_-]+`)
	jwtPattern                 = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\b`)
	assignedSecretPattern      = regexp.MustCompile(`(?i)\b(api[_-]?key|access[_-]?token|refresh[_-]?token|id[_-]?token|session[_-]?token|publisher[_-]?token|password|secret|stream[_-]?key|token)\s*[:=]\s*(?:"[^"]*"|'[^']*'|[^\s,;]+)`)
	windowsPathPattern         = regexp.MustCompile(`(?i)(?:\b[A-Z]:\\|\\\\)[^\r\n<>"|]+`)
	posixPrivatePathPattern    = regexp.MustCompile(`(?:/Users/|/home/|/tmp/|/var/tmp/)[^\s<>"']+`)
)

// Sensitive removes values that must never be copied into user-visible
// diagnostics. It deliberately keeps the surrounding operation text useful.
func Sensitive(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	value = urlPattern.ReplaceAllString(value, "[redacted URL]")
	value = authorizationHeaderPattern.ReplaceAllString(value, "Authorization: [redacted]")
	value = bearerPattern.ReplaceAllString(value, "Bearer [redacted]")
	value = cookieHeaderPattern.ReplaceAllString(value, "Cookie: [redacted]")
	value = supabaseKeyPattern.ReplaceAllString(value, "[redacted credential]")
	value = jwtPattern.ReplaceAllString(value, "[redacted token]")
	value = assignedSecretPattern.ReplaceAllString(value, "$1=[redacted]")
	return value
}

// Diagnostic additionally removes absolute filesystem paths that can reveal
// usernames or machine layout. Use Sensitive when a successful operation is
// intentionally returning a user-selected path.
func Diagnostic(value string) string {
	value = Sensitive(value)
	value = windowsPathPattern.ReplaceAllString(value, "[redacted path]")
	value = posixPrivatePathPattern.ReplaceAllString(value, "[redacted path]")
	return value
}
