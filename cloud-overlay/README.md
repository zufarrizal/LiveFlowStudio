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
VITE_SUPABASE_PRIVATE_CHANNEL=true
```

The publishable key is intended for browser use. Never add a Supabase secret key or `service_role` key to Cloudflare build variables prefixed with `VITE_`.

## Supabase preparation

1. Open Authentication > Providers and enable Anonymous Sign-Ins.
2. Run `supabase-realtime.sql` in the SQL Editor.
3. Keep Realtime private channels enabled.

The included policy lets anonymous overlay viewers receive messages but does not let them publish. A server-side publisher will be added separately; its secret must stay in a Supabase Edge Function or Cloudflare Worker secret.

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
