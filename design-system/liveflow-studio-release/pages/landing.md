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
6. Version-matched latest release highlights.
7. Installer and portable download cards with checksums.
8. Categorized product FAQ and Telegram support CTA.

- Every main section with an anchor ID uses a minimum height of one viewport (`100vh`, enhanced with `100dvh`) and may grow when its content needs more space.
- `#top` fills at least the visible viewport remaining below the sticky header (`100dvh - header height`) and grows when content cannot fit safely, so hero elements never overlap.
- Scale hero typography and vertical spacing down on short viewports. Keep all essential content in normal flow; decorative floating chips must sit outside the app preview or be hidden when vertical space is limited.
- Balance the hero headline and cap its responsive font size so meaningful phrases do not collapse into one-word lines on desktop and tablet widths.
- On desktop, keep anchored content sections visually contained within a viewport where their content density allows it: use a balanced three-column Features grid and a split Download layout with packages and verification grouped together. On mobile, allow sections to grow in normal flow instead of overlapping content.
- Keep capability cards on a consistent four-part hierarchy: icon and left-aligned category metadata, title, summary, then a vertical proof list. Category labels remain at least 12px and sit beside the icon. Use three columns only when card content remains readable, reduce to two columns on tablet widths, and one column on narrow screens.
- Hide the decorative product preview at widths up to 900px so the essential hero copy, actions, and trust strip remain inside the first viewport.

## Interaction Rules

- All interactive targets are at least 44px tall.
- Use inline outline SVG icons with a consistent 2px stroke.
- Use transform and opacity only for reveal motion; disable reveals when `prefers-reduced-motion` is active.
- Load product capabilities and FAQ content from the reviewed product catalog rather than duplicating it in page markup.
- Load version, release assets, sizes, and checksums from the same-origin generated release snapshot; validate the complete snapshot before applying any value.
- Match curated English highlights to the exact release version. Never label older highlights as current when a new release has no matching copy.
- Fall back to the official `/releases/latest` page without version-specific checksums when release data is unavailable or invalid.
- Never use browser `alert`, `confirm`, or `prompt`; report copy/API state inline through an accessible live region.

## Motion System

- Give every anchored section one finite entrance choreography: hero lettering and preview, process connector and icons, capability card accents, release numbers, download packages, FAQ tabs, and footer links.
- Use the shared reveal class for section headings, cards, lists, and content groups. Stagger siblings by 55 ms and cap the visible sequence at eight timing positions so large data sets do not feel slow.
- Keep primary entrances between 420 and 850 ms. Use the playful easing token for small pop and rotation accents, and the standard ease for larger surfaces.
- Use hover and keyboard-focus microinteractions on controls and cards, but keep movement subtle enough that text remains stable and readable.
- Animate only `transform` and `opacity`. Do not use parallax, scroll-jacking, infinite decorative loops, or layout-changing properties.
- Keep the no-JavaScript state visible. Under `prefers-reduced-motion: reduce`, reveal all content immediately, remove decorative hover transforms, and reduce every animation and transition to an effectively immediate state.
- Dynamically rendered cards must enter from the same hidden state, use the same transform and easing, and follow the shared 55 ms stagger. Hover motion must not alternate direction between otherwise equivalent cards.
- Equivalent capability cards keep the same playful hover response: lift, slight tilt, subtle scale, icon counter-rotation, and glow. Consistency means matching motion, not removing motion.
- On narrow screens, keep footer navigation in a balanced two-column grid and separate the legal row with its own divider and wrapping; do not collapse every footer item into one long vertical stack.
- On desktop and tablet, present all four footer links in one horizontal row instead of a stacked block on the right. Reserve the 2×2 link grid for narrow mobile screens only.
- Every FAQ item under Good to Know receives the same horizontal slide-pop and shared 55 ms stagger whenever its category is rendered. Use an exclusive accessible accordion: exactly one answer stays open, opening another closes the previous answer, and both states transition smoothly over 320 ms.

## Information Architecture

- Value proposition: explain the audience-to-Action outcome and provide the primary download.
- How it works: communicate the three-step mental model without repeating feature inventory.
- Capabilities: prove the stable product surface with concrete inputs, outputs, overlays, portability, and local-first boundaries.
- What's new: describe only the current version and link to the full official release notes.
- Download and trust: keep packages, integrity verification, requirements context, and safe fallback behavior together.
- FAQ: organize comprehensive product answers by task, showing one category at a time to avoid an unscannable wall of content.

Do not add a second installation walkthrough or final download banner. The download section and FAQ already handle those decisions.
