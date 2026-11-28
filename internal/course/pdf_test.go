package course

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeBin puts an executable shell script named name first on PATH.
func fakeBin(t *testing.T, name, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestPopplerSeesNoSecrets(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://secret-db")
	t.Setenv("OPENROUTER_API_KEY", "secret-key")
	seen := filepath.Join(t.TempDir(), "env.txt")
	fakeBin(t, "pdftotext", "env > "+seen+"\nprintf 'hello\\f'")
	texts, _, err := readPDF(ctx, []byte("%PDF-1.4"))
	if err != nil || len(texts) != 1 || texts[0] != "hello" {
		t.Fatalf("texts=%q err=%v", texts, err)
	}
	b, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	env := string(b)
	if strings.Contains(env, "secret") || strings.Contains(env, "DATABASE_URL") || strings.Contains(env, "OPENROUTER") {
		t.Fatalf("poppler saw the server environment:\n%s", env)
	}
	if !strings.Contains(env, "PATH=/usr/bin:/bin") {
		t.Fatalf("want the fixed PATH, got:\n%s", env)
	}
}

func TestEndlessPopplerOutputIsCut(t *testing.T) {
	fakeBin(t, "pdftotext", "exec yes")
	start := time.Now()
	_, _, err := readPDF(ctx, []byte("%PDF-1.4"))
	if err != errBadPDF {
		t.Fatalf("want errBadPDF, got %v", err)
	}
	if d := time.Since(start); d > 20*time.Second {
		t.Fatalf("took %v, the cap should stop it fast", d)
	}
}
