package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/CrisH2307/repetition-study/internal/domain"
	"github.com/CrisH2307/repetition-study/internal/fakes"
	"github.com/CrisH2307/repetition-study/internal/store"
)

// secondCookie signs the same student in again and returns a handler that uses
// the new cookie on the same server.
func (s *student) secondCookie(token string) http.Handler {
	s.e.t.Helper()
	sum := sha256.Sum256([]byte(token))
	if err := store.New(s.e.pool).CreateSession(context.Background(), s.user.ID, sum[:], time.Now().AddDate(0, 0, 1)); err != nil {
		s.e.t.Fatal(err)
	}
	return signedIn{s.h.(signedIn).Handler, token}
}

// The turn and Finish limits follow the user, not the cookie: signing in again
// gives no fresh allowance (SEC-2), and another student is not slowed down.
func TestTurnAndFinishLimitsFollowTheUser(t *testing.T) {
	t.Setenv("RATE_TURNS_PER_MIN", "2")
	t.Setenv("RATE_FINISH_PER_MIN", "2")
	e := newEnv(t, &fakes.LLM{Reply: "Why?"}, &fakes.LLM{}, "")
	s := e.newStudent("Ana")
	c := s.makeCourse("Stats", "Anamarker")
	var ts domain.TeachSession
	s.call("POST", "/v1/teach/sessions", fmt.Sprintf(`{"concept_id":%q}`, c.ConceptID), 201, &ts)
	again := s.secondCookie("ana-second-sign-in")
	turns, finish := "/v1/teach/sessions/"+ts.ID+"/turns", "/v1/teach/sessions/"+ts.ID+"/finish"
	const body = `{"transcript":"The mean is the sum divided by the count."}`

	for i, h := range []http.Handler{s.h, again} {
		if rec := do(h, "POST", turns, body); rec.Code != 200 {
			t.Fatalf("turn %d: %d %s", i+1, rec.Code, rec.Body)
		}
	}
	if rec := do(again, "POST", turns, body); rec.Code != 429 {
		t.Errorf("3rd turn in a minute, on a new cookie: got %d, want 429", rec.Code)
	}
	for i, h := range []http.Handler{s.h, again} {
		if rec := do(h, "POST", finish, ""); rec.Code != 200 {
			t.Fatalf("finish %d: %d %s", i+1, rec.Code, rec.Body)
		}
	}
	if rec := do(again, "POST", finish, ""); rec.Code != 429 {
		t.Errorf("3rd Finish in a minute, on a new cookie: got %d, want 429", rec.Code)
	}

	// Another student on the same server still has their own allowance.
	bo := e.newStudent("Bo")
	bc := bo.makeCourse("Bo's course", "Bomarker")
	asBo := signedIn{s.h.(signedIn).Handler, bo.h.(signedIn).token}
	rec := do(asBo, "POST", "/v1/teach/sessions", fmt.Sprintf(`{"concept_id":%q}`, bc.ConceptID))
	var bs domain.TeachSession
	if err := json.Unmarshal(rec.Body.Bytes(), &bs); err != nil {
		t.Fatalf("start as another student: %d %s", rec.Code, rec.Body)
	}
	if rec := do(asBo, "POST", "/v1/teach/sessions/"+bs.ID+"/turns", body); rec.Code != 200 {
		t.Errorf("another student's turn: got %d, want 200", rec.Code)
	}
	if rec := do(asBo, "POST", "/v1/teach/sessions/"+bs.ID+"/finish", ""); rec.Code != 200 {
		t.Errorf("another student's Finish: got %d, want 200", rec.Code)
	}
}

// A topic with no key ideas cannot be started: there is nothing to check, and
// Finish used to fail with a 500 after the checker had already run (FUN-5).
func TestTopicWithoutKeyIdeasIsRefusedAtStart(t *testing.T) {
	student, checker := &fakes.LLM{Reply: "Why?"}, &fakes.LLM{}
	e := newEnv(t, student, checker, "")
	s := e.newStudent("Ana")
	c := s.makeCourse("Stats", "Anamarker")
	var empty domain.Concept
	s.call("POST", "/v1/courses/"+c.ID+"/concepts", `{"name":"Empty topic"}`, 201, &empty)
	rec := do(s.h, "POST", "/v1/teach/sessions", fmt.Sprintf(`{"concept_id":%q}`, empty.ID))
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "no key ideas yet") {
		t.Errorf("start on a topic with no key ideas: got %d %s, want 400 with plain words", rec.Code, rec.Body)
	}
	if n := e.count(`SELECT count(*) FROM teach_sessions WHERE concept_id = $1`, empty.ID); n != 0 {
		t.Errorf("%d sessions saved for the empty topic, want 0", n)
	}
	if len(student.Requests)+len(checker.Requests) != 0 {
		t.Errorf("a model was called for a topic with no key ideas")
	}
}
