package engine

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// The resident manager process serves the AriaNg UI over HTTP and runs the
// retry supervisor. It listens on this loopback port; its liveness is probed by
// a plain TCP dial.
const (
	UIHost = "127.0.0.1"
	UIPort = 6801
)

func ManagerLogPath() string { return filepath.Join(Dir(), "manager.log") }

// ManagerUp reports whether the manager's HTTP server is accepting connections.
func ManagerUp() bool {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", UIHost, UIPort), 300*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// EnsureManagerRunning starts the resident manager (a detached `filetransfer
// __manager` process) if it is not already listening, and waits until it is.
func EnsureManagerRunning() error {
	if ManagerUp() {
		return nil
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if err := ensureDir(); err != nil {
		return err
	}
	cmd := exec.Command(self, "__manager")
	cmd.Dir = Dir()
	// Setsid detaches the manager into its own session so it outlives this
	// short-lived CLI invocation (and the terminal).
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if logf, err := os.OpenFile(ManagerLogPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
		cmd.Stdout = logf
		cmd.Stderr = logf
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
		if ManagerUp() {
			return nil
		}
	}
	return fmt.Errorf("ui manager did not become ready (see %s)", ManagerLogPath())
}
