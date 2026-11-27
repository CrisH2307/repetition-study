package llm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CrisH2307/repetition-study/internal/domain"
)

const orModel = "openrouter/google/gemini-3.8-flash"

var orReq = domain.LLMRequest{System: "s", Messages: []domain.Message{{Role: "user", Content: "hello there"}}}

func orServer(t *testing.T, got *string, reply func(w http.ResponseWriter)) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" || r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("bad request %s auth=%q", r.URL.Path, r.Header.Get("Authorization"))
		}
		b, _ := io.ReadAll(r.Body)
		*got = string(b)
		reply(w)
	}))
}

func TestOpenRouterStreamAndUsage(t *testing.T) {
	var body string
	srv := orServer(t, &body, func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, ": OPENROUTER PROCESSING\n\n")
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"Why does"}}]}`+"\n\n")
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":" that happen?"}}]}`+"\n\n")
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":""},"finish_reason":"stop"}],"usage":{"prompt_tokens":11,"completion_tokens":5}}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	})
	defer srv.Close()
	o := NewOpenRouter("k", orModel, srv.URL)
	o.Meter = &Meter{}
	ch, err := o.Stream(context.Background(), orReq)
	if err != nil {
		t.Fatal(err)
	}
	if got := collect(t, ch); got != "Why does that happen?" {
		t.Fatalf("got %q", got)
	}
	if !strings.Contains(body, `"model":"google/gemini-3.8-flash"`) || !strings.Contains(body, `"stream":true`) {
		t.Errorf("prefix not stripped or stream missing: %s", body)
	}
	c := o.Meter.Calls()
	if len(c) != 1 || c[0].Model != orModel || c[0].In != 11 || c[0].Out != 5 || c[0].CutShort || c[0].Cost == 0 {
		t.Errorf("meter %+v", c)
	}
}

func TestOpenRouterJSON(t *testing.T) {
	var body string
	srv := orServer(t, &body, func(w http.ResponseWriter) {
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"ok\": true}"}}],"usage":{"prompt_tokens":4,"completion_tokens":2}}`)
	})
	defer srv.Close()
	o := NewOpenRouter("k", "openrouter/anthropic/claude-sonnet-5.5", srv.URL)
	o.Meter = &Meter{}
	var out struct {
		OK bool `json:"ok"`
	}
	if err := o.JSON(context.Background(), orReq, &out); err != nil || !out.OK {
		t.Fatalf("err=%v out=%+v", err, out)
	}
	if !strings.Contains(body, `"json_schema"`) || !strings.Contains(body, `"model":"anthropic/claude-sonnet-5.5"`) {
		t.Errorf("request %s", body)
	}
	if c := o.Meter.Calls(); len(c) != 1 || c[0].In != 4 || c[0].Out != 2 {
		t.Errorf("meter %+v", c)
	}
}

func TestOpenRouterCanceledStreamIsMetered(t *testing.T) {
	srv := openStream(`data: {"choices":[{"delta":{"content":"Why does that. Happen. Again"}}]}` + "\n\n")
	defer srv.Close()
	o := NewOpenRouter("k", orModel, srv.URL)
	o.Meter = &Meter{}
	cutStream(t, o)
	c := o.Meter.Calls()
	// No usage arrived: input falls back to request bytes ("s" + "hello there"), output to the cap.
	if len(c) != 1 || !c[0].CutShort || c[0].In != 12 || c[0].Out != 200 {
		t.Fatalf("meter %+v", c)
	}
}

func TestOpenRouterSpendCapRefuses(t *testing.T) {
	var body string
	srv := orServer(t, &body, func(w http.ResponseWriter) { t.Error("request sent past the cap") })
	defer srv.Close()
	o := NewOpenRouter("k", orModel, srv.URL)
	o.Meter = &Meter{Cap: 1}
	o.Meter.Record(Call{Model: orModel, In: 1_000_000, Out: 1_000_000})
	var out struct{}
	if err := o.JSON(context.Background(), orReq, &out); !errors.Is(err, ErrBudget) {
		t.Fatalf("JSON err %v", err)
	}
	if _, err := o.Stream(context.Background(), orReq); !errors.Is(err, ErrBudget) {
		t.Fatalf("Stream err %v", err)
	}
}

func TestOpenRouterErrorStatusIsRetried(t *testing.T) {
	n := 0
	var body string
	srv := orServer(t, &body, func(w http.ResponseWriter) {
		if n++; n == 1 {
			http.Error(w, `{"error":{"code":503,"message":"down"}}`, 503)
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{}"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
	})
	defer srv.Close()
	o := NewOpenRouter("k", orModel, srv.URL)
	o.Retry = fast
	var out struct{}
	if err := o.JSON(context.Background(), orReq, &out); err != nil || n != 2 {
		t.Fatalf("err=%v hits=%d", err, n)
	}
}

func TestNewRoutesOpenRouter(t *testing.T) {
	ctx := context.Background()
	t.Setenv("OPENROUTER_API_KEY", "")
	if _, err := New(ctx, orModel, nil); err == nil || !strings.Contains(err.Error(), "OPENROUTER_API_KEY") {
		t.Fatalf("missing key err %v", err)
	}
	t.Setenv("OPENROUTER_API_KEY", "k")
	l, err := New(ctx, orModel, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := l.(*OpenRouter); !ok {
		t.Fatalf("got %T", l)
	}
	m := DefaultModels()
	for id, want := range map[string]string{
		"claude-sonnet-5-5":                      "anthropic",
		"gemini-3-flash":                         "gemini",
		"openrouter/anthropic/claude-sonnet-5.5": "openrouter",
		orModel:                                  "openrouter",
	} {
		if v, err := m.Vendor(id); err != nil || v != want {
			t.Errorf("%s routed to %q (%v), want %q", id, v, err, want)
		}
	}
	for _, id := range []string{"openrouter/anthropic/claude-sonnet-5.5", orModel} {
		if !m.Priced(id) {
			t.Errorf("%s has no price", id)
		}
	}
}

// GPT 6 Luna fills both roles: reasoning is requested minimal on Stream and
// JSON, and reasoning tokens inside completion_tokens are metered and priced.
func TestOpenRouterLunaBothRoles(t *testing.T) {
	const luna = "openrouter/openai/gpt-6-luna"
	var body string
	srv := orServer(t, &body, func(w http.ResponseWriter) {
		if strings.Contains(body, `"stream":true`) {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"Why?"}}],"usage":{"prompt_tokens":10,"completion_tokens":90,"completion_tokens_details":{"reasoning_tokens":80}}}`+"\n\ndata: [DONE]\n\n")
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{}"}}],"usage":{"prompt_tokens":10,"completion_tokens":90}}`)
	})
	defer srv.Close()
	o := NewOpenRouter("k", luna, srv.URL)
	o.Meter = &Meter{}
	var out struct{}
	if err := o.JSON(context.Background(), orReq, &out); err != nil || !strings.Contains(body, `"reasoning":{"effort":"minimal"}`) || !strings.Contains(body, `"model":"openai/gpt-6-luna"`) {
		t.Fatalf("JSON err=%v body=%s", err, body)
	}
	ch, err := o.Stream(context.Background(), orReq)
	if err != nil {
		t.Fatal(err)
	}
	collect(t, ch)
	if !strings.Contains(body, `"reasoning":{"effort":"minimal"}`) {
		t.Errorf("stream body %s", body)
	}
	c := o.Meter.Calls()
	if len(c) != 2 || c[1].Out != 90 || c[1].Cost != 0.0000010+0.000045 {
		t.Errorf("meter %+v", c)
	}
}

// The checker's JSON calls ask for repeatable output; student streams do not.
func TestOpenRouterRepeatableSettings(t *testing.T) {
	var body string
	srv := orServer(t, &body, func(w http.ResponseWriter) {
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{}"}}]}`)
	})
	defer srv.Close()
	o := NewOpenRouter("k", orModel, srv.URL)
	var out struct{}
	if err := o.JSON(context.Background(), orReq, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, `"temperature":0`) || !strings.Contains(body, `"seed":7`) {
		t.Errorf("json request lacks temperature 0 and seed: %s", body)
	}

	srv2 := orServer(t, &body, func(w http.ResponseWriter) { fmt.Fprint(w, "data: [DONE]\n\n") })
	defer srv2.Close()
	o = NewOpenRouter("k", orModel, srv2.URL)
	ch, err := o.Stream(context.Background(), orReq)
	if err != nil {
		t.Fatal(err)
	}
	collect(t, ch)
	if strings.Contains(body, `"temperature"`) || strings.Contains(body, `"seed"`) {
		t.Errorf("stream request must keep model defaults: %s", body)
	}
}

func TestOpenRouterJSONRetriesTruncatedReply(t *testing.T) {
	n := 0
	srv := orServer(t, new(string), func(w http.ResponseWriter) {
		n++
		if n == 1 {
			fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"ok\": tr"},"finish_reason":"length"}],"usage":{"prompt_tokens":4,"completion_tokens":2}}`)
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"ok\": true}"},"finish_reason":"stop"}],"usage":{"prompt_tokens":4,"completion_tokens":2}}`)
	})
	defer srv.Close()
	o := NewOpenRouter("k", orModel, srv.URL)
	o.Meter = &Meter{}
	o.Retry = Retry{Backoff: time.Millisecond}
	var out struct {
		OK bool `json:"ok"`
	}
	if err := o.JSON(context.Background(), orReq, &out); err != nil || !out.OK {
		t.Fatalf("err=%v out=%+v", err, out)
	}
	if n != 2 || len(o.Meter.Calls()) != 2 {
		t.Errorf("attempts=%d metered=%d, want 2 and 2", n, len(o.Meter.Calls()))
	}
}

func TestOpenRouterJSONGivesUpOnTruncatedReplies(t *testing.T) {
	n := 0
	srv := orServer(t, new(string), func(w http.ResponseWriter) {
		n++
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"ok\": tr"},"finish_reason":"length"}],"usage":{"prompt_tokens":4,"completion_tokens":2}}`)
	})
	defer srv.Close()
	o := NewOpenRouter("k", orModel, srv.URL)
	o.Meter = &Meter{}
	o.Retry = Retry{Backoff: time.Millisecond}
	var out struct{ OK bool }
	err := o.JSON(context.Background(), orReq, &out)
	if err == nil || !strings.Contains(err.Error(), "finish_reason=length") || !strings.Contains(err.Error(), "not the expected JSON") {
		t.Fatalf("err=%v", err)
	}
	if n != 3 || len(o.Meter.Calls()) != 3 {
		t.Errorf("attempts=%d metered=%d, want 3 and 3", n, len(o.Meter.Calls()))
	}
}

// A vendor "openai" model (Groq) goes to its own base URL with its own key,
// sends wire_id, and leaves out the OpenRouter-only reasoning field.
func TestOpenAIVendorPlainChat(t *testing.T) {
	var body string
	srv := orServer(t, &body, func(w http.ResponseWriter) {
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"{}"}}],"usage":{"prompt_tokens":3,"completion_tokens":2}}`)
	})
	defer srv.Close()
	const id = "groq/openai/gpt-oss-120b"
	ms := Models{Models: map[string]ModelInfo{id: {Vendor: "openai", BaseURL: srv.URL, KeyEnv: "TEST_FREE_KEY", WireID: "openai/gpt-oss-120b"}}}
	meter := &Meter{Models: ms}
	t.Setenv("TEST_FREE_KEY", "")
	if _, err := New(context.Background(), id, meter); err == nil || !strings.Contains(err.Error(), "TEST_FREE_KEY") {
		t.Fatalf("missing key err %v", err)
	}
	t.Setenv("TEST_FREE_KEY", "k")
	l, err := New(context.Background(), id, meter)
	if err != nil {
		t.Fatal(err)
	}
	var out struct{}
	// The checker sets req.Model to the client's own id; wire_id must still win.
	req := orReq
	req.Model = id
	if err := l.JSON(context.Background(), req, &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body, "reasoning") || !strings.Contains(body, `"model":"openai/gpt-oss-120b"`) ||
		!strings.Contains(body, `"temperature":0`) || !strings.Contains(body, `"seed":7`) || !strings.Contains(body, "json_schema") {
		t.Fatalf("body %s", body)
	}
	if c := meter.Calls(); len(c) != 1 || c[0].Model != id || c[0].In != 3 {
		t.Fatalf("calls %+v", c)
	}
}

func TestDefaultModelsGroqEntries(t *testing.T) {
	m := DefaultModels()
	for _, id := range []string{"groq/openai/gpt-oss-120b", "groq/qwen/qwen3.8-27b"} {
		e := m.Models[id]
		if v, err := m.Vendor(id); err != nil || v != "openai" || e.BaseURL != "https://api.groq.com/openai/v1" || e.KeyEnv != "GROQ_API_KEY" || e.WireID != id[len("groq/"):] {
			t.Errorf("%s: %q %v %+v", id, v, err, e)
		}
	}
	if _, err := New(context.Background(), "fake", nil); err != nil {
		t.Fatal(err)
	}
}
