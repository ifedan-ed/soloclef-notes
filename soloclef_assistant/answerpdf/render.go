package answerpdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// The typesetting runs Typst (typst.app), one static program, in the API's
// own container: no sandbox, no service, no network. It is safe to run there
// because of what it is given and how it is run:
//
//   - The document is code this package wrote, with every word of the
//     answer as a string literal (typst.go), so nothing an answer says can
//     run as Typst code; and Typst code itself cannot run a program.
//   - It reads only under its root, and the document comes on its
//     standard input. The root is an empty directory, or, for an answer
//     with figures, a read-only directory of the run's own that holds
//     those figures and nothing else (Render's root).
//   - Packages are off: the package directories are that same empty
//     directory, which it cannot write to, and its network is pointed at a
//     closed port, so an import (which the document never has) fails at
//     once instead of fetching.
//   - Fonts come only from the font directory given: the system's and the
//     ones built into Typst are both ignored, so every page looks the same
//     on every server.
//   - Each run is bounded: its address space and its processor time by
//     resource limits set before the document is written to it, its wall
//     time by the request's context, its output by MaxPDFBytes, and how
//     many run at once by Typesetter's slots.

// MaxPDFBytes bounds the PDF read back. An answer is a few pages; a PDF
// this large means something went wrong in the drawing, not a long answer.
const MaxPDFBytes = 32 << 20

const (
	// memoryLimit is the most address space one run may map. The longest
	// table the tests draw (5,000 rows, 171 pages) peaks at about 480 MB
	// resident; this leaves room for that and stops a runaway long before
	// it could take the API container's memory.
	memoryLimit = 1 << 30
	// cpuSeconds is the most processor time one run may use. A long
	// answer takes well under a second; the request's own limit (the
	// route's) is the one a person meets.
	cpuSeconds = 20
	// concurrentRuns is how many documents are typeset at once; another
	// request waits for a slot, within its own time limit. Bounded so that
	// many readers pressing the button at once cannot stack up runs, each
	// with its memory, in the API's container: two at their limit are
	// 2 GB, and a typical answer takes 25 MB and a tenth of a second.
	concurrentRuns = 2
	// threads is the threads each run may use: a document is small, and
	// the runs should not take every core the API has.
	threads = 2
)

// ErrRender is a document Typst refused or could not finish. Its message
// says why, without the answer's text.
var ErrRender = errors.New("answerpdf: the answer could not be typeset")

// Typesetter runs Typst. Make one with NewTypesetter and Close it at
// shutdown.
type Typesetter struct {
	program string
	fonts   string
	// empty is the run's root and its package directories: an empty
	// directory it cannot write to.
	empty string
	slots chan struct{}
}

// requiredFonts are the families answer.typ and the figures (figureFaces)
// name. Typst would set text in another face if one were missing, so
// NewTypesetter checks for each.
var requiredFonts = []string{"Carlito", "Noto Sans CJK SC", "Noto Sans Mono CJK SC", "DejaVu Sans", "DejaVu Sans Mono", "Latin Modern Math", "Latin Modern Roman", "FreeSans", "Noto Color Emoji"}

// NewTypesetter checks that program is a Typst that runs and that fontDir
// holds every face the template names, and makes the empty directory runs
// are rooted in. Both settings are required: an error here stops the API
// at start rather than at a reader's first download.
func NewTypesetter(ctx context.Context, program, fontDir string) (*Typesetter, error) {
	if program == "" || fontDir == "" {
		return nil, errors.New("answerpdf: the Typst program and the font directory must both be set")
	}
	if info, err := os.Stat(fontDir); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("answerpdf: the font directory %q is not a directory: %v", fontDir, err)
	}
	empty, err := os.MkdirTemp("", "answerpdf-empty-")
	if err != nil {
		return nil, fmt.Errorf("answerpdf: the empty directory: %w", err)
	}
	// Read-only for its owner too: nothing a run does can leave a file in
	// it, so it stays empty for the next.
	if err := os.Chmod(empty, 0o500); err != nil {
		_ = os.Remove(empty)
		return nil, fmt.Errorf("answerpdf: the empty directory: %w", err)
	}
	t := &Typesetter{program: program, fonts: fontDir, empty: empty, slots: make(chan struct{}, concurrentRuns)}
	listed, err := t.listFonts(ctx)
	if err != nil {
		t.Close()
		return nil, err
	}
	for _, family := range requiredFonts {
		if !listed[family] {
			t.Close()
			return nil, fmt.Errorf("answerpdf: the font %q is not in %s", family, fontDir)
		}
	}
	return t, nil
}

// Close removes the empty directory.
func (t *Typesetter) Close() {
	_ = os.Chmod(t.empty, 0o700)
	_ = os.Remove(t.empty)
}

// listFonts runs "typst fonts" with the runs' font settings: the families
// Typst finds, which is also the check that the program runs at all.
func (t *Typesetter) listFonts(ctx context.Context) (map[string]bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, t.program, "fonts", "--ignore-system-fonts", "--ignore-embedded-fonts", "--font-path", t.fonts)
	cmd.Env = t.environment()
	cmd.Dir = t.empty
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("answerpdf: %s could not list its fonts: %w", t.program, err)
	}
	listed := map[string]bool{}
	for _, line := range strings.Split(string(output), "\n") {
		listed[strings.TrimSpace(line)] = true
	}
	return listed, nil
}

// environment is all a run is given: a home and caches in the empty
// directory, and every proxy variable pointed at a closed port, so that if
// anything ever asked Typst to fetch a package the request would be
// refused on this machine.
func (t *Typesetter) environment() []string {
	const nowhere = "http://127.0.0.1:1"
	return []string{
		"HOME=" + t.empty, "XDG_CACHE_HOME=" + t.empty, "XDG_DATA_HOME=" + t.empty,
		"HTTPS_PROXY=" + nowhere, "HTTP_PROXY=" + nowhere, "ALL_PROXY=" + nowhere,
		"https_proxy=" + nowhere, "http_proxy=" + nowhere, "all_proxy=" + nowhere,
		"NO_PROXY=", "no_proxy=",
	}
}

// Render typesets doc and answers the PDF's bytes.
func (t *Typesetter) Render(ctx context.Context, doc Document) ([]byte, error) {
	source := Compose(doc)
	select {
	case t.slots <- struct{}{}:
		defer func() { <-t.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	root, cleanup, err := t.root(doc)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	return t.compile(ctx, source, root, doc.Date)
}

// root is the directory a run may read: the shared empty one for an answer
// with no figures, or else a directory of this run's own holding only its
// figures (figurePath), made read-only before Typst starts and removed
// with its files when the run ends. A figure's bytes are figureSVG's, so
// nothing in the directory points anywhere else.
func (t *Typesetter) root(doc Document) (string, func(), error) {
	var svgs [][]byte
	for _, part := range doc.Parts {
		if part.Drawn != nil && part.Drawn.Figure != nil {
			svgs = append(svgs, part.Drawn.Figure.SVG)
		}
	}
	if len(svgs) == 0 {
		return t.empty, func() {}, nil
	}
	dir, err := os.MkdirTemp("", "answerpdf-run-")
	if err != nil {
		return "", nil, fmt.Errorf("answerpdf: the run's directory: %w", err)
	}
	cleanup := func() {
		_ = os.Chmod(dir, 0o700)
		_ = os.RemoveAll(dir)
	}
	for i, svg := range svgs {
		if err := os.WriteFile(filepath.Join(dir, figurePath(i+1)), svg, 0o400); err != nil {
			cleanup()
			return "", nil, fmt.Errorf("answerpdf: writing a figure: %w", err)
		}
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("answerpdf: the run's directory: %w", err)
	}
	return dir, cleanup, nil
}

// compile runs Typst on one document.
func (t *Typesetter) compile(ctx context.Context, source []byte, root string, date time.Time) ([]byte, error) {
	cmd := exec.CommandContext(ctx, t.program, "compile",
		"--root", root,
		"--package-path", t.empty,
		"--package-cache-path", t.empty,
		"--font-path", t.fonts,
		"--ignore-system-fonts",
		"--ignore-embedded-fonts",
		"--jobs", strconv.Itoa(threads),
		// The PDF's own creation date is the answer's, so the same answer
		// prints as the same bytes.
		"--creation-timestamp", strconv.FormatInt(date.Unix(), 10),
		"--diagnostic-format", "short",
		"--format", "pdf",
		"-", "-")
	cmd.Env = t.environment()
	cmd.Dir = t.empty
	// Killed with the API, never left running on its own.
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	cmd.WaitDelay = 2 * time.Second
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	// A PDF past its limit stops the run there. cmd.Process is set by
	// Start before the goroutine that writes to pdf begins.
	pdf := &capped{limit: MaxPDFBytes, kill: func() { _ = cmd.Process.Kill() }}
	diagnostics := &capped{limit: 4096, quiet: true}
	cmd.Stdout = pdf
	cmd.Stderr = diagnostics
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("answerpdf: starting Typst: %w", err)
	}
	// The limits are set before the document is written: until then the
	// program has nothing of the answer to work on.
	if err := limit(cmd.Process.Pid); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, fmt.Errorf("answerpdf: limiting Typst: %w", err)
	}
	_, writeErr := stdin.Write(source)
	_ = stdin.Close()
	err = cmd.Wait()
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case pdf.over:
		return nil, fmt.Errorf("%w: the PDF is larger than %d bytes", ErrRender, MaxPDFBytes)
	case err != nil:
		return nil, fmt.Errorf("%w (%v): %s", ErrRender, err, firstError(diagnostics.String()))
	case writeErr != nil:
		return nil, fmt.Errorf("%w: writing the document: %v", ErrRender, writeErr)
	}
	out := pdf.Bytes()
	if !bytes.HasPrefix(out, []byte("%PDF-")) {
		return nil, fmt.Errorf("%w: Typst wrote something that is not a PDF", ErrRender)
	}
	return out, nil
}

// limit sets one run's resource limits.
func limit(pid int) error {
	if err := unix.Prlimit(pid, unix.RLIMIT_AS, &unix.Rlimit{Cur: memoryLimit, Max: memoryLimit}, nil); err != nil {
		return err
	}
	return unix.Prlimit(pid, unix.RLIMIT_CPU, &unix.Rlimit{Cur: cpuSeconds, Max: cpuSeconds + 1}, nil)
}

// firstError is the first error line of Typst's diagnostics, for the log:
// short, and without the source lines the long form quotes (which would be
// the answer's own words).
func firstError(diagnostics string) string {
	for _, line := range strings.Split(diagnostics, "\n") {
		if strings.Contains(line, "error:") {
			return clip(strings.TrimSpace(line), 300)
		}
	}
	return clip(strings.TrimSpace(diagnostics), 300)
}

func clip(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return strings.ToValidUTF8(text[:limit], "") + "…"
}

// capped is an output buffer that holds at most limit bytes. Past it, it
// kills the run (kill) or, quiet, keeps the start and drops the rest.
type capped struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	limit int
	quiet bool
	over  bool
	kill  func()
}

func (c *capped) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	room := c.limit - c.buf.Len()
	if len(p) <= room {
		return c.buf.Write(p)
	}
	c.buf.Write(p[:max(room, 0)])
	if c.quiet {
		return len(p), nil
	}
	if !c.over {
		c.over = true
		if c.kill != nil {
			c.kill()
		}
	}
	return 0, errors.New("answerpdf: output limit reached")
}

func (c *capped) Bytes() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.Bytes()
}

func (c *capped) String() string { return string(c.Bytes()) }
