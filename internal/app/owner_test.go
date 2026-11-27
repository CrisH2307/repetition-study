package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/CrisH2307/repetition-study/internal/checker"
	"github.com/CrisH2307/repetition-study/internal/domain"
)

// replyLLM records the size of each prompt and answers with a fixed reply.
type replyLLM struct {
	sizes []int
	reply string
}

func (l *replyLLM) Stream(context.Context, domain.LLMRequest) (<-chan domain.Delta, error) {
	return nil, fmt.Errorf("unused")
}

func (l *replyLLM) JSON(_ context.Context, req domain.LLMRequest, out any) error {
	l.sizes = append(l.sizes, len(req.System)+len(req.Messages[0].Content))
	if l.reply == "" {
		return nil
	}
	return json.Unmarshal([]byte(l.reply), out)
}

func pageText(p int) string {
	return strings.Repeat(fmt.Sprintf("Page %d explains a different idea at length. ", p), 60)
}

// upload builds one source of n pages (one block per page) like the store does.
func fakeUpload(id string, n int) (domain.Source, []domain.SourceBlock) {
	var texts []string
	var blocks []domain.SourceBlock
	for p := 1; p <= n; p++ {
		pg := p
		texts = append(texts, pageText(p))
		blocks = append(blocks, domain.SourceBlock{ID: fmt.Sprintf("%s-b%d", id, p), SourceID: id, Page: &pg, TextMD: pageText(p)})
	}
	return domain.Source{ID: id, Kind: domain.SourceCourse, Title: id, Text: strings.Join(texts, "\n\n")}, blocks
}

func anchored(id, source, block string) domain.Claim {
	return domain.Claim{ID: id, Text: "idea", SourceID: source, Required: true, Anchor: &domain.Anchor{BlockID: block}}
}

func TestScopeKeepsOnlyCitedSources(t *testing.T) {
	var srcs []domain.Source
	var blocks []domain.SourceBlock
	for _, id := range []string{"a", "b", "c"} {
		s, b := fakeUpload(id, 3)
		srcs, blocks = append(srcs, s), append(blocks, b...)
	}
	got := scopeSources([]domain.Claim{anchored("c1", "b", "b-b2")}, srcs, blocks)
	if len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("want only b, got %+v", got)
	}
}

func TestScopeKeepsAllWhenNothingCited(t *testing.T) {
	s, blocks := fakeUpload("u", 3)
	got := scopeSources([]domain.Claim{{ID: "c", Required: true}}, []domain.Source{s}, blocks)
	if len(got) != 1 || got[0].Text != s.Text {
		t.Fatalf("want all sources unchanged, got %+v", got)
	}
}

func TestScopeCutsToAnchorPageAndNeighbours(t *testing.T) {
	s, blocks := fakeUpload("u", 30)
	got := scopeSources([]domain.Claim{anchored("c1", "u", "u-b10")}, []domain.Source{s}, blocks)
	if len(got) != 1 || got[0].ID != "u" {
		t.Fatalf("source id must stay: %+v", got)
	}
	for _, p := range []int{9, 10, 11} {
		if !strings.Contains(got[0].Text, pageText(p)) {
			t.Fatalf("page %d should be kept", p)
		}
	}
	if strings.Contains(got[0].Text, "Page 12 ") || strings.Contains(got[0].Text, "Page 8 ") {
		t.Fatal("pages 8 and 12 should be dropped")
	}
	// Page 1 anchor: only pages 1 and 2 exist.
	got = scopeSources([]domain.Claim{anchored("c1", "u", "u-b1")}, []domain.Source{s}, blocks)
	if !strings.Contains(got[0].Text, "Page 2 ") || strings.Contains(got[0].Text, "Page 3 ") {
		t.Fatal("edge page should keep itself and page 2 only")
	}
}

func TestScopeFallsBackToWholeSource(t *testing.T) {
	s, blocks := fakeUpload("u", 5)
	for name, cl := range map[string]domain.Claim{
		"no anchor":      {ID: "c", SourceID: "u", Required: true},
		"unknown block":  anchored("c", "u", "nope"),
		"other source's": anchored("c", "u", "x-b1"),
	} {
		other := domain.SourceBlock{ID: "x-b1", SourceID: "x", Page: new(int), TextMD: "z"}
		got := scopeSources([]domain.Claim{cl}, []domain.Source{s}, append(blocks[:5:5], other))
		if len(got) != 1 || got[0].Text != s.Text {
			t.Fatalf("%s: want the whole source", name)
		}
	}
	// Block data missing entirely (store error): still the whole source.
	got := scopeSources([]domain.Claim{anchored("c", "u", "u-b3")}, []domain.Source{s}, nil)
	if len(got) != 1 || got[0].Text != s.Text {
		t.Fatal("no block data: want the whole source")
	}
}

// A quote from a kept page still earns a correction; a quote from a dropped
// page does not, because the checker is verified against the trimmed text.
func TestQuotesVerifyAgainstTrimmedText(t *testing.T) {
	s, blocks := fakeUpload("u", 30)
	claim := anchored("c1", "u", "u-b10")
	scoped := scopeSources([]domain.Claim{claim}, []domain.Source{s}, blocks)
	run := func(quote string) domain.ClaimResult {
		reply := fmt.Sprintf(`{"results":[{"claim_id":"c1","student_text":"that is wrong","label":"contradicted",
			"citation":{"source_id":"u","quote":%q,"locator":"p"},"correction":"Fix it."}]}`, quote)
		ck := &checker.Checker{LLM: &replyLLM{reply: reply}, Votes: 1}
		res, err := ck.Check(context.Background(), domain.CheckInput{
			Concept: domain.Concept{Name: "t", Claims: []domain.Claim{claim}}, Sources: scoped, Transcript: "that is wrong"})
		if err != nil || len(res) != 1 {
			t.Fatalf("check: %v %v", err, res)
		}
		return res[0]
	}
	if r := run("Page 11 explains a different idea at length."); r.Correction == nil {
		t.Fatal("quote from a kept page should keep its correction")
	}
	if r := run("Page 20 explains a different idea at length."); r.Correction != nil {
		t.Fatal("quote from a dropped page must give no correction")
	}
}

// Prompt size for a 30 page upload, 3 votes.
func TestScopedPromptIsSmaller(t *testing.T) {
	s, blocks := fakeUpload("u", 30)
	claim := anchored("c1", "u", "u-b10")
	size := func(list []domain.Source) int {
		l := &replyLLM{}
		ck := &checker.Checker{LLM: l, Votes: 3}
		_, _ = ck.CheckDetailed(context.Background(), domain.CheckInput{
			Concept: domain.Concept{Name: "t", Claims: []domain.Claim{claim}}, Sources: list, Transcript: "x"})
		if len(l.sizes) != 3 {
			t.Fatalf("want 3 calls, got %d", len(l.sizes))
		}
		return l.sizes[0]
	}
	before := size([]domain.Source{s})
	after := size(scopeSources([]domain.Claim{claim}, []domain.Source{s}, blocks))
	t.Logf("prompt chars per call: before %d, after %d (x3 votes: %d -> %d)", before, after, 3*before, 3*after)
	if after*5 > before {
		t.Fatalf("scoped prompt not much smaller: %d vs %d", after, before)
	}
}
