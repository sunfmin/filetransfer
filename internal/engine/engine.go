// Package engine manages the aria2 Engine: its on-disk paths, RPC secret, and
// daemon lifecycle, plus a small JSON-RPC client.
package engine

import (
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
)

// RPC endpoint of the Engine. The port is fixed; the Engine listens on
// loopback only.
const (
	RPCHost = "127.0.0.1"
	RPCPort = 6800
	RPCPath = "/jsonrpc"
)

// Dir is the per-user state directory (~/.filetransfer).
func Dir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".filetransfer")
}

// ModelsDir is the single machine-wide base directory for model downloads, so a
// given repo always resolves to the same absolute path regardless of the
// working directory (preventing scattered, duplicated copies). Override with
// the FT_MODELS_DIR env var.
func ModelsDir() string {
	if d := strings.TrimSpace(os.Getenv("FT_MODELS_DIR")); d != "" {
		return d
	}
	return filepath.Join(Dir(), "models")
}

func SecretPath() string  { return filepath.Join(Dir(), "secret") }
func SessionPath() string { return filepath.Join(Dir(), "aria2.session") }
func LogPath() string     { return filepath.Join(Dir(), "aria2.log") }
func AriaNgPath() string  { return filepath.Join(Dir(), "ariang.html") }

func ensureDir() error { return os.MkdirAll(Dir(), 0o755) }

// Secret returns the RPC secret, generating and persisting a random one the
// first time. Both the Wrapper and the browser UI authenticate with it.
func Secret() (string, error) {
	if b, err := os.ReadFile(SecretPath()); err == nil {
		if s := strings.TrimSpace(string(b)); s != "" {
			return s, nil
		}
	}
	if err := ensureDir(); err != nil {
		return "", err
	}
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	s := base64.RawURLEncoding.EncodeToString(raw)
	if err := os.WriteFile(SecretPath(), []byte(s+"\n"), 0o600); err != nil {
		return "", err
	}
	return s, nil
}
