// Package webui serves the single-page application that is built into the
// binary.
package webui

import (
	"embed"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// In Git, dist holds only a placeholder page, so that plain Go tools work in a
// clean checkout. Bazel embeds the output of the frontend build in its place.
//
//go:embed dist
var embedded embed.FS

// Files returns the frontend that is built into this binary.
func Files() fs.FS {
	// Sub fails only for a path that is not valid.
	files, _ := fs.Sub(embedded, "dist")
	return files
}

// Handler serves files, which holds an index.html and an assets directory. A
// path that is not a file gets index.html, so that the browser can open a
// screen of the application directly.
func Handler(files fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Content-Security-Policy",
			"default-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; object-src 'none'")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "DENY")

		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		// A call that reaches this handler has no service. A Connect client
		// reads 404 as "unimplemented", so this comes before the method check.
		if strings.HasPrefix(name, "rexxar.") {
			http.NotFound(w, r)
			return
		}

		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			header.Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		file, info := open(files, name)
		if file == nil {
			if !isScreen(name) {
				http.NotFound(w, r)
				return
			}
			name = "index.html"
			if file, info = open(files, name); file == nil {
				http.NotFound(w, r)
				return
			}
		}
		defer func() { _ = file.Close() }()

		// Vite puts a hash of the content in the name of each file in assets, so
		// such a file never changes. All other files can change with a release.
		cache := "no-cache"
		if strings.HasPrefix(name, "assets/") {
			cache = "public, max-age=31536000, immutable"
		}
		header.Set("Cache-Control", cache)
		// The files of embed.FS can seek.
		http.ServeContent(w, r, name, info.ModTime(), file.(io.ReadSeeker))
	})
}

// open returns the file at name, or nil if there is no file. A directory is not
// a file, so its contents are never listed.
func open(files fs.FS, name string) (fs.File, fs.FileInfo) {
	file, err := files.Open(name)
	if err != nil {
		return nil, nil
	}
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		_ = file.Close()
		return nil, nil
	}
	return file, info
}

// isScreen reports whether name can be a route of the application. It cannot if
// it belongs to the assets, or if it looks like a file.
func isScreen(name string) bool {
	return name != "assets" && !strings.HasPrefix(name, "assets/") &&
		path.Ext(name) == ""
}
