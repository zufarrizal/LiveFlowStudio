# LiveFlow Saweria Event Bridge Demo

This isolated prototype validates the Saweria donation-to-Event flow before any code is added to the main LiveFlow Studio application.

## What it proves

- A public Cloudflare Worker callback can receive a Saweria-shaped payload.
- A Durable Object can forward the callback to one active browser session over a hibernatable WebSocket.
- The Saweria stream key remains in the browser and is not sent to or stored by the Worker.
- The browser can verify the community-documented HMAC-SHA256 callback signature.
- A verified donation can match an amount rule and produce a mock Action execution.
- Replayed callbacks with the same donation ID are ignored, so one donation cannot execute the mock Action twice.
- Callback payloads and session history are not persisted.

The currently indexed Saweria webhook description is unofficial and may be outdated. A real callback must be tested before this format is used by the production application.

## Local demo

```powershell
cd "C:\Users\masju\OneDrive\Documents\GitHub\New LiveFlow\examples\saweria-event-demo"
npm install
npm run dev
```

Open <http://127.0.0.1:4190>, enter any temporary demo stream key, and click **Send simulated Saweria donation**. Click **Replay last callback** to verify that the same donation ID is detected and ignored.

## Public callback test

Deploy this demo as its own Worker, not as the production overlay Worker:

```powershell
npm run deploy
```

Then open the deployed URL, keep it open, enter the real stream key locally, copy the callback URL into Saweria, and send the smallest supported real donation.

Do not commit, screenshot, log, or share the Saweria stream key. Delete the demo Worker after testing if it is no longer needed.

## Explicit non-goals

- No integration with the main Action engine.
- No Minecraft, audio, overlay, or keystroke execution.
- No Supabase access.
- No donation persistence.
- No production credential storage.
