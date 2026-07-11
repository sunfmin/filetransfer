package ui

import "testing"

func TestURL(t *testing.T) {
	tests := []struct {
		name   string
		path   string
		secret string
		want   string
	}{
		{
			name:   "secret is base64url-encoded",
			path:   "/home/u/.filetransfer/ariang.html",
			secret: "abc",
			want:   "file:///home/u/.filetransfer/ariang.html#!/settings/rpc/set?protocol=ws&host=127.0.0.1&port=6800&interface=jsonrpc&secret=YWJj",
		},
		{
			name:   "empty secret",
			path:   "/x/ariang.html",
			secret: "",
			want:   "file:///x/ariang.html#!/settings/rpc/set?protocol=ws&host=127.0.0.1&port=6800&interface=jsonrpc&secret=",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := URL(tt.path, tt.secret); got != tt.want {
				t.Errorf("URL(%q, %q)\n got: %s\nwant: %s", tt.path, tt.secret, got, tt.want)
			}
		})
	}
}
