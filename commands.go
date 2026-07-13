package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/sunfmin/filetransfer/internal/engine"
	"github.com/sunfmin/filetransfer/internal/hf"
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
	if err := engine.EnsureManagerRunning(); err != nil {
		fmt.Fprintln(os.Stderr, "could not start UI manager:", err)
	}
	uiURL := ui.HTTPURL(engine.UIHost, engine.UIPort, engine.RPCPort, secret)
	if popup {
		if err := ui.Open(uiURL); err != nil {
			fmt.Fprintln(os.Stderr, "could not open window:", err)
			fmt.Println("progress:", uiURL)
		}
	} else {
		fmt.Println("progress:", uiURL)
	}
	return nil
}

// repeatedFlag collects a flag that may be given more than once (--include a
// --include b).
type repeatedFlag []string

func (r *repeatedFlag) String() string { return strings.Join(*r, ",") }
func (r *repeatedFlag) Set(v string) error {
	*r = append(*r, v)
	return nil
}

// cmdHF downloads a Hugging Face repo's files through aria2, preserving the
// repo's directory layout. Xet-backed files come down over the HTTPS xet CDN
// bridge via their resolve URLs, so no xet-specific handling is needed; the
// manager's retry supervisor refreshes any expired signed URLs.
func cmdHF(args []string) error {
	fs := flag.NewFlagSet("hf", flag.ContinueOnError)
	var include, exclude repeatedFlag
	fs.Var(&include, "include", "glob of files to include (repeatable; default: all)")
	fs.Var(&exclude, "exclude", "glob of files to exclude (repeatable)")
	revision := fs.String("revision", "main", "git revision (branch, tag, or commit)")
	repoType := fs.String("repo-type", "model", "model | dataset | space")
	link := fs.String("link", "", "also symlink this path to the canonical store copy")
	noWindow := fs.Bool("no-window", false, "never open the progress window")
	window := fs.Bool("window", false, "always open the progress window")

	var repo string
	rest := args
	for {
		if err := fs.Parse(rest); err != nil {
			return err
		}
		rest = fs.Args()
		if len(rest) == 0 {
			break
		}
		if repo == "" {
			repo = rest[0]
		}
		rest = rest[1:]
	}
	if repo == "" {
		return fmt.Errorf("usage: filetransfer hf <repo> [--include GLOB]... [--exclude GLOB]... [--dir DIR]")
	}

	files, err := hf.ListTree(*repoType, repo, *revision)
	if err != nil {
		return err
	}
	files = hf.Filter(files, include, exclude)
	if len(files) == 0 {
		return fmt.Errorf("no files matched in %s (check --include/--exclude)", repo)
	}

	// The download always lands in the one canonical, cwd-independent location
	// for this repo, so the same repo can never be downloaded to two places.
	base := repoStorePath(*repoType, repo)

	c, err := engine.EnsureRunning()
	if err != nil {
		return err
	}

	// Index existing transfers by absolute target path so re-running is
	// idempotent: files already complete on disk are skipped, and anything
	// in-flight or partially downloaded is dropped and re-added with a fresh
	// resolve URL (→ fresh signed CDN URL) that resumes from the partial.
	byPath := map[string][]engine.Status{}
	if all, err := c.AllTransfers(); err == nil {
		for _, s := range all {
			if len(s.Files) > 0 && s.Files[0].Path != "" {
				p := filepath.Clean(s.Files[0].Path)
				byPath[p] = append(byPath[p], s)
			}
		}
	}

	var total int64
	var queued, resumed, skipped int
	for _, f := range files {
		destDir := filepath.Join(base, filepath.Dir(f.Path))
		out := filepath.Base(f.Path)
		localPath := filepath.Clean(filepath.Join(destDir, out))
		control := localPath + ".aria2"

		// Complete already? (right size on disk, no in-progress control file)
		if fi, serr := os.Stat(localPath); serr == nil && (f.Size == 0 || fi.Size() == f.Size) {
			if _, cerr := os.Stat(control); cerr != nil {
				skipped++
				continue
			}
		}

		// Drop any existing transfer(s) for this exact path so we don't
		// duplicate and so the stale signed URL is discarded.
		hadExisting := false
		for _, s := range byPath[localPath] {
			hadExisting = true
			switch s.Status {
			case "active", "waiting", "paused":
				_ = c.Remove(s.GID)
			default:
				_ = c.RemoveResult(s.GID)
			}
		}

		u := hf.ResolveURL(*repoType, repo, *revision, f.Path)
		if _, err := c.AddUri(u, destDir, out); err != nil {
			return fmt.Errorf("queue %s: %w", f.Path, err)
		}
		if hadExisting {
			resumed++
		} else {
			queued++
		}
		total += f.Size
	}
	fmt.Printf("%s -> %s\n  %d new, %d refreshed/resumed, %d already complete  (%s selected)\n",
		repo, base, queued, resumed, skipped, humanBytes(total))

	// Record a manifest so the manager auto-verifies (and repairs) this repo
	// once every file has finished downloading.
	if err := writeManifest(&manifest{
		RepoType: *repoType, Repo: repo, Revision: *revision, Base: base,
		Status: "downloading", Files: files,
	}); err != nil {
		fmt.Fprintln(os.Stderr, "warning: could not write manifest:", err)
	}

	if *link != "" {
		if err := ensureLink(*link, base); err != nil {
			fmt.Fprintln(os.Stderr, "warning:", err)
		} else {
			fmt.Printf("linked %s -> %s\n", *link, base)
		}
	}

	if *noWindow {
		secret, _ := engine.Secret()
		fmt.Println("progress:", ui.HTTPURL(engine.UIHost, engine.UIPort, engine.RPCPort, secret))
		return nil
	}
	_ = window // window is implied for hf pulls; flag kept for symmetry
	if err := engine.EnsureManagerRunning(); err != nil {
		fmt.Fprintln(os.Stderr, "could not start UI manager:", err)
	}
	secret, _ := engine.Secret()
	uiURL := ui.HTTPURL(engine.UIHost, engine.UIPort, engine.RPCPort, secret)
	if err := ui.Open(uiURL); err != nil {
		fmt.Println("progress:", uiURL)
	}
	return nil
}

// cmdVerify checks that the locally-downloaded files of a Hugging Face repo are
// complete and uncorrupted: every selected file must exist at the recorded
// size, and files with a recorded sha256 (LFS/xet-backed weights) must hash to
// it. With --fix, missing or corrupt files are removed and re-queued.
func cmdVerify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	var include, exclude repeatedFlag
	fs.Var(&include, "include", "glob of files to include (repeatable; default: all)")
	fs.Var(&exclude, "exclude", "glob of files to exclude (repeatable)")
	revision := fs.String("revision", "main", "git revision")
	repoType := fs.String("repo-type", "model", "model | dataset | space")
	fix := fs.Bool("fix", false, "re-download missing or corrupt files")

	var repo string
	rest := args
	for {
		if err := fs.Parse(rest); err != nil {
			return err
		}
		rest = fs.Args()
		if len(rest) == 0 {
			break
		}
		if repo == "" {
			repo = rest[0]
		}
		rest = rest[1:]
	}
	if repo == "" {
		return fmt.Errorf("usage: filetransfer verify <repo> [--include GLOB]... [--dir DIR] [--fix]")
	}

	files, err := hf.ListTree(*repoType, repo, *revision)
	if err != nil {
		return err
	}
	files = hf.Filter(files, include, exclude)
	if len(files) == 0 {
		return fmt.Errorf("no files matched in %s", repo)
	}

	base := repoStorePath(*repoType, repo)

	broken := verifyFiles(base, files, func(status, path string) {
		if status == "hashing" {
			fmt.Printf("hashing   %s ...\r", path)
			return
		}
		fmt.Printf("%-9s %s\n", status, path)
	})
	fmt.Printf("\n%s: %d ok, %d failed (of %d)\n", repo, len(files)-len(broken), len(broken), len(files))

	if len(broken) == 0 {
		return nil
	}
	if !*fix {
		return fmt.Errorf("%d file(s) failed verification (re-run with --fix to repair)", len(broken))
	}

	c, err := engine.EnsureRunning()
	if err != nil {
		return err
	}
	if err := requeueBroken(c, *repoType, repo, *revision, base, broken); err != nil {
		return err
	}
	if err := engine.EnsureManagerRunning(); err == nil {
		secret, _ := engine.Secret()
		_ = ui.Open(ui.HTTPURL(engine.UIHost, engine.UIPort, engine.RPCPort, secret))
	}
	fmt.Printf("re-queued %d file(s) for download\n", len(broken))
	return nil
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 4<<20) // 4 MiB
	if _, err := io.CopyBuffer(h, f, buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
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
	if err := engine.EnsureManagerRunning(); err != nil {
		return err
	}
	secret, _ := engine.Secret()
	return ui.Open(ui.HTTPURL(engine.UIHost, engine.UIPort, engine.RPCPort, secret))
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
