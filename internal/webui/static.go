package webui

import (
	"net/http"
	"path"
	"strings"
)

// Handler returns an http.Handler that serves the embedded admin dashboard
// with path-traversal protection.
func Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Sanitize path to prevent directory traversal.
		// path.Clean resolves .. components; after stripping the leading /,
		// any remaining .. prefix means an escape attempt.
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == ".." || strings.HasPrefix(name, "../") {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		// Serve index.html for any path under /admin/
		if name == "" || name == "admin" || name == "admin/" {
			name = "index.html"
		}
		data, err := FS.ReadFile(name)
		if err != nil {
			// Fallback to index.html for SPA routing
			data, err = FS.ReadFile("index.html")
			if err != nil {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
		}
		if strings.HasSuffix(name, ".html") {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		}
		w.Write(data)
	})
}
