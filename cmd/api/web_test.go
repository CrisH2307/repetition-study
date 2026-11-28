package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CrisH2307/repetition-study/internal/app"
)

func TestWithWeb(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("INDEX"), 0o644)
	os.MkdirAll(filepath.Join(dir, "assets"), 0o755)
	os.WriteFile(filepath.Join(dir, "assets", "a.js"), []byte("JS"), 0o644)
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("API")) })
	h := withWeb(api, dir)
	for path, want := range map[string]string{"/": "INDEX", "/teach/3": "INDEX", "/assets/a.js": "JS", "/healthz": "API", "/v1/courses": "API", "/assets": "INDEX"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if got := strings.TrimSpace(w.Body.String()); got != want {
			t.Errorf("%s: got %q want %q", path, got, want)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/anything", nil))
	if w.Body.String() != "API" {
		t.Error("non-GET must go to the API")
	}
}

// The server wraps the web files inside app.Harden (SEC-4): pages get the web
// policy and the other security headers, API replies keep the strict policy.
func TestWebFilesGetSecurityHeaders(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("INDEX"), 0o644); err != nil {
		t.Fatal(err)
	}
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("API")) })
	h := app.Harden(withWeb(api, dir), true)
	get := func(path string) http.Header {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w.Header()
	}
	page := get("/")
	if page.Get("Content-Security-Policy") != webCSP || page.Get("Cache-Control") != "" {
		t.Errorf("page: CSP %q, Cache-Control %q", page.Get("Content-Security-Policy"), page.Get("Cache-Control"))
	}
	for _, k := range []string{"X-Content-Type-Options", "Referrer-Policy", "Strict-Transport-Security"} {
		if page.Get(k) == "" {
			t.Errorf("page has no %s header", k)
		}
	}
	if got := get("/v1/me"); !strings.Contains(got.Get("Content-Security-Policy"), "default-src 'none'") || got.Get("Cache-Control") != "no-store" {
		t.Errorf("API reply lost its strict headers: %v", got)
	}
}

func TestWebCSPMatchesVercel(t *testing.T) {
	b, err := os.ReadFile("../../vercel.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Headers []struct {
			Headers []struct{ Key, Value string }
		}
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	for _, g := range v.Headers {
		for _, h := range g.Headers {
			if h.Key == "Content-Security-Policy" {
				if h.Value != webCSP {
					t.Errorf("vercel.json CSP differs from webCSP:\n%s\n%s", h.Value, webCSP)
				}
				return
			}
		}
	}
	t.Error("vercel.json has no Content-Security-Policy header")
}
