# LiveFlow Cloud Overlay

Cloudflare-hosted transparent overlay for TikTok LIVE Studio and OBS. This project receives transient Screen jobs, Goal state, and session Widget updates from the desktop publisher and never creates a TikTok event-history database.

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

Run `../supabase/auth.sql` once. The Worker verifies the desktop access token and calls the device-aware RPCs using that user's JWT, desktop device token, and the public IP read only from Cloudflare's `CF-Connecting-IP`. Only the registered device of a user mapped to the username in the WebSocket route can publish. A verified device may change networks; its last observed public-IP hash is refreshed without requiring an Admin reset. The publishable key is safe to configure as a Worker variable; never use `service_role`.

The browser overlay connects only to the Cloudflare Worker WebSocket. Broadcast payloads are not inserted into an application event table.

This is a coordinated fail-closed migration: apply `../supabase/auth.sql`, deploy this Worker, and then distribute the matching desktop build in one maintenance window. Older desktop clients do not provide the required device identity.

## Cloudflare realtime migration

The Worker exposes a SQLite-backed Durable Object per username so public URLs remain stable. Inside that Durable Object, TikTok `roomId` scopes transient Goal, Widget, and Screen state. Reconnecting the same room preserves progress; activating a new room clears the previous room's transient state and rejects delayed updates from that room.

Available routes:

```text
GET /api/liveflow/health
POST /api/account/access
POST /api/account/username
WS  /ws/users/<username>/publisher
WS  /ws/users/<username>/goals/<metric>
WS  /ws/users/<username>/screens/<1-8>
WS  /ws/users/<username>/widgets/<gift-feed|chat|top-gifter|top-liker>
GET /<username>/media/video/<asset-id>
GET /<username>/media/picture/<asset-id>
```

The account and publisher routes require both `Authorization: Bearer <Supabase access token>` and `X-LiveFlow-Device: <43-character base64url installation token>`. The desktop supplies them automatically. The first valid account access atomically binds the installation-token hash and public-IP hash. Later requests must match the device; the current Cloudflare-derived IP refreshes the stored IP hash but an IP change alone does not block that device. Admin reset revokes the previous token hash before opening the account for a new installation identity. Subscriber routes do not expose publisher credentials, and a newly connected publisher replaces the previous publisher for that username. Each accepted publisher connection has a Worker-controlled five-minute deadline; the desktop reconnects before that deadline to reauthorize, while public subscriber connections remain unaffected.

Publisher messages currently supported by the Durable Object are:

```text
stream.activate / stream.end
goals.sync
goal.update
overlay.job
overlay.clear
widgets.config / widget.config
widget.event / widget.snapshot / widget.test
widgets.reset
ping
media.request / media.response
```

Widget settings are persisted locally in the desktop SQLite database per Supabase `user_id`. Gift Feed, Chat, Top Gifter, and Top Liker entries are transient session state. They reset for a new LIVE session and are not inserted into Supabase Storage or an event-history table.

Every state-changing publisher message carries both `roomId` and ordering metadata. `roomId` identifies the TikTok LIVE session, while `publisherSessionId`/`sessionId` plus `sequence` identify and order messages from one desktop publisher instance.

Saved local videos and Picture/GIF files are requested on demand through the authenticated desktop publisher. Video requests use bounded HTTP `206 Partial Content` responses for streaming and seeking. Picture/GIF files are transferred in bounded chunks and assembled by the Worker before the browser receives the complete image. Nothing is uploaded to Supabase Storage. The desktop application must remain open and signed in while local cloud media is displayed.

## URLs

Production overlay:

```text
https://liveflow-overlay.<account>.workers.dev/waletagensi/screen/1
https://liveflow-overlay.<account>.workers.dev/waletagensi/goal/likes
https://liveflow-overlay.<account>.workers.dev/waletagensi/widget/gift-feed
```

URL Widget production tidak memerlukan query parameter. Konfigurasi warna, background, accent, jumlah item, dan status aktif diterima dari publisher lalu disertakan pada state realtime Widget. Font dan ukuran teks bersifat tetap.

Transparent overlays show nothing until an Action is received. Test rendering without the desktop publisher by adding `demo=1`:

```text
https://liveflow-overlay.<account>.workers.dev/waletagensi/screen/1?demo=1
https://liveflow-overlay.<account>.workers.dev/waletagensi/widget/top-gifter?demo=1
```

Add `debug=1` to display connection diagnostics. Do not use debug mode in the permanent TikTok LIVE Studio Browser Source URL.

## Local verification

```powershell
cd cloud-overlay
npm install
npm test
npm run build
```
