// Package ui vendors the AriaNg web app and opens it in the browser, wired to
// the local Engine's RPC. AriaNg's AllInOne build is fully self-contained, so
// it is opened directly via a file:// URL — no static server is needed.
package ui

import (
	_ "embed"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
)

//go:embed ariang.html
var ariang []byte

// WriteFile materializes the vendored AriaNg app at dest, skipping the write if
// an identical copy is already there.
func WriteFile(dest string) error {
	if fi, err := os.Stat(dest); err == nil && fi.Size() == int64(len(ariang)) {
		return nil
	}
	return os.WriteFile(dest, ariang, 0o644)
}

// URL returns a file:// URL to the AriaNg app with the Engine's RPC connection
// (host, port, and secret) pre-filled via AriaNg's deep-link. The secret is
// base64url-encoded, as AriaNg expects.
//
// Deprecated: prefer HTTPURL served by the manager — a real http:// origin
// makes AriaNg's localStorage and WebSocket connection reliable, where file://
// (origin "null") surfaces intermittent "authentication failed" errors.
func URL(htmlPath, secret string) string {
	b64 := base64.RawURLEncoding.EncodeToString([]byte(secret))
	return fmt.Sprintf(
		"file://%s#!/settings/rpc/set?protocol=ws&host=127.0.0.1&port=6800&interface=jsonrpc&secret=%s",
		htmlPath, b64,
	)
}

// HTTPURL returns an http:// URL to the AriaNg app served by the manager, with
// the Engine's RPC connection pre-filled via AriaNg's deep-link. rpcPort is the
// aria2 RPC port the browser connects to over WebSocket.
func HTTPURL(host string, port, rpcPort int, secret string) string {
	b64 := base64.RawURLEncoding.EncodeToString([]byte(secret))
	return fmt.Sprintf(
		"http://%s:%d/#!/settings/rpc/set?protocol=ws&host=127.0.0.1&port=%d&interface=jsonrpc&secret=%s",
		host, port, rpcPort, b64,
	)
}

// Open launches url in the default browser. Set FT_NO_OPEN=1 to print the URL
// instead (used in tests and headless runs).
func Open(url string) error {
	if os.Getenv("FT_NO_OPEN") == "1" {
		fmt.Println("[FT_NO_OPEN] would open:", url)
		return nil
	}
	return exec.Command("open", url).Start()
}
