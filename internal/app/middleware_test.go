package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func ok(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }

func TestHardenHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	Harden(http.HandlerFunc(ok), true).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/me", nil))
	for k, v := range map[string]string{"X-Content-Type-Options": "nosniff", "Cache-Control": "no-store"} {
		if rec.Header().Get(k) != v {
			t.Errorf("%s = %q", k, rec.Header().Get(k))
		}
	}
	if rec.Header().Get("Strict-Transport-Security") == "" || rec.Header().Get("Content-Security-Policy") == "" {
		t.Error("missing HSTS or CSP")
	}
	rec = httptest.NewRecorder()
	Harden(http.HandlerFunc(ok), false).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/me", nil))
	if rec.Header().Get("Strict-Transport-Security") != "" {
		t.Error("HSTS must be off without Secure")
	}
}

func TestRateLimitSignInAndTurns(t *testing.T) {
	t.Setenv("RATE_SIGNIN_PER_MIN", "3")
	t.Setenv("RATE_TURNS_PER_MIN", "2")
	h := Harden(http.HandlerFunc(ok), true)
	code := func(path, ip string) int {
		r := httptest.NewRequest("POST", path, nil)
		r.RemoteAddr = ip + ":4000"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}
	for i := 0; i < 3; i++ {
		if c := code("/v1/auth/redeem", "1.1.1.1"); c != 200 {
			t.Fatalf("sign-in %d: %d", i, c)
		}
	}
	if c := code("/v1/auth/redeem", "1.1.1.1"); c != 429 {
		t.Errorf("4th sign-in = %d, want 429", c)
	}
	if c := code("/v1/auth/redeem", "2.2.2.2"); c != 200 {
		t.Errorf("other address = %d, want 200", c)
	}
	code("/v1/teach/sessions/x/turns", "3.3.3.3")
	code("/v1/teach/sessions/x/turns", "3.3.3.3")
	if c := code("/v1/teach/sessions/x/turns", "3.3.3.3"); c != 429 {
		t.Errorf("3rd turn = %d, want 429", c)
	}
}

func TestLimiterRefills(t *testing.T) {
	now := time.Now()
	l := newLimiter(1)
	l.now = func() time.Time { return now }
	if !l.allow("a") || l.allow("a") {
		t.Fatal("burst of 1 expected")
	}
	now = now.Add(time.Minute)
	if !l.allow("a") {
		t.Error("should refill after a minute")
	}
}

func TestUploadGuard(t *testing.T) {
	t.Setenv("UPLOADS_PER_DAY", "3")
	t.Setenv("UPLOADS_READING_AT_ONCE", "2")
	t.Setenv("UPLOADS_TOTAL_MB", "1")
	g := newUploadGuard()
	if g.reserve("u", 10) != "" || g.reserve("u", 10) != "" {
		t.Fatal("first two must pass")
	}
	if g.reserve("u", 10) == "" {
		t.Error("third at once must be refused")
	}
	g.release("u")
	if g.reserve("u", 2<<20) == "" {
		t.Error("over total size must be refused")
	}
	if g.reserve("u", 10) != "" {
		t.Error("third of the day must pass")
	}
	g.release("u")
	if g.reserve("u", 10) == "" {
		t.Error("fourth of the day must be refused")
	}
	if g.reserve("other", 10) != "" {
		t.Error("another user is not affected")
	}
}

func TestSignInKeyedPerStudentBehindEdge(t *testing.T) {
	t.Setenv("RATE_SIGNIN_PER_MIN", "10")
	t.Setenv("RATE_SIGNIN_EDGE_PER_MIN", "30")
	h := Harden(http.HandlerFunc(ok), true)
	code := func(edge, student string) int {
		r := httptest.NewRequest("POST", "/v1/auth/redeem", nil)
		r.RemoteAddr = edge + ":4000"
		r.Header.Set("X-Vercel-Forwarded-For", student)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}
	for i := 0; i < 20; i++ {
		if c := code("9.9.9.9", fmt.Sprintf("10.0.0.%d", i)); c != 200 {
			t.Fatalf("student %d: %d", i, c)
		}
	}
	for i := 0; i < 10; i++ {
		code("8.8.8.8", "10.1.1.1")
	}
	if c := code("8.8.8.8", "10.1.1.1"); c != 429 {
		t.Errorf("11th sign-in by one student = %d, want 429", c)
	}
	// A direct caller rotating the forwarded header is stopped by the edge cap.
	for i := 0; i < 30; i++ {
		code("7.7.7.7", fmt.Sprintf("10.2.0.%d", i))
	}
	if c := code("7.7.7.7", "10.2.9.9"); c != 429 {
		t.Errorf("rotating headers = %d, want 429", c)
	}
}

func TestForgedClientIPHeadersIgnored(t *testing.T) {
	t.Setenv("RATE_SIGNIN_EDGE_PER_MIN", "5")
	h := Harden(http.HandlerFunc(ok), true)
	n := 0
	for i := 0; i < 8; i++ {
		r := httptest.NewRequest("POST", "/v1/auth/redeem", nil)
		r.RemoteAddr = "6.6.6.6:4000"
		r.Header.Set("Fly-Client-IP", fmt.Sprintf("10.9.0.%d", i))
		r.Header.Set("X-Forwarded-For", fmt.Sprintf("10.8.0.%d", i))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code == 429 {
			n++
		}
	}
	if n != 3 {
		t.Errorf("429s = %d, want 3: rotating client headers must not dodge the edge cap", n)
	}
}

func TestRateLimitFinishPerSession(t *testing.T) {
	t.Setenv("RATE_FINISH_PER_MIN", "2")
	h := Harden(http.HandlerFunc(ok), true)
	code := func(cookie string) int {
		r := httptest.NewRequest("POST", "/v1/teach/sessions/x/finish", nil)
		r.RemoteAddr = "4.4.4.4:1"
		r.AddCookie(&http.Cookie{Name: "session", Value: cookie})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}
	code("a")
	code("a")
	if c := code("a"); c != 429 {
		t.Errorf("3rd finish = %d, want 429", c)
	}
	if c := code("b"); c != 200 {
		t.Errorf("other session = %d, want 200", c)
	}
}

// Reads and random cookies cannot dodge the per-peer cap; another peer is unaffected.
func TestRateLimitAllRequestsPerPeer(t *testing.T) {
	t.Setenv("RATE_ALL_PER_MIN", "3")
	h := Harden(http.HandlerFunc(ok), true)
	code := func(ip, cookie string) int {
		r := httptest.NewRequest("GET", "/v1/me", nil)
		r.RemoteAddr = ip + ":1"
		r.AddCookie(&http.Cookie{Name: "session", Value: cookie})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}
	for i := 0; i < 3; i++ {
		if c := code("5.5.5.5", fmt.Sprint("random", i)); c != 200 {
			t.Fatalf("request %d = %d", i, c)
		}
	}
	if c := code("5.5.5.5", "yet-another"); c != 429 {
		t.Errorf("4th request = %d, want 429", c)
	}
	if c := code("6.6.6.6", "x"); c != 200 {
		t.Errorf("other peer = %d, want 200", c)
	}
	r := httptest.NewRequest("GET", "/healthz", nil)
	r.RemoteAddr = "5.5.5.5:1"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != 200 {
		t.Errorf("/healthz = %d, want 200 (not under /v1/)", rec.Code)
	}
}

// With TRUSTED_PROXY_HOPS=1 the address our own proxy appended (the rightmost
// X-Forwarded-For entry) is the key. One caller's flood no longer locks out
// everyone behind the same proxy (SEC-1), and a made up leftmost entry is ignored.
func TestPeerCapBehindTrustedProxy(t *testing.T) {
	t.Setenv("RATE_ALL_PER_MIN", "3")
	t.Setenv("TRUSTED_PROXY_HOPS", "1")
	h := Harden(http.HandlerFunc(ok), true)
	code := func(xff ...string) int {
		r := httptest.NewRequest("GET", "/v1/me", nil)
		r.RemoteAddr = "10.0.0.1:4000" // the proxy: the same for every caller
		for _, v := range xff {
			r.Header.Add("X-Forwarded-For", v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}
	for i := 0; i < 3; i++ {
		// The attacker rotates the leftmost entry; the proxy still appends 6.6.6.6.
		if c := code(fmt.Sprintf("1.2.3.%d, 6.6.6.6", i)); c != 200 {
			t.Fatalf("request %d: %d", i, c)
		}
	}
	if c := code("9.9.9.9, 6.6.6.6"); c != 429 {
		t.Errorf("4th request from one address with a made up leftmost entry = %d, want 429", c)
	}
	if c := code("9.9.9.9", "6.6.6.6"); c != 429 {
		t.Errorf("the same address over two header lines = %d, want 429", c)
	}
	if c := code("7.7.7.7"); c != 200 {
		t.Errorf("another caller behind the same proxy = %d, want 200", c)
	}
}

func TestClientIP(t *testing.T) {
	req := func(xff string) *http.Request {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = "10.0.0.1:4000"
		if xff != "" {
			r.Header.Set("X-Forwarded-For", xff)
		}
		return r
	}
	for _, c := range []struct {
		xff  string
		hops int
		want string
	}{
		{"1.1.1.1, 2.2.2.2", 0, "10.0.0.1"}, // off by default: no header is read
		{"1.1.1.1, 2.2.2.2", 1, "2.2.2.2"},
		{"1.1.1.1, 2.2.2.2, 3.3.3.3", 2, "2.2.2.2"},
		{"2.2.2.2", 2, "10.0.0.1"},            // fewer entries than proxies: fall back
		{"", 1, "10.0.0.1"},                   // no header: fall back
		{"1.1.1.1, not-an-ip", 1, "10.0.0.1"}, // malformed: fall back
		{"1.1.1.1, 2001:db8::1", 1, "2001:db8::1"},
	} {
		if got := clientIP(req(c.xff), c.hops); got != c.want {
			t.Errorf("clientIP(%q, %d) = %q, want %q", c.xff, c.hops, got, c.want)
		}
	}
}
