// Package archtest turns three hard design rules from CLAUDE.md into tests.
// It holds no production code. Each failure names the rule and where to go.
package archtest

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const mod = "github.com/CrisH2307/repetition-study/"

// root is the repo root: this file lives in internal/archtest.
func root(t *testing.T) string {
	t.Helper()
	r, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func goFiles(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	if err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") {
			out = append(out, p)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// Rule: "The AI student never receives source material." The student prompt
// package must not reach the course or store packages, and StudentContext, the
// only input to the student prompt, may hold plain strings only.
//
// Collision, reported not fixed: internal/teach also holds engine.go, which
// legitimately imports internal/domain (it defines Source). So domain cannot be
// forbidden here, and the check is on StudentContext's field types instead.
func TestStudentNeverReceivesSources(t *testing.T) {
	cmd := exec.Command("go", "list", "-deps", mod+"internal/teach")
	cmd.Dir = root(t)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v %s", err, stderr.String())
	}
	for _, dep := range strings.Fields(string(out)) {
		for _, bad := range []string{"internal/course", "internal/store"} {
			if strings.HasPrefix(dep, mod+bad) {
				t.Errorf("CLAUDE.md rule \"The AI student never receives source material\": internal/teach reaches %s. "+
					"Pass the student only a teach.StudentContext (the human's words plus one probe); keep source loading in the engine's caller, never in the teach package.", bad)
			}
		}
	}

	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filepath.Join(root(t), "internal/teach/student.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		ts, ok := n.(*ast.TypeSpec)
		if !ok || ts.Name.Name != "StudentContext" {
			return true
		}
		found = true
		for _, fld := range ts.Type.(*ast.StructType).Fields.List {
			if !plainStrings(fld.Type) {
				t.Errorf("CLAUDE.md rule \"The AI student never receives source material\": StudentContext field %v is not string or []string. "+
					"Only the human's own words and a probe string may reach the student; do not add domain.Source, domain.Claim or checker types.", fld.Names)
			}
		}
		return false
	})
	if !found {
		t.Error("teach.StudentContext not found in internal/teach/student.go; update this test if it moved, do not delete it")
	}
}

func plainStrings(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name == "string"
	case *ast.ArrayType:
		return plainStrings(x.Elt)
	}
	return false
}

var substrFuncs = map[string]bool{"Contains": true, "Index": true, "HasPrefix": true, "HasSuffix": true, "Count": true, "ContainsAny": true}

// Rule: "One code path verifies citations: internal/cite. Nothing else
// re-checks quotes." Outside internal/cite, no strings.Contains-style call may
// take an argument that mentions a quote. Heuristic: it looks at argument text.
func TestOnlyCiteChecksQuotes(t *testing.T) {
	r := root(t)
	for _, dir := range []string{"internal", "cmd"} {
		for _, path := range goFiles(t, filepath.Join(r, dir)) {
			rel, _ := filepath.Rel(r, path)
			if strings.HasPrefix(rel, "internal/cite/") {
				continue
			}
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, src, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || !substrFuncs[sel.Sel.Name] {
					return true
				}
				if pkg, ok := sel.X.(*ast.Ident); !ok || (pkg.Name != "strings" && pkg.Name != "bytes") {
					return true
				}
				for _, a := range call.Args {
					if strings.Contains(strings.ToLower(string(src[fset.Position(a.Pos()).Offset:fset.Position(a.End()).Offset])), "quote") {
						t.Errorf("%s: CLAUDE.md rule \"One code path verifies citations: internal/cite. Nothing else re-checks quotes\": "+
							"substring check on a quote. Call cite.Verify(sourceText, quote) instead.", fset.Position(call.Pos()))
					}
				}
				return true
			})
		}
	}
}

var (
	grantRe   = regexp.MustCompile(`(?is)\bGRANT\b[^;]*\b(UPDATE|DELETE|ALL)\b[^;]*\breview_events\b`)
	triggerRe = regexp.MustCompile(`(?is)\b(DROP\s+TRIGGER|ALTER\s+TABLE\s+(ONLY\s+)?review_events\s+(DISABLE|ENABLE)\s+(TRIGGER|RULE))[^;]*review_events`)
	policyRe  = regexp.MustCompile(`(?is)\bCREATE\s+POLICY\b[^;]*\bON\s+review_events\b[^;]*\bFOR\s+(UPDATE|DELETE|ALL)\b`)
)

// Rule: "review_events is append-only." No migration may grant UPDATE or DELETE
// on it, drop or disable its guard triggers, or add an update/delete policy.
func TestReviewEventsStaysAppendOnly(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(root(t), "migrations", "*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no migrations found: %v", err)
	}
	for _, p := range files {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		// Strip -- comments so prose cannot trip or hide a statement.
		sql := regexp.MustCompile(`--[^\n]*`).ReplaceAllString(string(b), "")
		for _, re := range []*regexp.Regexp{grantRe, triggerRe, policyRe} {
			if m := re.FindString(sql); m != "" {
				t.Errorf("%s: CLAUDE.md rule \"review_events is append-only\": migration weakens it: %q. "+
					"Record changes as new review_events rows (internal/store appends them); keep migrations 0002's triggers in place.",
					filepath.Base(p), strings.Join(strings.Fields(m), " "))
			}
		}
	}
}
