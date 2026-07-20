# LiveFlow Admin

Owner-only local Go/Wails application for managing LiveFlow Studio access in Supabase.

## Capabilities

- verify and store a Supabase `sb_secret_...` key in Windows Credential Manager;
- list Supabase Auth users together with their single `liveflow_accounts` mapping;
- create an email/password Auth user plus its account mapping as one rollback-safe operation;
- create permanent access or a trial account with a configurable duration in days;
- edit the Auth email, TikTok username, active status, and optional custom password;
- show and extend account expiration while keeping permanent accounts without a countdown;
- reset a user password to `Live@3Flow` after confirmation;
- permanently delete a user; the account mapping is removed by the database cascade.

The application never returns the saved secret to the frontend and does not write it to SQLite, files, logs, source code, or generated builds. This executable is an owner tool and must never be sent to a buyer.

## Run in development

```powershell
cd admin-app
go run github.com/wailsapp/wails/v2/cmd/wails@v2.13.0 dev
```

## Portable build

```powershell
cd admin-app
go run github.com/wailsapp/wails/v2/cmd/wails@v2.13.0 build -platform windows/amd64
```

The executable is written to `build\bin\LiveFlowAdmin.exe`.

On first launch, use the project URL and a dedicated secret key from Supabase Dashboard > Project Settings > API Keys. The existing `liveflow_accounts` table and `get_my_tiktok_username()` function must already be installed from `../supabase/auth.sql`.
