package server

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// dist is the built web app (web/ builds into it with `npm run build`).
//
//go:embed all:dist
var dist embed.FS

// app serves the web app; unknown paths get index.html so the app can route them.
func app() http.Handler {
	root, _ := fs.Sub(dist, "dist")
	files := http.FileServer(http.FS(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		if _, err := fs.Stat(root, name); err != nil {
			r.URL.Path = "/"
		}
		if strings.HasPrefix(name, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})
}
