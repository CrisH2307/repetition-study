package app

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/CrisH2307/repetition-study/internal/checker"
	"github.com/CrisH2307/repetition-study/internal/domain"
)

// sizeLLM records the size of the user message the checker sends.
type sizeLLM struct{ sizes []int }

func (l *sizeLLM) Stream(context.Context, domain.LLMRequest) (<-chan domain.Delta, error) {
	return nil, fmt.Errorf("unused")
}

func (l *sizeLLM) JSON(_ context.Context, req domain.LLMRequest, _ any) error {
	l.sizes = append(l.sizes, len(req.System)+len(req.Messages[0].Content))
	return nil
}

func fakeCourse(n int) []domain.Source {
	var out []domain.Source
	for i := 0; i < n; i++ {
		out = append(out, domain.Source{ID: fmt.Sprintf("s%d", i), Kind: domain.SourceCourse, Title: "p",
			Text: strings.Repeat(fmt.Sprintf("Page %d explains a different idea at length. ", i), 60)})
	}
	return out
}

func TestScopeSourcesKeepsOnlyCited(t *testing.T) {
	srcs := fakeCourse(3)
	claims := []domain.Claim{{ID: "c1", SourceID: "s1", Required: true}, {ID: "c2", SourceID: "s1", Required: true}, {ID: "c3"}}
	got := scopeSources(claims, srcs)
	if len(got) != 1 || got[0].ID != "s1" {
		t.Fatalf("want only s1, got %+v", got)
	}
	if got := scopeSources(nil, srcs); len(got) != 0 {
		t.Fatalf("no key ideas should give no sources, got %d", len(got))
	}
}

// Prompt size for a 30 source course (one page per source), 3 votes.
func TestScopedPromptIsSmaller(t *testing.T) {
	srcs := fakeCourse(30)
	claims := []domain.Claim{{ID: "c1", Text: "idea", SourceID: "s4", Required: true}}
	size := func(list []domain.Source) int {
		l := &sizeLLM{}
		ck := &checker.Checker{LLM: l, Votes: 3}
		_, _ = ck.CheckDetailed(context.Background(), domain.CheckInput{
			Concept: domain.Concept{Name: "t", Claims: claims}, Sources: list, Transcript: "x"})
		if len(l.sizes) != 3 {
			t.Fatalf("want 3 calls, got %d", len(l.sizes))
		}
		return l.sizes[0]
	}
	before, after := size(srcs), size(scopeSources(claims, srcs))
	t.Logf("prompt chars per call: before %d, after %d (x3 votes: %d -> %d)", before, after, 3*before, 3*after)
	if after*10 > before {
		t.Fatalf("scoped prompt not much smaller: %d vs %d", after, before)
	}
}
