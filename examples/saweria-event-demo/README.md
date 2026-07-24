# LiveFlow Saweria Event Bridge Demo

This isolated prototype validates Saweria Donation and MediaShare detection before any code is added to the main LiveFlow Studio application.

## What it proves

- A public Cloudflare Worker callback can receive a Saweria-shaped payload.
- A Durable Object can forward the callback to one active browser session over a hibernatable WebSocket.
- The Saweria stream key remains in the browser and is not sent to or stored by the Worker.
- The browser can verify the community-documented HMAC-SHA256 callback signature.
- A verified donation can match an amount rule and produce a mock Action execution.
- A payload containing media can be classified as MediaShare and matched by a specific Event rule.
- The latest callback can be inspected as sanitized JSON; sensitive fields and URL query strings are redacted first.
- Replayed callbacks with the same donation ID are ignored, so one donation cannot execute the mock Action twice.
- Callback payloads and session history are not persisted.

The currently indexed Saweria webhook description is unofficial and may be outdated. The MediaShare simulator uses a deliberately synthetic `media` object based on an older community EventSource example. A real MediaShare callback must be captured before production field mapping is finalized.

## Local demo

```powershell
cd "C:\Users\masju\OneDrive\Documents\GitHub\New LiveFlow\examples\saweria-event-demo"
npm install
npm run dev
```

Open <http://127.0.0.1:4190>, enter any temporary demo stream key, select Donation or MediaShare, and click **Send simulated Saweria event**. The inspector shows the sanitized payload and detected event kind. Click **Replay last callback** to verify that the same donation ID is detected and ignored.

## Public callback test

Deploy this demo as its own Worker, not as the production overlay Worker:

```powershell
npm run deploy
```

Then open the deployed URL, keep it open, enter the real stream key locally, copy the callback URL into Saweria, and send the smallest supported real Donation or MediaShare. Copy only the sanitized inspector JSON when field mapping needs to be reviewed.

Do not commit, screenshot, log, or share the Saweria stream key. Delete the demo Worker after testing if it is no longer needed.

## Explicit non-goals

- No integration with the main Action engine.
- No Minecraft, audio, overlay, or keystroke execution.
- No Supabase access.
- No donation persistence.
- No production credential storage.
