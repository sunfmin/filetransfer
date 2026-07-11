# Use aria2 as the Engine, run as a JSON-RPC daemon

The Engine is `aria2c --enable-rpc` — one long-lived aria2 daemon on `localhost` that
owns all Transfers. The Wrapper (CLI) and the Progress window are both thin JSON-RPC
clients; aria2's RPC interface plus its saved session file are the single source of
truth. This is why closing the window or exiting the CLI never stops a download:
neither owns the Transfer, the Engine does.

## Considered Options

- **Build our own transfer engine** — rejected; aria2 already does resume, multi-connection
  segmented downloads, and concurrency, battle-tested.
- **Per-task detached process, no central daemon** (an earlier direction) — rejected once we
  chose aria2, because `aria2c --enable-rpc` is itself a single daemon with one RPC endpoint,
  which removes the need to aggregate N processes and coordinate a global concurrency cap by hand.
- **rclone only** — rclone can upload and download under one `rcd` daemon, but we'd lose aria2's
  multi-connection segmented downloads and BitTorrent/Metalink support. Deferred: rclone is the
  likely engine for the upload half when that ships.

## Consequences

- aria2 does **not** upload. Uploads are out of scope for v1 and will need a second engine
  (rclone is installed and is the leading candidate).
