# LiveFlow Admin

Owner-only local Go/Wails application, currently version 1.1.0, for managing LiveFlow Studio access in Supabase.

## Capabilities

- verify and store a Supabase `sb_secret_...` key in Windows Credential Manager;
- list Supabase Auth users together with their single `liveflow_accounts` mapping;
- create an email/password Auth user plus its account mapping as one rollback-safe operation;
- create permanent access or a trial account with a configurable duration in days;
- edit the Auth email, TikTok username, active status, and optional custom password;
- show and extend account expiration while keeping permanent accounts without a countdown;
- reset a user password to a unique value entered for that operation;
- show whether the account has claimed a device binding and atomically revoke the old device token before resetting both hashes for an authorized computer replacement;
- permanently delete a user; the account mapping is removed by the database cascade.

The application never returns the saved Supabase secret to the frontend and does not write it to SQLite, files, logs, source code, or generated builds. Account passwords have no shared default, are entered explicitly for create/reset operations, and are never repeated in notifications. This executable is an owner tool and must never be sent to a buyer.

## Run in development

```powershell
cd admin-app
go run github.com/wailsapp/wails/v2/cmd/wails@v2.13.0 dev
```

## Portable build

Run from the repository root:

```powershell
.\scripts\build-common.ps1 -Target Admin
```

The pinned build script uses Wails CLI `v2.13.0`. The executable is written to `admin-app\build\bin\LiveFlowAdmin.exe`.

On first launch, use the project URL and a dedicated secret key from Supabase Dashboard > Project Settings > API Keys. The current `liveflow_accounts` columns plus device-aware RPCs must already be installed from `../supabase/auth.sql`. Resetting a device binding revokes the previous installation token first, then lets the next successful login from a new installation identity claim the new device and its current IP. Network changes on the already-bound device do not require a reset.
