package checker

import (
	"strings"
	"unicode"

	"github.com/CrisH2307/repetition-study/internal/cite"
	"github.com/CrisH2307/repetition-study/internal/domain"
)

// hintRun is the longest run of consecutive words a probe_hint may share with a
// source. A hint with a run of this length or more is rejected.
// Unverified choice, the prompt says only "a long run of words".
const hintRun = 5

// minStudentWords is the fewest words a student_text needs to count.
const minStudentWords = 3

// Drop records one thing code removed from the model output.
type Drop struct {
	ClaimID string // empty when the result had no claim id
	Reason  string
}

// Outcome is Check plus the numbers cmd/evalcheck reports.
type Outcome struct {
	Results []domain.ClaimResult
	Drops   []Drop
	// Proposed counts contradicted or partial results where the model offered a
	// correction or citation. Valid counts those whose citation passed.
	Proposed, Valid int
}

// verifyCitation reports whether c quotes an approved source. internal/cite
// does the actual check.
func verifyCitation(c *domain.Citation, sources map[string]string) bool {
	if c == nil {
		return false
	}
	text, ok := sources[c.SourceID]
	return ok && cite.Verify(text, c.Quote)
}

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// hintLeaks reports whether hint shares hintRun or more consecutive words with
// any source text.
func hintLeaks(hint string, sources map[string]string) bool {
	hw := words(hint)
	if len(hw) < hintRun {
		return false
	}
	grams := map[string]bool{}
	for i := 0; i+hintRun <= len(hw); i++ {
		grams[strings.Join(hw[i:i+hintRun], " ")] = true
	}
	for _, t := range sources {
		sw := words(t)
		for i := 0; i+hintRun <= len(sw); i++ {
			if grams[strings.Join(sw[i:i+hintRun], " ")] {
				return true
			}
		}
	}
	return false
}

// approvedSources keeps course sources only. The outside allowlist is dropped.
func approvedSources(in []domain.Source) map[string]string {
	m := map[string]string{}
	for _, s := range in {
		if s.Kind == domain.SourceCourse {
			m[s.ID] = s.Text
		}
	}
	return m
}

func validLabel(l domain.ClaimLabel) bool {
	switch l {
	case domain.LabelSupported, domain.LabelPartial, domain.LabelContradicted, domain.LabelAbsent:
		return true
	}
	return false
}

// enforce applies every code rule to the model output. It never adds a
// correction, it only removes what cannot be proven. said is the student's own
// words after cite.Normalize.
func enforce(concept domain.Concept, sources map[string]string, said string, raw []domain.ClaimResult, allowAbsent bool) Outcome {
	var out Outcome
	known := map[string]bool{}
	for _, c := range concept.Claims {
		known[c.ID] = true
	}
	drop := func(r domain.ClaimResult, why string) {
		id := ""
		if r.ClaimID != nil {
			id = *r.ClaimID
		}
		out.Drops = append(out.Drops, Drop{ClaimID: id, Reason: why})
	}
	seen := map[string]bool{}
	for _, r := range raw {
		if !validLabel(r.Label) {
			drop(r, "invalid label "+string(r.Label))
			continue
		}
		if r.Label == domain.LabelAbsent && !allowAbsent {
			drop(r, "absent is not allowed during a session")
			continue
		}
		// The model may only credit or fault a sentence the student wrote. An
		// invented or reworded student_text removes the whole result, so the
		// idea falls back to absent at Finish.
		// A text under minStudentWords proves nothing ("is" is in every
		// explanation), the same spirit as cite rejecting one-word quotes.
		// ponytail: plain substring plus a word floor, so a bare one-token
		// formula ("E=mc^2") earns no result, and a sentence holding a
		// neutralised fence tag ("&lt;transcript") fails. Upgrade to
		// whole-sentence matching if the gate shows either one hurting.
		st := cite.Normalize(r.StudentText)
		if len(strings.Fields(st)) < minStudentWords || !strings.Contains(said, st) {
			drop(r, "student_text is too short or not in the student's own words, result removed")
			continue
		}
		if r.ClaimID != nil && !known[*r.ClaimID] {
			drop(r, "unknown claim id, treated as an unmatched statement")
			r.ClaimID = nil
		}
		if r.ClaimID != nil {
			seen[*r.ClaimID] = true
		}

		proposed := (r.Label == domain.LabelContradicted || r.Label == domain.LabelPartial) &&
			(r.Correction != nil || r.Citation != nil)
		if proposed {
			out.Proposed++
		}
		switch {
		case r.Label == domain.LabelSupported || r.Label == domain.LabelAbsent:
			// Nothing to correct.
			r.Correction, r.Citation = nil, nil
		case verifyCitation(r.Citation, sources) && r.Correction != nil && strings.TrimSpace(*r.Correction) != "":
			if proposed {
				out.Valid++
			}
		default:
			if r.Correction != nil || r.Citation != nil {
				drop(r, "citation failed verification, correction removed")
			}
			r.Correction, r.Citation = nil, nil
			if r.Label == domain.LabelContradicted {
				r.Label = domain.LabelPartial
			}
		}
		if r.ProbeHint != nil && hintLeaks(*r.ProbeHint, sources) {
			drop(r, "probe_hint shares a long run of words with a source, removed")
			r.ProbeHint = nil
		}
		out.Results = append(out.Results, r)
	}
	if allowAbsent {
		for _, c := range concept.Claims {
			if c.Required && !seen[c.ID] {
				id := c.ID
				out.Results = append(out.Results, domain.ClaimResult{ClaimID: &id, StudentText: "", Label: domain.LabelAbsent})
			}
		}
	}
	return out
}
