# Security policy

LiveFlow Studio is maintained in a private repository. Do not place customer data, TikTok cookies, Supabase `service_role` keys, database passwords, signing certificates, private keys, or production credentials in GitHub issues, pull requests, Actions logs, or commits.

Report security issues privately to `zufarrizal24@gmail.com`. Include the affected version, reproduction steps, and impact. Do not publish the issue before a fix is available.

The Supabase publishable key used by the desktop application is not a privileged secret. Database access must still be restricted by RLS and narrowly scoped RPC permissions. Signing certificates and service-role credentials must remain outside the repository and GitHub Actions unless stored as encrypted repository secrets for a reviewed signing workflow.

## Security hardening backlog

The following work is required before the first commercial production release. Implement it in this order and verify each item independently.

Implementation status: completed and verified in the local source on 2026-08-09. Cloudflare production receives the publisher-lifetime enforcement only after the updated Worker is explicitly deployed.

Build and CI require Go `1.26.6` or newer so shipped binaries do not use the vulnerable standard-library revisions rejected by `govulncheck`.

## Commercial authorization boundary

The following controls are implemented for the desktop production boundary:

- Production builds pin the owner-controlled Supabase URL and publishable key; environment variables cannot replace the licensing authority.
- The backend independently verifies the Supabase Auth user through the Cloudflare account service, including the locally protected installation token, the public IP observed by Cloudflare, account expiry, and the exact current username.
- TikTok connection, event simulation, Actions execution, overlay publishing, and Goal mutation fail closed until an authenticated assignment is configured.
- `claim_my_liveflow_device()` atomically binds the first valid login; `get_my_tiktok_username()` and `update_my_tiktok_username()` require both the bound installation token and matching IP argument. The official desktop always reaches these RPCs through the Worker, which supplies the IP from `CF-Connecting-IP`; the database RPC alone does not prove that an arbitrary direct caller obtained an IP value from Cloudflare.
- Supabase stores only SHA-256 hashes for the device token and public IP. The raw device token stays in Windows Credential Manager and the raw public IP is not stored in `liveflow_accounts`.
- `anon` has no table or RPC access. Authenticated users retain owner-scoped read-only access to non-secret columns; narrowly scoped `SECURITY DEFINER` RPCs use `auth.uid()` and fixed empty `search_path` for device claiming, verification, and self-service username changes. Direct client table writes remain denied.
- Local Setup, Goals, Screens, Action presets, Events, and integration credentials are isolated by immutable Supabase `user_id`; changing a TikTok username does not change ownership.
- A changed installation identity or public IP fails closed until the owner resets both hashes in LiveFlow Admin. Reset atomically adds the previous device hash to the revocation list before clearing the pair, preventing a still-running old installation from reclaiming it. This intentionally means reinstallations, dynamic ISP addresses, VPN changes, and network moves can require an Admin reset.
- Device enforcement identifies one protected LiveFlow Studio installation token, not immutable hardware. Windows Credential Manager protects the token from ordinary application access, but a Windows user with sufficient local access can copy credentials; this control is licensing enforcement, not hardware attestation or DRM.
- Every update release requires an Ed25519 signature over the exact UTF-8 release manifest. The signed contract binds the installer and portable ZIP names, sizes, and SHA-256 digests. The updater and publisher trust only the embedded production keyring and fail closed on a missing, unknown, malformed, or invalid signature.
- Release builds separately support optional Authenticode signing through a certificate in the Windows certificate store. The manifest records `authenticodeSigned`, while Ed25519 manifest signing remains mandatory even for an installer that Windows reports as Unknown Publisher.

### Update-signing key custody and rotation

- The local Ed25519 seed is stored under `LiveFlowStudio/UpdateSigningKey/v1` in Windows Credential Manager. Initialization refuses to overwrite an existing credential and never prints private material.
- GitHub Actions receives a base64 Ed25519 seed/private key only through the encrypted `LIVEFLOW_UPDATE_SIGNING_PRIVATE_KEY` repository secret. Release builds fail closed when it is absent, remove it from the build environment before tests/dependency tooling, and restore it only for the dedicated signer process.
- Public keys and key IDs are non-secret and are embedded in the reviewed production keyring. Private seeds, Authenticode certificates, PFX passwords, and recovery material must never enter Git, build artifacts, logs, command lines, or release notes.
- Keep an encrypted owner-controlled backup created during the key ceremony. The command intentionally has no private-key export operation; a locally generated credential relies on encrypted Windows/DPAPI system backup.
- Rotate with an overlap window: ship the new public key alongside the old key first, create a dual-signature transition envelope with `sign --append`, move the signer only after that version is available, and retire the old key only after unsupported older clients are outside the update path.
- Version 1.2.1 predates manifest signatures. Its first hardened successor must be Authenticode-signed or delivered as a manual reinstall over an authenticated owner channel with an independently verified checksum; only later updates can rely on Ed25519 end to end.
- When Authenticode is unavailable, the default policy publishes the manual bootstrap as a GitHub prerelease so version 1.2.1 cannot discover it through the legacy updater. Version 1.3.0 has a one-time, owner-approved `AllowUnsignedBootstrapLatest` exception because the installation base is still controlled and small; users upgrading from 1.2.1 must still prefer a manual authenticated download with independently verified checksum. The exception is hard-coded to 1.3.0 and must not apply to later versions.
- Versions 1.3.2 and 1.4.0 have separate owner-approved `AllowUnsignedStableLatest` exceptions after mandatory Ed25519 manifest, checksum, build, and smoke verification. The publisher hard-codes only these versions; approval for either version does not authorize any other unsigned stable release.
- Signing-key bootstrap, backup, loss, or rotation does not change customer login passwords, Admin passwords, Supabase sessions, or saved integration credentials.

### 1. Protect local integration credentials and configuration exports

- Move the OBS password, Streamer.bot password, and Minecraft ServerTap key out of SQLite and into Windows Credential Manager.
- Keep only non-sensitive integration settings such as address, port, endpoint, and player selector in SQLite.
- Existing installations must migrate saved credentials without silently losing them.
- Saved integration credentials are write-only at the desktop boundary: the WebView receives configured flags, never decrypted values. Empty fields preserve existing values and clearing requires an explicit action.
- Configuration exports must never contain passwords, API keys, Supabase sessions, or other credentials.
- Portable exports must omit the source TikTok username and public overlay URL. Import must preserve the destination account identity and remap Action and Event IDs so one archive can be used by different accounts without cross-owner collisions. Retired Timer data from older archives is ignored and sanitized.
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

- Treat TikTok- and Saweria-derived variables such as `{username}`, `{comment}`, `{donator}`, `{amount}`, `{currency}`, `{message}`, `{mediatitle}`, and `{mediaurl}` as untrusted input.
- Reject line breaks and control characters before inserting variable values into a Minecraft command so one event cannot add another command line.
- Minecraft templates intentionally allow every supported variable anywhere, including the command name and arguments. Review templates carefully because free-text viewer and donor values can alter the resulting command structure.
- Treat imported Minecraft Command Actions as dangerous and require explicit review before enabling them.
- Preserve the existing loopback-only ServerTap connection requirement.

### 5. Remove legacy Cloudflare publisher-token authentication

- Remove the `PUBLISHER_TOKENS_JSON` environment binding and its fallback authorization path from the Worker.
- Supabase JWT verification plus the authenticated username-mapping RPC must be the only publisher authorization mechanism.
- Keep viewer overlay URLs public and username-based. They remain stable while the account username is unchanged; after a username change, the owner must replace affected Browser Source URLs in TikTok LIVE Studio or OBS.
- Do not place viewer tokens, random slugs, or authentication secrets in overlay URLs.
- Viewers may render an overlay but must never be able to publish events, change state, or request publisher privileges.
