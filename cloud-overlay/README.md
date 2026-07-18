# LiveFlow Cloud Overlay

Cloudflare-hosted transparent overlay for TikTok LIVE Studio and OBS. This project receives transient `ExecutionJob` messages from the desktop publisher and never stores TikTok events.

Only these effects are rendered:

- Show Animation
- Show Picture / GIF
- Play Video File
- Play YouTube Video
- Show Alert (User + Text)

Audio, Minecraft, keystrokes, OBS commands, and other PC integrations remain local to the Go desktop application.

## Cloudflare Workers configuration

Connect the private GitHub repository and use:

```text
Project name: liveflow-overlay
Production branch: main
Build command: npm run build
Deploy command: npx wrangler deploy
Root directory: cloud-overlay
Builds for non-production branches: disabled initially
```

The browser bundle does not use Supabase credentials. The Worker reads `SUPABASE_URL` and `SUPABASE_PUBLISHABLE_KEY` from `wrangler.jsonc` only to validate an authenticated desktop publisher. User records remain in Supabase. Never configure a Supabase secret key or `service_role` key in the overlay Worker.

## Supabase configuration

Run `../supabase/auth.sql` once. The Worker verifies the desktop access token against Supabase JWKS and calls `get_my_tiktok_username()` using that user's JWT. Only a user assigned to the username in the WebSocket route can publish. The publishable key is safe to configure as a Worker variable; never use `service_role`.

The browser overlay connects only to the Cloudflare Worker WebSocket. Broadcast payloads are not inserted into an application event table.

## Cloudflare realtime migration

The Worker exposes a SQLite-backed Durable Object per username. The Go desktop publisher and browser subscribers use reconnect, heartbeat, initial Goal state, Goal deltas, ordered messages, and deduplicated Screen jobs.

Available routes:

```text
GET /api/liveflow/health
WS  /ws/users/<username>/publisher
WS  /ws/users/<username>/goals/<metric>
WS  /ws/users/<username>/screens/<1-8>
GET /<username>/media/video/<asset-id>
GET /<username>/media/picture/<asset-id>
```

The publisher route requires `Authorization: Bearer <Supabase access token>`. The desktop app supplies it automatically after login. `PUBLISHER_TOKENS_JSON` is retained only as an optional migration fallback:

```powershell
npx wrangler secret put PUBLISHER_TOKENS_JSON
```

Secret value example (do not commit a real token):

```json
{"waletagensi":"a-long-random-token"}
```

For legacy-token testing during local Worker development, copy `.dev.vars.example` to `.dev.vars` and replace its sample token. Subscriber routes do not expose publisher credentials. A newly connected publisher replaces the previous publisher for that username.

The desktop application normally uses the current Supabase access token. It reads `LIVEFLOW_CLOUD_PUBLISHER_TOKEN` only when testing the legacy fallback. Publisher messages currently supported by the Durable Object are:

```text
goals.sync
goal.update
overlay.job
overlay.clear
ping
media.request / media.response
```

Saved local videos and Picture/GIF files are requested on demand through the authenticated desktop publisher. Video requests use bounded HTTP `206 Partial Content` responses for streaming and seeking. Picture/GIF files are transferred in bounded chunks and assembled by the Worker before the browser receives the complete image. Nothing is uploaded to Supabase Storage. The desktop application must remain open and signed in while local cloud media is displayed.

## URLs

Production overlay:

```text
https://liveflow-overlay.<account>.workers.dev/waletagensi/screen/1
```

Transparent overlays show nothing until an Action is received. Test rendering without the desktop publisher by adding `demo=1`:

```text
https://liveflow-overlay.<account>.workers.dev/waletagensi/screen/1?demo=1
```

Add `debug=1` to display connection diagnostics. Do not use debug mode in the permanent TikTok LIVE Studio Browser Source URL.

## Local verification

```powershell
cd cloud-overlay
npm install
npm test
npm run build
```
