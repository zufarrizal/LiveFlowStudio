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

Run `../supabase/auth.sql` once. The Worker validates each desktop access token through owner-scoped RPCs. The JWT `session_id` must match the account's active session, and publisher authorization must match the stable 8-digit Overlay ID. Configure only the publishable key in the Worker; never use `service_role`.

The browser overlay connects only to the Cloudflare Worker WebSocket. Broadcast payloads are not inserted into an application event table.

This is a coordinated fail-closed migration: apply `../supabase/auth.sql`, deploy this Worker, and then distribute the matching desktop build in one maintenance window.

## Cloudflare realtime migration

The Worker exposes a SQLite-backed Durable Object per Overlay ID so public URLs remain stable across TikTok username changes. Inside that Durable Object, TikTok `roomId` scopes transient Goal, Widget, and Screen state. Reconnecting the same room preserves progress; activating a new room clears the previous room's transient state and rejects delayed updates from that room.

Available routes:

```text
GET /api/liveflow/health
POST /api/account/activate
POST /api/account/access
POST /api/account/username
WS  /ws/overlays/<overlay-id>/publisher
WS  /ws/overlays/<overlay-id>/goals/<metric>
WS  /ws/overlays/<overlay-id>/screens/<1-8>
WS  /ws/overlays/<overlay-id>/widgets/<gift-feed|chat|top-gifter|top-liker>
GET /<overlay-id>/media/video/<asset-id>
GET /<overlay-id>/media/picture/<asset-id>
```

Account and publisher routes require `Authorization: Bearer <Supabase access token>`. Login activation records the newest Supabase `session_id` as the only active LiveFlow session and requests `scope=others` revocation for older refresh tokens. A new publisher connection closes the previous publisher with close code `4001`, causing the old desktop to clear its local session. Subscriber routes do not expose publisher credentials. Publisher authorization is revalidated by the Worker on each reconnect.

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
https://liveflow-overlay.<account>.workers.dev/48372615/screen/1
https://liveflow-overlay.<account>.workers.dev/48372615/goal/likes
https://liveflow-overlay.<account>.workers.dev/48372615/widget/gift-feed
```

URL Widget production tidak memerlukan query parameter. Konfigurasi warna, background, accent, jumlah item, dan status aktif diterima dari publisher lalu disertakan pada state realtime Widget. Font dan ukuran teks bersifat tetap.

Transparent overlays show nothing until an Action is received. Test rendering without the desktop publisher by adding `demo=1`:

```text
https://liveflow-overlay.<account>.workers.dev/48372615/screen/1?demo=1
https://liveflow-overlay.<account>.workers.dev/48372615/widget/top-gifter?demo=1
```

Add `debug=1` to display connection diagnostics. Do not use debug mode in the permanent TikTok LIVE Studio Browser Source URL.

## Local verification

```powershell
cd cloud-overlay
npm install
npm test
npm run build
```
