// Command filetransfer is a Claude-driven downloader that wraps aria2.
//
// The download Engine (aria2c --enable-rpc) is started lazily on first use and
// stays resident until `daemon stop` or reboot. The progress UI is the vendored
// AriaNg web app, opened in the browser; closing it never stops a download.
package main

import (
	"fmt"
	"os"
)

const usage = `filetransfer — a Claude-driven downloader wrapping aria2

Usage:
  filetransfer download <url>... [--dir DIR] [--out NAME] [--window] [--no-window]
  filetransfer hf <repo> [--include GLOB]... [--exclude GLOB]... [--revision REV] [--repo-type model|dataset|space] [--link DIR]
  filetransfer verify <repo> [--include GLOB]... [--fix]
  filetransfer list
  filetransfer status [gid]
  filetransfer window
  filetransfer pause  <gid>
  filetransfer resume <gid>
  filetransfer cancel <gid>
  filetransfer daemon start|stop|status

The Engine (aria2c --enable-rpc) starts lazily on first use and stays resident
until 'daemon stop' or reboot. Closing the progress window never stops a download.
Big downloads (>50MB or unknown size) auto-open the window; small ones stay quiet.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "download", "dl", "get":
		err = cmdDownload(os.Args[2:])
	case "hf":
		err = cmdHF(os.Args[2:])
	case "verify":
		err = cmdVerify(os.Args[2:])
	case "list", "ls":
		err = cmdList(os.Args[2:])
	case "status", "st":
		err = cmdStatus(os.Args[2:])
	case "window", "ui":
		err = cmdWindow(os.Args[2:])
	case "pause":
		err = cmdControl("pause", os.Args[2:])
	case "resume":
		err = cmdControl("resume", os.Args[2:])
	case "cancel", "rm":
		err = cmdControl("cancel", os.Args[2:])
	case "daemon":
		err = cmdDaemon(os.Args[2:])
	case "__manager":
		err = runManager()
	case "-h", "--help", "help":
		fmt.Print(usage)
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
