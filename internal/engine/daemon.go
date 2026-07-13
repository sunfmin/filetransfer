package engine

import (
	"fmt"
	"os"
	"os/exec"
	"time"
)

// EnsureRunning returns a client to the Engine, lazily starting the aria2
// daemon if it is not already reachable and waiting until it is ready.
func EnsureRunning() (*Client, error) {
	c, err := NewClient()
	if err != nil {
		return nil, err
	}
	if c.Ping() == nil {
		return c, nil
	}
	if err := startDaemon(c.secret); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(300 * time.Millisecond)
		if c.Ping() == nil {
			return c, nil
		}
	}
	return nil, fmt.Errorf("aria2 daemon did not become ready (see %s)", LogPath())
}

// startDaemon launches aria2c in RPC daemon mode. aria2's own --daemon=true
// detaches it, so it outlives this process. A prior session file is loaded to
// resume unfinished downloads across restarts.
func startDaemon(secret string) error {
	if err := ensureDir(); err != nil {
		return err
	}
	bin, err := exec.LookPath("aria2c")
	if err != nil {
		return fmt.Errorf("aria2c not found in PATH — install it with: brew install aria2")
	}
	args := []string{
		"--enable-rpc=true",
		"--rpc-listen-all=false",
		fmt.Sprintf("--rpc-listen-port=%d", RPCPort),
		"--rpc-secret=" + secret,
		"--rpc-allow-origin-all=true",
		"--continue=true",
		"--max-connection-per-server=16",
		"--split=16",
		"--min-split-size=1M",
		"--max-concurrent-downloads=5",
		// Fail a stalled/expired connection quickly and only retry the same URL a
		// few times; the manager's supervisor then re-adds the original URL to
		// obtain a fresh signed CDN URL. Clean-resume flags so re-adds continue
		// the partial instead of writing a renamed copy.
		"--timeout=30",
		"--max-tries=3",
		"--retry-wait=3",
		"--auto-file-renaming=false",
		"--allow-overwrite=false",
		"--save-session=" + SessionPath(),
		"--save-session-interval=30",
		"--auto-save-interval=20",
		"--log=" + LogPath(),
		"--log-level=notice",
		"--daemon=true",
	}
	if _, err := os.Stat(SessionPath()); err == nil {
		args = append(args, "--input-file="+SessionPath())
	}
	// aria2 --daemon=true forks and the foreground process exits promptly.
	cmd := exec.Command(bin, args...)
	// Pin the daemon's working directory to the state dir so a download that
	// somehow lacks an explicit dir never lands in the caller's directory.
	cmd.Dir = Dir()
	return cmd.Run()
}
