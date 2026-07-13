package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/sunfmin/filetransfer/internal/engine"
	"github.com/sunfmin/filetransfer/internal/ui"
)

// runManager is the resident background helper (started via `__manager`). It
// serves the AriaNg UI over HTTP and supervises downloads, retrying errored
// transfers. Retrying re-adds a transfer's ORIGINAL url rather than the
// redirected one, so HuggingFace/CDN downloads whose signed URLs have expired
// get a fresh signed URL on the next attempt.
func runManager() error {
	go func() {
		addr := fmt.Sprintf("%s:%d", engine.UIHost, engine.UIPort)
		if err := ui.Serve(addr); err != nil {
			fmt.Fprintln(os.Stderr, "ui server stopped:", err)
			os.Exit(1)
		}
	}()
	supervise()
	return nil
}

const (
	superviseInterval = 12 * time.Second
	maxRetriesPerFile = 40
)

// supervise runs two loops on each tick: it retries errored downloads with a
// fresh URL, and it auto-verifies repos whose downloads have finished.
func supervise() {
	c, err := engine.NewClient()
	if err != nil {
		fmt.Fprintln(os.Stderr, "supervisor:", err)
		select {} // keep the UI server alive even if the supervisor can't start
	}
	retries := map[string]int{} // output path -> attempts so far
	var mu sync.Mutex
	verifying := map[string]bool{}
	for {
		time.Sleep(superviseInterval)
		if c.Ping() != nil {
			continue // aria2 not reachable yet
		}
		retryErrored(c, retries)
		verifyManifests(c, &mu, verifying)
	}
}

// retryErrored re-adds each errored transfer's original URL (yielding a fresh
// signed CDN URL) and drops the errored record.
func retryErrored(c *engine.Client, retries map[string]int) {
	stopped, err := c.TellStopped()
	if err != nil {
		return
	}
	for _, s := range stopped {
		if s.Status != "error" || len(s.Files) == 0 {
			continue
		}
		f := s.Files[0]
		if len(f.Uris) == 0 || f.Path == "" {
			continue
		}
		key := f.Path
		if retries[key] >= maxRetriesPerFile {
			continue // give up after too many attempts (likely a hard 404)
		}
		uri := f.Uris[0].Uri // the original url we added, not the redirect target
		if _, err := c.AddUri(uri, filepath.Dir(f.Path), filepath.Base(f.Path)); err != nil {
			fmt.Fprintf(os.Stderr, "supervisor: re-add %s failed: %v\n", filepath.Base(f.Path), err)
			continue
		}
		retries[key]++
		_, _ = c.Call("aria2.removeDownloadResult", s.GID)
		fmt.Fprintf(os.Stderr, "supervisor: retry %s (attempt %d) with fresh URL\n", filepath.Base(f.Path), retries[key])
	}
}

// verifyManifests hashes each finished-but-unverified repo in the background;
// on success it marks the manifest verified, otherwise it re-downloads the bad
// files. Hashing runs in a goroutine so it never blocks the retry loop.
func verifyManifests(c *engine.Client, mu *sync.Mutex, verifying map[string]bool) {
	for _, md := range listManifests() {
		if md.m.Status == "verified" {
			continue
		}
		mu.Lock()
		busy := verifying[md.path]
		mu.Unlock()
		if busy || !filesReady(md.m.Base, md.m.Files) {
			continue
		}
		mu.Lock()
		verifying[md.path] = true
		mu.Unlock()
		go func(md manifestOnDisk) {
			defer func() {
				mu.Lock()
				verifying[md.path] = false
				mu.Unlock()
			}()
			broken := verifyFiles(md.m.Base, md.m.Files, nil)
			if len(broken) == 0 {
				md.m.Status = "verified"
				_ = writeManifest(&md.m)
				fmt.Fprintf(os.Stderr, "supervisor: verified %s — %d files OK\n", md.m.Repo, len(md.m.Files))
				return
			}
			fmt.Fprintf(os.Stderr, "supervisor: %s — %d file(s) failed verification, re-downloading\n", md.m.Repo, len(broken))
			_ = requeueBroken(c, md.m.RepoType, md.m.Repo, md.m.Revision, md.m.Base, broken)
		}(md)
	}
}
