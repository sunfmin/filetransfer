# No custom UI — reuse AriaNg in the browser

The Progress window is not something we build. We vendor **AriaNg** (a mature static web
UI for aria2), embed its self-contained AllInOne build in the binary, write it to
`~/.filetransfer/ariang.html`, and `open` it in the default browser via a `file://` URL
with the Engine's RPC endpoint and secret pre-filled. Because the AllInOne build is fully
self-contained, no static server is needed. v0 is a browser tab, not a native app window.

## Considered Options

- **Build a custom progress window** (Tauri / Electron / SwiftUI) — deferred; it's real
  front-end work for a view AriaNg already provides.
- **Thin native window shell wrapping AriaNg** — deferred; a later upgrade if a browser tab
  proves insufficient as the "popup window."

## Consequences

- We write **zero** front-end code; the UI looks like AriaNg and customization is limited.
- Big downloads (> ~50MB or unknown size) auto-open the tab; small ones stay silent.
- When uploads ship, AriaNg (an aria2-only UI) won't show them — the upload half will need
  its own view.
