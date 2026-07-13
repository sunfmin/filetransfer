package ui

import (
	"net/http"
	"time"
)

// Serve runs a tiny HTTP server that serves the vendored AriaNg app on addr
// (loopback only). It blocks until the server stops.
//
// Serving AriaNg from a real http:// origin — rather than opening it as a
// file:// URL — gives it a stable browser origin. That matters because AriaNg
// persists its RPC connection settings in localStorage and opens a WebSocket to
// the aria2 RPC: under file:// the origin is "null", so localStorage is shared
// unpredictably across pages and the ws connection/deep-link handling is
// flaky, which surfaces to the user as "authentication failed". A fixed
// http://127.0.0.1 origin makes both reliable.
func Serve(addr string) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/", "/index.html", "/ariang.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(ariang)
		default:
			http.NotFound(w, r)
		}
	})
	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	return srv.ListenAndServe()
}
