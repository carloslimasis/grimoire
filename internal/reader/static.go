package reader

import (
	"io/fs"
	"net/http"

	"github.com/carloslimasis/grimoire/internal/reader/webdist"
)

// staticHandler serves the built frontend (see webdist.go) with SPA
// fallback: a request for a path that doesn't exist as a real file (e.g.
// "/read/epub/manning/Some_Book.epub", a client-side React Router route)
// serves index.html instead of 404ing, so the client-side router can take
// over. When the frontend wasn't embedded (default build, no "embedweb"
// tag — see webdist_stub.go), this serves a plain explanatory response
// instead of static files.
func staticHandler() http.Handler {
	if !webdist.Enabled {
		return http.HandlerFunc(handleNoUIEmbedded)
	}
	sub, err := fs.Sub(webdist.FS, "dist")
	if err != nil {
		// Shouldn't happen — "dist" is the fixed directory webdist.go embeds
		// — but fall back to the same explanatory response rather than a
		// panic or a bare 500 on every request if it somehow does.
		return http.HandlerFunc(handleNoUIEmbedded)
	}
	return newSPAHandler(sub)
}

func handleNoUIEmbedded(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	http.Error(w,
		"grimoire reader is running API-only (no UI embedded in this build).\n"+
			"Use the Docker image, or build natively with `make reader`, to get the web UI.",
		http.StatusNotImplemented)
}

func newSPAHandler(fsys fs.FS) http.Handler {
	fileServer := http.FileServerFS(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "" || path == "/" {
			fileServer.ServeHTTP(w, r)
			return
		}
		// fs.Stat wants a path with no leading slash.
		if _, err := fs.Stat(fsys, path[1:]); err != nil {
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/"
			fileServer.ServeHTTP(w, r2)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}
