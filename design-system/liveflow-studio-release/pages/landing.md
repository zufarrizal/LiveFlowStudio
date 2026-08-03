# Landing Page Override

This page inherits `../MASTER.md` except for the rules below.

## Direction

- Keep the OLED-dark foundation, but use LiveFlow Studio's existing pink and cyan accents to connect the landing page with the desktop application.
- The visual mood is playful, energetic, and trustworthy rather than corporate or childish.
- Use an editorial hero paired with a code-native product preview. Avoid stock photography, fake testimonials, and invented usage metrics.
- Keep one dominant action: download the Windows installer. Portable download and release notes remain secondary.

## Page Palette

| Role | Value |
|---|---|
| Background | `#0b0b16` |
| Elevated background | `#121321` |
| Card | `#191a2b` |
| Foreground | `#f8f7ff` |
| Muted foreground | `#b7b7c9` |
| Pink brand | `#ff4f87` |
| Pink strong | `#e52f6a` |
| Cyan brand | `#38c8ed` |
| Green success | `#45dd91` |
| Yellow playful accent | `#ffd166` |
| Purple playful accent | `#9b7bff` |
| Border | `#30324a` |
| Focus ring | `#7de3ff` |

## Typography

- Heading: Fredoka, 600-700.
- Body and controls: Nunito, 400-800.
- Use rounded display type only for headings; keep technical and security content in Nunito or a system monospace stack.
- Use `letter-spacing: 0` for every text style on this landing page.

## Layout

1. Sticky navigation with the installer CTA.
2. Hero with release status, clear value proposition, and product preview.
3. Compact trust strip.
4. Three-step interaction flow.
5. Feature bento grid.
6. Version 1.2.0 highlights.
7. Installer and portable download cards with checksums.
8. Requirements and installation guidance.
9. FAQ and Telegram support CTA.

- Every main section with an anchor ID uses a minimum height of one viewport (`100vh`, enhanced with `100dvh`) and may grow when its content needs more space.
- `#top` fills at least the visible viewport remaining below the sticky header (`100dvh - header height`) and grows when content cannot fit safely, so hero elements never overlap.
- Scale hero typography and vertical spacing down on short viewports. Keep all essential content in normal flow; decorative floating chips must sit outside the app preview or be hidden when vertical space is limited.
- Balance the hero headline and cap its responsive font size so meaningful phrases do not collapse into one-word lines on desktop and tablet widths.
- On desktop, keep anchored content sections visually contained within a viewport where their content density allows it: use a compact four-column Features grid and a split Download layout with packages and verification grouped together. On mobile, allow sections to grow in normal flow instead of overlapping content.
- Hide the decorative product preview at widths up to 900px so the essential hero copy, actions, and trust strip remain inside the first viewport.

## Interaction Rules

- All interactive targets are at least 44px tall.
- Use inline outline SVG icons with a consistent 2px stroke.
- Use transform and opacity only for reveal motion; disable reveals when `prefers-reduced-motion` is active.
- Preserve bundled release links and content when GitHub's API cannot be reached.
- Never use browser `alert`, `confirm`, or `prompt`; report copy/API state inline through an accessible live region.
