# Future Update: Comment-to-Speech (Multilingual TTS)

**Status:** Deferred candidate - do not implement yet  
**Purpose:** Preserve the agreed direction so a future implementation can begin without repeating product research.

## Product goal

Add a local Action named `Speak Text (TTS)` that can read TikTok comments and other event text through the streamer's PC. It must not require an Overlay Screen, Cloudflare, Supabase Storage, or permanent event storage.

Typical flow:

```text
TikTok event -> moderation -> language selection -> bounded queue -> Windows TTS -> local audio output
```

The Action should support templates such as `{username} says {comment}` and remain compatible with the existing transient event pipeline. SQLite stores settings only; received comments and generated audio are not retained.

## Technical direction

1. Do not use the browser Web Speech API as the primary production engine. LiveFlow Studio runs in Wails through WebView2, so browser-specific speech behavior is not a reliable cross-installation contract.
2. Use a backend Go `TTSEngine` abstraction with a Windows-native provider.
3. Prefer one long-lived asynchronous Windows speech worker instead of creating a process or synthesizer for every comment.
4. Load and cache the installed Windows voice list once when TTS is enabled.
5. Keep Web Speech available only for development preview or an emergency fallback.
6. Leave a provider boundary for an optional cloud-quality voice service in a later release. Cloud TTS must remain opt-in because it adds network use, credentials, latency, and operating cost.

Relevant platform references:

- <https://learn.microsoft.com/en-us/uwp/api/windows.media.speechsynthesis>
- <https://learn.microsoft.com/en-us/previous-versions/windows/desktop/ee125075(v=vs.85)>
- <https://wails.io/docs/guides/windows/>

## Language strategy

Provide three modes:

- `Fixed language`: use one selected language and voice.
- `Automatic`: detect the language after a comment passes moderation.
- `Default + script detection` (recommended lightweight default): identify distinctive scripts such as Japanese, Korean, Arabic, Cyrillic, and Han characters; use the streamer's default language for ambiguous Latin text.

Use a small local language detector only for sufficiently long Latin comments. Short phrases such as `gg`, `nice`, or `gas` should use the configured default voice.

Voice fallback order:

```text
Exact locale -> same base language -> streamer default voice -> Windows default voice
```

If a required voice is not installed, show a clear status and installation guidance instead of silently failing.

## Required Action settings

- Text template with event variables.
- Language mode and default language.
- Voice mapping per language.
- Volume, rate, and pitch.
- Read or omit username.
- Maximum comment length.
- Maximum queue length.
- Cooldown per viewer ID.
- Maximum speech duration.
- Queue overflow policy.
- URL removal, emoji-only filtering, repeated-character filtering, and blocked words.
- Audience permissions: everyone, subscriber, moderator, or username allowlist.
- `Test Voice` and `Stop and Clear Queue` controls.

Emergency Stop must cancel the current speech and clear the queue.

## Lightweight runtime limits

Recommended initial defaults:

- One speech worker.
- Queue limit: 10 comments.
- Comment limit: 120 characters.
- Viewer cooldown: 5 seconds.
- Maximum speech duration: approximately 8 seconds.
- Synthesize only the next accepted entry, not the entire queue in advance.
- Start the worker only when at least one enabled Action uses TTS.
- No polling and no network request for the native provider.

Queue overflow options can include dropping the newest entry, dropping the oldest entry, or prioritizing moderator/subscriber events. Gift Actions should be able to take priority over ordinary comments.

## Suggested implementation phases

1. Add the TTS domain settings and `TTSEngine` interface without exposing unfinished production UI.
2. Implement and test the Windows-native voice provider, voice discovery, bounded queue, cancellation, and shutdown.
3. Add moderation, viewer-ID cooldown, language selection, and fallback behavior.
4. Add `Speak Text (TTS)` to the Action editor and Event Simulator.
5. Integrate Emergency Stop and local audio status feedback.
6. Run multilingual, queue-overflow, reconnect, and long-session tests before enabling the production feature flag.

## Acceptance criteria

- Comments are spoken once and in event order unless the configured overflow policy drops them.
- Repeated events, reconnects, and gift-combo processing do not duplicate speech.
- UI remains responsive while speech is playing.
- Unsupported or missing voices fall back predictably.
- Emergency Stop responds immediately.
- No raw comment, generated speech, or queue history remains after the session.
- TTS continues to work without internet when using installed Windows voices.
