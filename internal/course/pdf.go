package course

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// MaxPages is the most pages one upload may have.
const MaxPages = 200

var errBadPDF = errors.New("We could not read that PDF. Check that it opens on your computer, or paste the text instead.")

// readPDF splits a PDF into page texts and PNG images (80 dpi) using poppler.
// Course text is untrusted data: it is only stored, never run or sent anywhere.
// An image that fails to render is nil; the page text is still usable.
func readPDF(ctx context.Context, pdf []byte) (texts []string, images [][]byte, err error) {
	dir, err := os.MkdirTemp("", "course-pdf-")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(file, pdf, 0o600); err != nil {
		return nil, nil, err
	}
	// One extra page tells us the file is over the limit without reading it all.
	out, err := run(ctx, 60*time.Second, maxText, "pdftotext", "-layout", "-f", "1", "-l", strconv.Itoa(MaxPages+1), file, "-")
	if err != nil || len(out) == 0 {
		return nil, nil, errBadPDF
	}
	// pdftotext ends every page with a form feed.
	parts := strings.Split(string(out), "\f")
	texts = parts[:len(parts)-1]
	if len(texts) == 0 {
		return nil, nil, errBadPDF
	}
	if len(texts) > MaxPages {
		return nil, nil, errors.New("That PDF has more than 200 pages. Split it into smaller files.")
	}
	for i := range texts {
		n := strconv.Itoa(i + 1)
		prefix := filepath.Join(dir, "p"+n)
		var img []byte
		if _, err := run(ctx, 30*time.Second, 1<<20, "pdftoppm", "-png", "-r", "80", "-f", n, "-l", n, "-singlefile", file, prefix); err == nil {
			img, _ = os.ReadFile(prefix + ".png")
		}
		images = append(images, img)
	}
	return texts, images, nil
}

// maxText caps what pdftotext may print (all pages). Poppler is fed untrusted
// files; a text bomb must not fill a 512 MB box.
const maxText = 20 << 20

var errTooMuch = errors.New("command printed too much")

// capWriter stops the command (by cancelling it) once more than max bytes arrive.
type capWriter struct {
	buf    bytes.Buffer
	max    int
	over   bool
	cancel context.CancelFunc
}

func (w *capWriter) Write(p []byte) (int, error) {
	if w.buf.Len()+len(p) > w.max {
		w.over = true
		w.cancel()
		return 0, errTooMuch
	}
	return w.buf.Write(p)
}

// run starts name with an empty environment (poppler never sees the database
// URL or model key) and at most max bytes of stdout. The binary is found on
// the server's own PATH; the child gets only a fixed one.
func run(ctx context.Context, d time.Duration, max int, name string, args ...string) ([]byte, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	out := &capWriter{max: max, cancel: cancel}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	cmd.Stdout = out
	err = cmd.Run()
	if out.over {
		return nil, errTooMuch
	}
	return out.buf.Bytes(), err
}
