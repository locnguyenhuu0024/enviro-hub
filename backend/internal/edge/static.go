package edge

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// SafePath rejects traversal before ServeMux can redirect a cleaned path.
func SafePath(p string) bool {
	if strings.ContainsAny(p, "\\\x00") {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == ".." || part == "." {
			return false
		}
	}
	return true
}

// ServeWeb serves a regular file or the app shell. The build directory is
// operator-owned and mounted read-only in the deployment.
func ServeWeb(w http.ResponseWriter, r *http.Request, dir string) bool {
	if dir == "" || r.Method != http.MethodGet || !SafePath(r.URL.Path) {
		return false
	}
	p := r.URL.Path
	if p == "/api" || strings.HasPrefix(p, "/api/") || p == "/healthz" || p == "/readyz" {
		return false
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	name := strings.TrimPrefix(path.Clean(p), "/")
	for _, candidate := range []string{name, "index.html"} {
		if candidate == "" || !filepath.IsLocal(filepath.FromSlash(candidate)) {
			continue
		}
		resolved, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(candidate)))
		if err != nil {
			continue
		}
		relative, err := filepath.Rel(root, resolved)
		if err != nil || !filepath.IsLocal(relative) {
			return false
		}
		f, err := os.Open(resolved)
		if err != nil {
			continue
		}
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() {
			_ = f.Close()
			continue
		}
		if candidate == "index.html" || filepath.Base(resolved) == "index.html" {
			w.Header().Set("Cache-Control", "no-cache")
		}
		http.ServeContent(w, r, path.Base(candidate), info.ModTime(), f)
		_ = f.Close()
		return true
	}
	return false
}
