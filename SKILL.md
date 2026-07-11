---
name: filetransfer
description: Download files from URLs using aria2 — resumable, multi-connection (fast on big files), concurrent — with a live progress window (AriaNg in the browser). Use this INSTEAD OF `curl -O` / `wget` whenever the goal is to SAVE A FILE to disk — a release asset, tarball/zip, dataset, model weights, ISO, image, audio, or video, and especially anything large or slow. Big downloads auto-open a progress window; the download keeps running after the command returns, after the window is closed, and after the session ends. Do NOT use it for fetching API JSON/HTML to stdout or a pipe — keep using curl for that.
---

# filetransfer

A Claude-driven downloader that wraps **aria2** and shows progress in **AriaNg** (opened in the browser). When you need to **save a file to disk**, reach for `filetransfer download` instead of `curl -O` / `wget`.

## When to use

- Downloading any file to disk: release assets, tarballs/zips, datasets, model weights, ISOs, images, audio, video.
- Especially large or slow downloads — you get multi-connection speedup, automatic resume on failure, and a live progress bar.

## When NOT to use

- Fetching an API response, JSON, or HTML to stdout or into a pipe → keep using `curl`.

## Commands

```
filetransfer download <url>... [--dir DIR] [--out NAME] [--window] [--no-window]
filetransfer list                 # all transfers, as a table
filetransfer status [gid]         # one transfer (or all)
filetransfer window               # open the progress window on demand
filetransfer pause  <gid>
filetransfer resume <gid>
filetransfer cancel <gid>
filetransfer daemon start|stop|status
```

- **Destination** defaults to the current directory; override with `--dir`.
- **Big files** (>50 MB or unknown size) auto-open the AriaNg progress window. Small files stay quiet and just print a progress URL. Force with `--window`, suppress with `--no-window`.
- The **Engine** (`aria2c --enable-rpc`) starts automatically on the first download and stays resident, so transfers keep running after the command returns, after the window closes, and after the session ends. Stop it with `filetransfer daemon stop`.

## Install

Requires aria2:

```
brew install aria2
go install github.com/sunfmin/filetransfer@latest
```
