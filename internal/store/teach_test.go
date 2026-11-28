package store_test

import (
	"context"
	"strings"
	"testing"

	"github.com/CrisH2307/repetition-study/internal/domain"
	"github.com/CrisH2307/repetition-study/internal/fakes"
	"github.com/CrisH2307/repetition-study/internal/store"
	"github.com/CrisH2307/repetition-study/internal/teach"
)

type noCheck struct{}

func (noCheck) Check(context.Context, domain.CheckInput) ([]domain.ClaimResult, error) {
	return nil, nil
}

// An API restart (deploy or sleep) must not lose an open teach session: a new
// engine on a new connection carries on from Postgres.
func TestEngineSessionSurvivesRestartOnPostgres(t *testing.T) {
	connect, s := loaded(t)
	ctx := context.Background()
	llm, sch := &fakes.LLM{}, &fakes.Scheduler{}
	e1 := teach.New(s, llm, noCheck{}, sch, teach.Options{})
	sess, err := e1.Start(ctx, conc1)
	if err != nil {
		t.Fatal(err)
	}
	ch, err := e1.Turn(ctx, sess.ID, "first idea", `x^2`)
	if err != nil {
		t.Fatal(err)
	}
	for range ch {
	}

	c2 := connect()
	e2 := teach.New(store.New(c2), llm, noCheck{}, sch, teach.Options{})
	ch, err = e2.Turn(ctx, sess.ID, "second idea", "")
	if err != nil {
		t.Fatalf("turn after restart: %v", err)
	}
	for range ch {
	}
	if last := llm.Requests[len(llm.Requests)-1].Messages[0].Content; !strings.Contains(last, "first idea") {
		t.Fatalf("student lost the first turn:\n%s", last)
	}
	r, err := e2.Finish(ctx, sess.ID)
	if err != nil || r.Status != domain.ReportChecked {
		t.Fatalf("finish after restart: %+v %v", r, err)
	}
	if n := count(t, c2, `SELECT count(*) FROM teach_turns WHERE session_id = $1`, sess.ID); n != 2 {
		t.Fatalf("turns = %d, want 2", n)
	}

	e3 := teach.New(store.New(connect()), llm, noCheck{}, sch, teach.Options{})
	if _, err := e3.Finish(ctx, sess.ID); err == nil || !strings.Contains(err.Error(), "already finished") {
		t.Fatalf("finish on a finished session after restart: %v", err)
	}
	if _, err := e3.Turn(ctx, "00000000-0000-0000-0000-000000000999", "x", ""); err == nil {
		t.Fatal("unknown session: want an error")
	}
}
