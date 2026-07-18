# LiveFlow Studio

Private desktop automation workspace for TikTok LIVE interactions using Wails, React, TypeScript, Go, SQLite, and a pinned TikPirate `live-go` source snapshot.

## Backend status

The Go backend currently provides:

- direct TikPirate LIVE ingestion with reconnect supervision;
- an in-memory-only event pipeline, deduplication, rule matching, cooldowns, points, and gift-combo handling;
- SQLite persistence for settings, actions, event rules, timers, overlay screens, and current point balances only;
- invite-only Supabase email/password login with automatic session restoration from Windows Credential Manager and an Admin-assigned TikTok username;
- eight HTTPS cloud overlay screens over Cloudflare Workers, with a Supabase-JWT-authenticated Durable Object WebSocket publisher running in parallel with Supabase Realtime during migration and a loopback media server retained for local audio and fallback;
- in-memory Live Monitor, timer execution, and Event Simulator;
- automatic gift/share/chat-minute points, subscriber multipliers, fractional carry, and level recalculation;
- loopback-only OBS, Streamer.bot, and Minecraft connection tests;
- configuration-only JSON import/export that excludes events, execution history, and point balances;
- Wails bindings for the desktop frontend.

TikTok event payloads and execution history are never written to SQLite, JSONL, or another file. Visual Action jobs are delivered transiently through the Cloudflare publisher and the temporary Supabase Realtime fallback; Supabase stores only Auth users and the account-to-TikTok username mapping, while application settings and automations remain local.

Before signing in, run [`supabase/auth.sql`](supabase/auth.sql) once in the Supabase SQL Editor, invite a user from Authentication > Users, and assign the user a TikTok username with the commented Admin query at the bottom of that file. Public registration is intentionally unavailable.

The desktop app uses the signed-in user's short-lived Supabase access token for the Cloudflare publisher. No customer needs to configure a publisher token. The old environment token remains available only as a migration fallback:

```powershell
$env:LIVEFLOW_CLOUD_PUBLISHER_TOKEN="the-token-configured-for-this-username"
.\build\bin\LiveFlowStudio.exe
```

When the fallback is used, the token must match the username entry in the Worker's encrypted `PUBLISHER_TOKENS_JSON` secret.

## Frontend development

```powershell
cd frontend
npm install
npm run dev
```

Setup, Actions & Events, Overlays, Event Simulator, media persistence, connection tests, and the shared application shell are connected to the Go backend.

You can configure the project by editing `wails.json`. More information about the project settings can be found
here: https://wails.io/docs/reference/project-config

## Live Development

Run this from the project root to open the desktop app with hot reload:

```powershell
go run github.com/wailsapp/wails/v2/cmd/wails@v2.13.0 dev
```

## Development build

```powershell
go run github.com/wailsapp/wails/v2/cmd/wails@v2.13.0 build -platform windows/amd64
```

The Windows binary is generated at `build\bin\LiveFlowStudio.exe`.

## Local account administration

`admin-app` is a separate owner-only Wails/Go application for registering and managing Supabase Auth users. Registration synchronizes both `allowed_tiktok_users` and `liveflow_accounts`, with rollback if any write fails. Its Supabase secret is entered on first launch and stored in Windows Credential Manager; it is never compiled into either executable.

Build the portable Admin application separately:

```powershell
cd admin-app
go run github.com/wailsapp/wails/v2/cmd/wails@v2.13.0 build -platform windows/amd64
```

The output is `admin-app\build\bin\LiveFlowAdmin.exe`. Never distribute this owner tool or its saved Windows credential to buyers.

## Commercial Windows release

Install NSIS, then run the release script from the project root:

```powershell
winget install NSIS.NSIS --silent
powershell -ExecutionPolicy Bypass -File .\scripts\build-release.ps1
```

The script runs Go and frontend verification, scans production source for common secret patterns, builds Windows amd64 with trimmed paths, generates a per-user NSIS installer with WebView2 bootstrapper, verifies the PE architecture, and writes the buyer package plus SHA-256 checksum to `release\LiveFlowStudio-1.0.0`.

See `RELEASE_CHECKLIST.md` before sending a release to a buyer. Commercial releases should be code-signed before distribution.

## Private repository policy

This repository contains proprietary LiveFlow Studio source and must remain private. Never commit customer databases, media, Minecraft worlds, TikTok cookies, Supabase privileged keys, signing certificates, or generated release artifacts. The modified TikTok connector snapshot is intentionally committed under `third_party/live-go` so a clean private clone is self-contained and reproducible.
