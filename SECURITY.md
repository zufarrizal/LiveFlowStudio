# Security policy

LiveFlow Studio is maintained in a private repository. Do not place customer data, TikTok cookies, Supabase `service_role` keys, database passwords, signing certificates, private keys, or production credentials in GitHub issues, pull requests, Actions logs, or commits.

Report security issues privately to `zufarrizal24@gmail.com`. Include the affected version, reproduction steps, and impact. Do not publish the issue before a fix is available.

The Supabase publishable key used by the desktop application is not a privileged secret. Database access must still be restricted by RLS and narrowly scoped RPC permissions. Signing certificates and service-role credentials must remain outside the repository and GitHub Actions unless stored as encrypted repository secrets for a reviewed signing workflow.

## Security hardening backlog

The following work is required before the first commercial production release. Implement it in this order and verify each item independently.

Implementation status: completed and verified in the local source on 2026-08-09. Cloudflare production receives the publisher-lifetime enforcement only after the updated Worker is explicitly deployed.

Build and CI require Go `1.25.12` or newer so shipped binaries do not use the vulnerable standard-library revisions rejected by `govulncheck`.

## Commercial authorization boundary

The following controls are implemented for the desktop production boundary:

- Production builds pin the owner-controlled Supabase URL and publishable key; environment variables cannot replace the licensing authority.
- The backend independently verifies that the access token belongs to the supplied Auth user and that `get_my_tiktok_username()` returns the exact assigned username.
- TikTok connection, event simulation, Actions execution, overlay publishing, and Goal mutation fail closed until an authenticated assignment is configured.
- `get_my_tiktok_username()` requires an active `liveflow_accounts` record with a non-expired `expires_at` value.
- `anon` has no access to `liveflow_accounts`; authenticated users have read-only access to their own non-secret assignment columns through an owner-scoped RLS policy, while all client writes remain denied. The application RPCs run as `SECURITY INVOKER` under those same restrictions.
- Local Setup, Goals, Screens, Timers, Action presets, Events, and integration credentials are isolated by immutable Supabase `user_id`; changing a TikTok username does not change ownership.
- Release builds support optional Authenticode signing through a certificate in the Windows certificate store. Unsigned releases are clearly marked in the release manifest, and signing material must remain outside the repository.

### 1. Protect local integration credentials and configuration exports

- Move the OBS password, Streamer.bot password, and Minecraft ServerTap key out of SQLite and into Windows Credential Manager.
- Keep only non-sensitive integration settings such as address, port, endpoint, and player selector in SQLite.
- Existing installations must migrate saved credentials without silently losing them.
- Saved integration credentials are write-only at the desktop boundary: the WebView receives configured flags, never decrypted values. Empty fields preserve existing values and clearing requires an explicit action.
- Configuration exports must never contain passwords, API keys, Supabase sessions, or other credentials.
- Portable exports must omit the source TikTok username and public overlay URL. Import must preserve the destination account identity and remap Action, Event, and Timer IDs so one archive can be used by different accounts without cross-owner collisions.
- Configuration exports must not embed audio files. MyInstants recovery URLs must use HTTPS and the approved MyInstants host/path before an import may access the network.
- Validate the complete archive before downloading media or mutating SQLite. Enforce per-file, file-count, and aggregate download limits, and verify recorded SHA-256 values when available.
- Stage downloaded audio and roll it back if validation, download, cancellation, or database replacement fails. Create an automatic local JSON backup before replacing the active preset configuration.
- Imported Picture/GIF and Video paths from another computer must be discarded. Disable affected Actions when the matching content-addressed local asset is unavailable.
- Minecraft and keystroke Actions imported from a file must remain disabled until the destination user reviews and explicitly re-enables them.
- Configuration imports must ignore or reject credential fields from older or untrusted files.

### Error and diagnostic disclosure

- Transport failures exposed to the UI use a typed public error and never include request URLs, endpoint paths, query parameters, headers, absolute private paths, or credentials.
- User-visible toasts, authentication state, realtime status, execution details, and the in-memory monitor apply centralized URL, authorization header, cookie, token, key, and diagnostic-path redaction as a final safety boundary.
- Public Wails responses expose only UI-required auth and backend status fields; internal user IDs, database paths, overlay addresses, and runtime session IDs remain in Go.
- LiveFlow Admin requires a unique password for every create/reset operation and never embeds or displays a shared default password.

### 2. Revalidate account authorization and revoke access promptly

- Recheck the authenticated user's active TikTok username assignment with Supabase periodically, not only when the access token is close to refresh.
- When an account is disabled, deleted, expired, reassigned, or cannot be verified, immediately disconnect TikTok LIVE and the Cloudflare publisher and block backend operations. Production authorization has no offline grace period.
- A Cloudflare publisher connection expires server-side after five minutes and must reconnect through the Supabase verification handshake.
- Remove the `app_metadata.tiktok_username` fallback so licensing fails closed when the authoritative RPC cannot be verified.

### 3. Add safety controls for Simulate Keystrokes

- Provide a visible global emergency stop that immediately prevents queued and new keystroke Actions from running.
- Add an optional foreground-process allowlist so a keystroke runs only when the intended application is active.
- Apply bounded press-count, hold-duration, queue, and execution-rate limits in the backend.
- Treat imported keystroke Actions as dangerous: keep them disabled until the user reviews and explicitly enables them.
- Record blocked and executed keystrokes in the local monitor without exposing credentials.

### 4. Constrain Minecraft Command input

- Treat TikTok-derived variables such as `{username}` and `{comment}` as untrusted input.
- Validate variable values before inserting them into a Minecraft command and reject line breaks, control characters, or command separators supported by the target integration.
- Prefer restricted variables or explicit safe modes for command arguments; do not allow viewer text to alter the command structure.
- Treat imported Minecraft Command Actions as dangerous and require explicit review before enabling them.
- Preserve the existing loopback-only ServerTap connection requirement.

### 5. Remove legacy Cloudflare publisher-token authentication

- Remove the `PUBLISHER_TOKENS_JSON` environment binding and its fallback authorization path from the Worker.
- Supabase JWT verification plus the authenticated username-mapping RPC must be the only publisher authorization mechanism.
- Keep viewer overlay URLs public, permanent, and username-based so TikTok LIVE Studio and OBS do not need to be reconfigured.
- Do not place viewer tokens, random slugs, or authentication secrets in overlay URLs.
- Viewers may render an overlay but must never be able to publish events, change state, or request publisher privileges.
