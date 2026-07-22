# Event List Box Demo

A standalone prototype for reviewing the event list layout before adding it to LiveFlow Studio.

## Run the demo

Double-click `run-demo.bat`, then open:

```text
http://127.0.0.1:4180
```

Close the demo terminal window to stop the server.

## Included features

- Sample data represents existing saved events rather than a separate gift list.
- Gift events use local gift images; Join, Follow, Chat, Share, and other events use Font Awesome icons.
- Each event can be shown or hidden without modifying the original event.
- Event captions and PNG exports use the locally bundled Luckiest Guy font.
- Search by event name or trigger type.
- Show-all and hide-all controls.
- Four-row grid with 4–8 items per row and automatic pagination.
- Export the current page as a transparent or dark-background 1920×1080 PNG.

This demo does not read the database, connect to TikTok, or modify the main application.

Luckiest Guy is distributed under the Apache License 2.0. Its license is included in `assets/fonts/luckiest-guy/LICENSE.txt`.
