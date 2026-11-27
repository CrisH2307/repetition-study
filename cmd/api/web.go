package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// webCSP is the policy for the web app's own pages. It is the same string as
// in vercel.json (TestWebCSPMatchesVercel). The API's own replies keep the
// stricter policy that app.Harden sets.
const webCSP = "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"

// withWeb serves the built web app from dir. API routes keep priority; any other
// GET/HEAD that is not a real file falls back to index.html (SPA routing).
func withWeb(api http.Handler, dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == "/healthz" || strings.HasPrefix(p, "/v1/") || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			api.ServeHTTP(w, r)
			return
		}
		if st, err := os.Stat(filepath.Join(dir, filepath.Clean("/"+p))); err != nil || st.IsDir() && p != "/" {
			r.URL.Path = "/"
		}
		// The caller (app.Harden) set the API headers: "default-src 'none'" would
		// stop the page loading its own scripts, and "no-store" its assets.
		w.Header().Set("Content-Security-Policy", webCSP)
		w.Header().Del("Cache-Control")
		files.ServeHTTP(w, r)
	})
}
