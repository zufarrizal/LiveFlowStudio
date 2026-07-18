# LiveFlow Cloud Overlay

Cloudflare-hosted transparent overlay for TikTok LIVE Studio and OBS. This project receives transient `ExecutionJob` broadcasts from Supabase Realtime and never stores TikTok events.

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

Add these build environment variables:

```text
VITE_SUPABASE_URL=https://aarxesjnparsdpzrjbpt.supabase.co
VITE_SUPABASE_PUBLISHABLE_KEY=<the project's publishable key>
```

These are optional overrides. The current Supabase project URL and publishable browser key are compiled as defaults so a clean Cloudflare deployment connects immediately.

The publishable key is intended for browser use. Never add a Supabase secret key or `service_role` key to Cloudflare build variables prefixed with `VITE_`.

## Supabase Realtime mode

The current desktop integration sends transient jobs through the public Realtime Broadcast REST endpoint using the project's publishable key. Broadcast payloads are delivered to connected overlays and are not inserted into an application event table. Full private-channel authorization requires the planned Supabase Auth login stage.

## Cloudflare realtime migration: stage 1

The Worker now also exposes a SQLite-backed Durable Object per username. This is a parallel migration path; the browser overlay continues using Supabase Realtime until the Go publisher and browser subscribers are switched in later stages.

Available routes:

```text
GET /api/liveflow/health
WS  /ws/users/<username>/publisher
WS  /ws/users/<username>/goals/<metric>
WS  /ws/users/<username>/screens/<1-8>
```

The publisher route requires `Authorization: Bearer <token>`. Configure the username-to-token map as a Cloudflare encrypted secret:

```powershell
npx wrangler secret put PUBLISHER_TOKENS_JSON
```

Secret value example (do not commit a real token):

```json
{"waletagensi":"a-long-random-token"}
```

For local Worker development, copy `.dev.vars.example` to `.dev.vars` and replace its sample token. Subscriber routes do not expose publisher credentials. A newly connected publisher replaces the previous publisher for that username.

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
