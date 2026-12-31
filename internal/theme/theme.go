// Package theme shares a palette and preference control across the three UIs
// without extra requests, new proxy routes or inline scripts.
package theme

import (
	_ "embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed theme.js
var script []byte

//go:embed palette.css
var palette []byte

// Asset prepares an embedded stylesheet or script once at startup.
func Asset(files fs.FS, path string) http.HandlerFunc {
	body, err := fs.ReadFile(files, path)
	if err != nil {
		panic(err)
	}
	prefix, mime := script, "text/javascript; charset=utf-8"
	if strings.HasSuffix(path, ".css") {
		prefix, mime = palette, "text/css; charset=utf-8"
	}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", mime)
		w.Write(prefix)
		w.Write(body)
	}
}
