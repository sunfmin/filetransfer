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
              ┌───────┴────────┐       ┌───────┴─────────┐
        filetransfer (Go CLI)         AriaNg (vendored, opened via file://)
        lazy-starts the Engine,       progress bars, speed, size, ETA,
        addUri / list / control       pause / resume — no code we wrote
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

filetransfer list                 # all transfers as a table
filetransfer status [gid]         # one transfer (or all)
filetransfer window               # open the progress window on demand
filetransfer pause|resume|cancel <gid>
filetransfer daemon start|stop|status
```

- **Destination** defaults to the current directory (`--dir` to change).
- **Big files** (>50 MB or unknown size) auto-open the AriaNg progress window; small files
  stay quiet and just print a progress URL. `--window` forces it, `--no-window` suppresses it.
- **Defaults:** `-x16 -s16 -k1M -j5 -c` — up to 16 parallel segments per file across 16
  connections, up to 5 files at once, always resuming.

## How it works

- The **Engine** is `aria2c --enable-rpc`, started lazily on the first download and left
  resident. It owns every transfer; the CLI and the browser UI are both thin RPC clients.
  That is why closing the window or ending the session never stops a download — neither owns
  it, the Engine does. Stop it explicitly with `filetransfer daemon stop`.
- The **UI** is AriaNg's self-contained AllInOne build, embedded in the binary, written to
  `~/.filetransfer/ariang.html`, and opened via a `file://` URL with the RPC host, port, and
  secret pre-filled — zero configuration.
- State lives in `~/.filetransfer/` (`secret`, `aria2.session`, `aria2.log`). The session file
  makes downloads resume across Engine restarts.

## Scope

v1 is **download-only** (aria2 does not upload). Uploads are a planned second engine (rclone).
See [`docs/adr/`](docs/adr) for the design decisions and [`CONTEXT.md`](CONTEXT.md) for the
domain vocabulary.

## Requirements

macOS (uses `open` to launch the browser) · aria2 · Go 1.26+ to build.
