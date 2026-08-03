# LiveFlow Studio release landing page

Standalone GitHub Pages landing page for the public `LiveFlowStudio-Releases` repository.

Live site: <https://zufarrizal.github.io/LiveFlowStudio-Releases/>

## Data architecture

The page has no build step and no package dependencies. Its content is split by ownership so release updates cannot silently mix new binaries with old metadata.

- `index.html` contains semantic layout, evergreen positioning, and safe links to `/releases/latest`.
- `data/product.json` is the reviewed source for stable capabilities, categorized FAQ content, and version-matched English release copy.
- `data/release.json` is a generated snapshot of the latest public GitHub Release. Version, URLs, sizes, and SHA-256 values are validated as one unit before the browser uses them.
- `assets/app.js` validates both JSON sources, renders product content with DOM APIs, and handles navigation, FAQ tabs, viewport choreography, reveal states, and checksum copying.
- `assets/styles.css` contains the responsive design system, page styles, and reusable motion tokens.
- `.github/workflows/sync-release-data.yml` regenerates `data/release.json` whenever a GitHub Release is published.

If release data is missing or invalid, the page keeps only safe `/releases/latest` links and does not display cached version-specific checksums. If English release copy has not been reviewed for the exact current version, the page shows neutral release guidance instead of older highlights.

## Motion system

Each anchored section has a one-shot entrance sequence when it reaches the viewport. The shared reveal system applies a short 55 ms stagger within each section, while section-specific motion gives the hero, process steps, capability cards, release items, download packages, FAQ tabs, and footer distinct visual character.

- Keep animation on `transform` and `opacity`; do not animate layout properties.
- Keep decorative sequences finite. Do not add infinite loops, scroll-jacking, or motion that blocks reading and interaction.
- Reuse `--motion-fast`, `--motion-standard`, `--ease`, and `--ease-playful` before adding another timing token.
- New content that needs a viewport reveal should use the reusable `reveal` class.
- Every new animation must have a safe final state when JavaScript is unavailable.
- `prefers-reduced-motion: reduce` must show all content immediately and suppress decorative transforms.

## Update product content

Review `data/product.json` against the application `README.md`, changelog, and current behavior whenever stable capabilities change.

1. Update `reviewedForVersion` and `reviewedAt`.
2. Update capability or FAQ entries without duplicating the same information in `index.html`.
3. Add an English `releaseCopy.<version>` entry only when its summary and highlights have been verified for that exact version.
4. Validate the JSON and preview every FAQ category.

## Release automation

The Pages repository must keep `.github/workflows/sync-release-data.yml`. On `release.published`, the workflow:

1. Reads the latest release with the repository-scoped GitHub token.
2. Requires the expected installer, portable ZIP, and `SHA256SUMS.txt` filenames for the semantic version.
3. Verifies every asset URL belongs to the official release path.
4. Matches both SHA-256 values to the exact filenames.
5. Commits `data/release.json` only when the validated snapshot changed.

The workflow can also be run manually with `workflow_dispatch`. It does not create a release or tag.

## Preview locally

From this directory:

```powershell
python -m http.server 4173
```

Then open `http://localhost:4173`. Opening `index.html` directly with `file://` is unsupported because the page loads same-origin JSON files.

When changing motion, verify at minimum 1366×768, 1024×768, and 375×812. Scroll through every section once, then repeat with reduced motion enabled. Confirm that all reveal elements become visible, no section gains horizontal overflow, and mobile sections grow without content overlap.

## Publish to the release repository

1. Copy `index.html`, `assets`, `data`, and `.github/workflows/sync-release-data.yml` to the matching paths in `LiveFlowStudio-Releases`.
2. Commit the files to its default branch.
3. Enable GitHub Pages from the default branch root if it is not already active.
4. Run **Sync landing release data** once after first installation.
5. Confirm downloads, navigation, all FAQ categories, checksums, and responsive layout on the published URL.

Publishing is separate from creating a GitHub Release. Do not publish a release or push a tag without explicit approval.
