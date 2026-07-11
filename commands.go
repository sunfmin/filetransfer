package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"text/tabwriter"
	"time"

	"github.com/sunfmin/filetransfer/internal/engine"
	"github.com/sunfmin/filetransfer/internal/ui"
)

// popupThreshold is the size above which a download auto-opens the window.
const popupThreshold = 50 * 1024 * 1024 // 50 MiB

func cmdDownload(args []string) error {
	fs := flag.NewFlagSet("download", flag.ContinueOnError)
	dir := fs.String("dir", "", "destination directory (default: current directory)")
	out := fs.String("out", "", "output filename (single url only)")
	window := fs.Bool("window", false, "always open the progress window")
	noWindow := fs.Bool("no-window", false, "never open the progress window")

	// Go's flag package stops at the first positional, so parse flags and URLs
	// interspersed — Claude naturally writes `download <url> --dir X`.
	var urls []string
	rest := args
	for {
		if err := fs.Parse(rest); err != nil {
			return err
		}
		rest = fs.Args()
		if len(rest) == 0 {
			break
		}
		urls = append(urls, rest[0])
		rest = rest[1:]
	}
	if len(urls) == 0 {
		return fmt.Errorf("no URL given")
	}

	destDir := *dir
	if destDir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		destDir = wd
	}
	destDir, err := filepath.Abs(destDir)
	if err != nil {
		return err
	}

	c, err := engine.EnsureRunning()
	if err != nil {
		return err
	}

	popup := false
	for _, u := range urls {
		outName := ""
		if *out != "" && len(urls) == 1 {
			outName = *out
		}
		gid, err := c.AddUri(u, destDir, outName)
		if err != nil {
			return fmt.Errorf("add %s: %w", u, err)
		}
		fmt.Printf("queued  %s  gid=%s\n", shorten(u), gid)
		if !*noWindow && (*window || bigOrUnknown(c, gid)) {
			popup = true
		}
	}
	fmt.Printf("dir: %s\n", destDir)

	secret, _ := engine.Secret()
	uiURL := ui.URL(engine.AriaNgPath(), secret)
	if popup {
		if err := ui.WriteFile(engine.AriaNgPath()); err != nil {
			return err
		}
		if err := ui.Open(uiURL); err != nil {
			fmt.Fprintln(os.Stderr, "could not open window:", err)
			fmt.Println("progress:", uiURL)
		}
	} else {
		fmt.Println("progress:", uiURL)
	}
	return nil
}

// bigOrUnknown briefly polls a freshly-added download; it reports true when the
// total size is above the popup threshold or still unknown after a short wait.
func bigOrUnknown(c *engine.Client, gid string) bool {
	deadline := time.Now().Add(2500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if st, err := c.TellStatus(gid, "totalLength", "status"); err == nil {
			if tl := atoi(st.TotalLength); tl > 0 {
				return tl > popupThreshold
			}
			if st.Status == "error" || st.Status == "complete" {
				return false
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	return true // size still unknown — treat as big and show the window
}

func cmdList(args []string) error {
	c, err := engine.EnsureRunning()
	if err != nil {
		return err
	}
	active, _ := c.TellActive()
	waiting, _ := c.TellWaiting()
	stopped, _ := c.TellStopped()
	all := append(append(active, waiting...), stopped...)
	if len(all) == 0 {
		fmt.Println("no transfers")
		return nil
	}
	printStatuses(all)
	return nil
}

func cmdStatus(args []string) error {
	if len(args) == 0 {
		return cmdList(args)
	}
	c, err := engine.EnsureRunning()
	if err != nil {
		return err
	}
	st, err := c.TellStatus(args[0])
	if err != nil {
		return err
	}
	printStatuses([]engine.Status{*st})
	return nil
}

func printStatuses(list []engine.Status) {
	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "GID\tSTATUS\tPROGRESS\tSIZE\tSPEED\tETA\tNAME")
	for _, s := range list {
		total, done, speed := atoi(s.TotalLength), atoi(s.CompletedLength), atoi(s.DownloadSpeed)
		pct := "—"
		if total > 0 {
			pct = fmt.Sprintf("%.0f%%", float64(done)/float64(total)*100)
		}
		eta := "—"
		if speed > 0 && total > done {
			eta = humanETA((total - done) / speed)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			s.GID, s.Status, pct, humanBytes(total), humanSpeed(speed), eta, transferName(s))
	}
	w.Flush()
}

func transferName(s engine.Status) string {
	if len(s.Files) > 0 && s.Files[0].Path != "" {
		return filepath.Base(s.Files[0].Path)
	}
	if len(s.Files) > 0 && len(s.Files[0].Uris) > 0 {
		return shorten(s.Files[0].Uris[0].Uri)
	}
	return ""
}

func cmdWindow(args []string) error {
	if _, err := engine.EnsureRunning(); err != nil {
		return err
	}
	if err := ui.WriteFile(engine.AriaNgPath()); err != nil {
		return err
	}
	secret, _ := engine.Secret()
	return ui.Open(ui.URL(engine.AriaNgPath(), secret))
}

func cmdControl(action string, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("%s needs a gid", action)
	}
	c, err := engine.NewClient()
	if err != nil {
		return err
	}
	if err := c.Ping(); err != nil {
		return fmt.Errorf("engine not running")
	}
	gid := args[0]
	switch action {
	case "pause":
		_, err = c.Call("aria2.pause", gid)
	case "resume":
		_, err = c.Call("aria2.unpause", gid)
	case "cancel":
		_, err = c.Call("aria2.remove", gid)
	}
	if err != nil {
		return err
	}
	fmt.Printf("%s %s\n", action, gid)
	return nil
}

func cmdDaemon(args []string) error {
	sub := "status"
	if len(args) > 0 {
		sub = args[0]
	}
	switch sub {
	case "start":
		if _, err := engine.EnsureRunning(); err != nil {
			return err
		}
		fmt.Println("engine running")
	case "stop":
		c, err := engine.NewClient()
		if err != nil {
			return err
		}
		if err := c.Ping(); err != nil {
			fmt.Println("engine not running")
			return nil
		}
		if _, err := c.Call("aria2.shutdown"); err != nil {
			return err
		}
		fmt.Println("engine stopping")
	case "status":
		c, err := engine.NewClient()
		if err != nil {
			return err
		}
		if err := c.Ping(); err != nil {
			fmt.Println("engine: stopped")
			return nil
		}
		var v struct {
			Version string `json:"version"`
		}
		if raw, err := c.Call("aria2.getVersion"); err == nil {
			_ = json.Unmarshal(raw, &v)
		}
		gs, err := c.GlobalStat()
		if err != nil {
			return err
		}
		fmt.Printf("engine: running (aria2 %s)  active=%s waiting=%s stopped=%s  down=%s\n",
			v.Version, gs.NumActive, gs.NumWaiting, gs.NumStopped, humanSpeed(atoi(gs.DownloadSpeed)))
	default:
		return fmt.Errorf("unknown daemon subcommand %q (use start|stop|status)", sub)
	}
	return nil
}
