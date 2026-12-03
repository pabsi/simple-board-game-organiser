// Package web embeds the built frontend (web/ → internal/web/dist) and serves
// it as a single-page application.
//
// The dist directory is produced by `make web-build` (Vite). For Go-only work
// without Node, `make web-stub` creates a placeholder so the embed compiles.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var embedded embed.FS

// Dist returns the embedded frontend build rooted at its top directory.
func Dist() (fs.FS, error) {
	return fs.Sub(embedded, "dist")
}

// SPAHandler serves files from fsys. Requests for paths that do not exist and
// have no file extension get index.html, so client-side routes (e.g.
// /games/42) work on reload. Missing paths with an extension get 404.
func SPAHandler(fsys fs.FS) http.Handler {
	files := http.FileServerFS(fsys)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")

		if name != "" && name != "." {
			if info, err := fs.Stat(fsys, name); err == nil && !info.IsDir() {
				if strings.HasPrefix(name, "assets/") {
					// Vite emits content-hashed file names under assets/.
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
			if path.Ext(name) != "" {
				http.NotFound(w, r)
				return
			}
		}

		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, fsys, "index.html")
	})
}
