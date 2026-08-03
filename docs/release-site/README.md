# LiveFlow Studio release landing page

Standalone GitHub Pages landing page for the public `LiveFlowStudio-Releases` repository.

Live site: <https://zufarrizal.github.io/LiveFlowStudio-Releases/>

## Structure

- `index.html` contains semantic page content and metadata.
- `assets/styles.css` contains the responsive design system and page styles.
- `assets/app.js` handles the accessible mobile navigation, reveal states, checksum copying, and optional GitHub release refresh.

The page has no build step and no package dependencies. Static version 1.2.0 links and checksums remain usable when the GitHub API cannot be reached. At runtime, the script only verifies version 1.2.0 assets hosted under the official `zufarrizal/LiveFlowStudio-Releases` GitHub release path, preventing a newer release URL from being paired with stale checksums.

## Preview locally

From this directory:

```powershell
python -m http.server 4173
```

Then open `http://localhost:4173`.

## Publish to the release repository

1. Copy `index.html` and the `assets` directory to the root of `LiveFlowStudio-Releases`.
2. Commit the files to its default branch.
3. In the repository settings, enable GitHub Pages from the default branch root.
4. Confirm downloads, navigation, checksums, and mobile layout on the published URL.

Publishing is intentionally separate from source preparation and must only be performed after approval.
