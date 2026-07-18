# LiveFlow Studio

Private desktop automation workspace for TikTok LIVE interactions using Wails, React, TypeScript, Go, SQLite, and a pinned TikPirate `live-go` source snapshot.

## Backend status

The Go backend currently provides:

- direct TikPirate LIVE ingestion with reconnect supervision;
- an in-memory-only event pipeline, deduplication, rule matching, cooldowns, points, and gift-combo handling;
- SQLite persistence for settings, actions, event rules, timers, overlay screens, and current point balances only;
- eight HTTPS cloud overlay screens over Cloudflare Workers, with a Durable Object WebSocket publisher running in parallel with Supabase Realtime during migration and a loopback media server retained for local audio and fallback;
- in-memory Live Monitor, timer execution, and Event Simulator;
- automatic gift/share/chat-minute points, subscriber multipliers, fractional carry, and level recalculation;
- loopback-only OBS, Streamer.bot, and Minecraft connection tests;
- configuration-only JSON import/export that excludes events, execution history, and point balances;
- Wails bindings for the desktop frontend.

TikTok event payloads and execution history are never written to SQLite, JSONL, or another file. Visual Action jobs are delivered transiently through the Cloudflare publisher and the temporary Supabase Realtime fallback; TikTok username access is checked through a Supabase RPC, while application settings and automations remain local.

During the Cloudflare migration, the desktop publisher can be enabled without committing a secret:

```powershell
$env:LIVEFLOW_CLOUD_PUBLISHER_TOKEN="the-token-configured-for-this-username"
.\build\bin\LiveFlowStudio.exe
```

The token must match the username entry in the Worker's encrypted `PUBLISHER_TOKENS_JSON` secret. This environment variable is an interim provisioning mechanism until Supabase Auth supplies the publisher credential automatically.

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
