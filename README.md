# filetransfer

A Claude-driven downloader. It **wraps [aria2](https://aria2.github.io/)** and shows live
progress in **[AriaNg](https://github.com/mayswind/AriaNg)** (opened in your browser).
Claude calls `filetransfer download <url>` instead of `curl -O`/`wget`; downloads are
resumable, multi-connection (fast on big files), and keep running after the command
returns, after the window is closed, and after the session ends.

```
                    aria2c --enable-rpc --daemon   ← the Engine (single source of truth)
                    :6800  resume / segmented / concurrent / session-persisted
                      ▲ JSON-RPC (HTTP)        ▲ JSON-RPC (WebSocket)
              ┌───────┴────────┐       ┌───────┴──────────────────────────┐
        filetransfer (Go CLI)         Manager  (filetransfer __manager, :6801)
        lazy-starts Engine+Manager,   • serves AriaNg over http:// (progress UI)
        download / hf / verify        • retry supervisor: re-adds errored transfers
                                        with a fresh signed URL, auto-verifies repos
```

## Install

```sh
brew install aria2                                  # the download engine
go install github.com/sunfmin/filetransfer@latest   # the wrapper
```

## Usage

```sh
filetransfer download https://example.com/big.iso           # → current dir
filetransfer download <url> --dir ~/Downloads --out name.iso
filetransfer download <url1> <url2> <url3>                  # concurrent

filetransfer hf <repo>                          # download a whole HF repo → canonical store
filetransfer hf <repo> --include "vae/*" --include "*.json"   # subset (default: everything)
filetransfer hf <repo> --link ./models/foo      # also symlink a project path to the store copy
filetransfer verify <repo> [--fix]              # check sizes + sha256 in the store, repair

filetransfer list                 # all transfers as a table
filetransfer status [gid]         # one transfer (or all)
filetransfer window               # open the progress window on demand
filetransfer pause|resume|cancel <gid>
filetransfer daemon start|stop|status
```

- **Destination**: `download` defaults to the current directory (`--dir` to change). `hf`/`verify`
  always use the **canonical store** (see below) — never cwd-relative — so a repo can't be
  downloaded to two places.
- **Big files** (>50 MB or unknown size) auto-open the AriaNg progress window; small files
  stay quiet and just print a progress URL. `--window` forces it, `--no-window` suppresses it.
- **Defaults:** `-x16 -s16 -k1M -j5 -c` — up to 16 parallel segments per file across 16
  connections, up to 5 files at once, always resuming.

## Hugging Face (`hf`)

`filetransfer hf <repo>` resolves a repo's file list from the HF API and queues every file
through the Engine, preserving the repo's directory layout. By default it fetches the **whole
repo** — small config files come along automatically; use `--include`/`--exclude` (fnmatch
globs, `*` spans `/`) only to narrow it.

- **One canonical copy (no duplicate downloads).** Every repo resolves to a single, fixed
  location — `<store>/<repo>`, where `<store>` is `~/.filetransfer/models` (override with
  `FT_MODELS_DIR`). The path is a pure function of the repo id, independent of the working
  directory, so running `hf` from anywhere lands in the same place. Combined with the
  skip-complete / resume-partial checks, a given file is fetched at most once, machine-wide.
  To expose the files at a project path, use `--link DIR` — it creates a **symlink** into the
  store (one physical copy), never a second download.

- **Xet:** files on Hugging Face's Xet backend are served over plain HTTPS from the xet CDN
  bridge via their resolve URLs, so aria2 fetches them with no xet-specific code.
- **Idempotent:** re-running `hf` skips files already complete on disk, and for anything
  in-flight or partial it drops the stale transfer and re-adds the resolve URL — getting a
  **fresh signed URL** and **resuming** from the partial. Safe to run repeatedly.
- **Self-healing:** the Manager's supervisor re-adds any errored transfer with a fresh signed
  URL (HF's signed CDN links expire), so throttled or flaky downloads still finish.
- **Auto-verify:** each `hf` run records a manifest; once every file has landed, the Manager
  verifies sizes and sha256 (from the LFS/xet pointer) in the background and re-downloads any
  corrupt file. `filetransfer verify <repo> --dir ...` runs the same check on demand (`--fix`
  to repair). Gated/private repos: set `HF_TOKEN`. Mirrors: set `HF_ENDPOINT`.

## How it works

- The **Engine** is `aria2c --enable-rpc`, started lazily on the first download and left
  resident. It owns every transfer; the CLI and the browser UI are both thin RPC clients.
  That is why closing the window or ending the session never stops a download — neither owns
  it, the Engine does. Stop it explicitly with `filetransfer daemon stop`.
- The **Manager** (`filetransfer __manager`, port 6801) is a second resident process started
  lazily alongside the Engine. It (1) **serves** AriaNg's self-contained AllInOne build (embedded
  in the binary) over `http://127.0.0.1:6801` and opens it with the RPC host, port, and secret
  pre-filled, and (2) runs the **retry supervisor** and **auto-verify** loop. Serving over a real
  `http://` origin — rather than `file://` — is what makes AriaNg's localStorage and WebSocket
  connection reliable (a `file://` origin is `null`, which surfaced as intermittent
  "authentication failed").
- State lives in `~/.filetransfer/` (`secret`, `aria2.session`, `aria2.log`, `manager.log`,
  `manifests/`). The session file makes downloads resume across Engine restarts.

## Scope

v1 is **download-only** (aria2 does not upload). Uploads are a planned second engine (rclone).
See [`docs/adr/`](docs/adr) for the design decisions and [`CONTEXT.md`](CONTEXT.md) for the
domain vocabulary.

## Requirements

macOS (uses `open` to launch the browser) · aria2 · Go 1.26+ to build.
