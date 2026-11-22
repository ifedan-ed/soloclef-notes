package answerpdf

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_studio/sandbox"
)

// Bench is the part of a sandbox session a render uses; a thread's
// deliverables.Bench is one.
type Bench interface {
	Run(ctx context.Context, command string) (sandbox.Result, error)
	ReadFile(ctx context.Context, path string, limit int64) ([]byte, error)
	WriteFile(ctx context.Context, path string, data []byte) error
}

// MaxPDFBytes bounds the PDF read back. An answer is a few pages; a PDF
// this large means something went wrong in the drawing, not a long answer.
const MaxPDFBytes = 32 << 20

// markFailed starts the line the command prints when a step fails, with the
// step's name after it.
const markFailed = "SOLOCLEF_ANSWER_PDF_FAILED "

// ErrRender is a render that the sandbox ran but that made no PDF: pandoc
// or LibreOffice refused the document. Its message names the step.
var ErrRender = errors.New("answerpdf: the answer could not be typeset")

// Render typesets doc in the sandbox and answers the PDF's bytes.
//
// Everything is written to a directory of its own under /tmp, not to
// /workspace, where the thread's own files are, and removed afterwards, so
// an export leaves the thread's sandbox as it found it.
func Render(ctx context.Context, bench Bench, doc Document) ([]byte, error) {
	reference, err := referenceDocx()
	if err != nil {
		return nil, fmt.Errorf("answerpdf: the reference document: %w", err)
	}
	markdown, metadata := Compose(doc)
	dir := "/tmp/soloclef-answer-" + randomName()
	defer func() {
		// Removed even when the request was cancelled: the files are the
		// person's answer and are not left in the sandbox.
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		_, _ = bench.Run(cleanup, "rm -rf -- "+quoted(dir))
	}()
	if _, err := bench.Run(ctx, "mkdir -p -- "+quoted(dir)); err != nil {
		return nil, err
	}
	for name, data := range map[string][]byte{"answer.md": markdown, "metadata.json": metadata, "reference.docx": reference, "spacing.lua": spacingFilter} {
		if err := bench.WriteFile(ctx, dir+"/"+name, data); err != nil {
			return nil, err
		}
	}
	ran, err := bench.Run(ctx, command(dir))
	if err != nil {
		return nil, err
	}
	if step := failedStep(ran.Output); step != "" || ran.TimedOut || !ran.OK() {
		return nil, fmt.Errorf("%w (step %q, exit %d, timed out %v): %s", ErrRender, step, ran.ExitCode, ran.TimedOut, clip(ran.Output))
	}
	pdf, err := bench.ReadFile(ctx, dir+"/answer.pdf", MaxPDFBytes)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(string(pdf[:min(len(pdf), 5)]), "%PDF-") {
		return nil, fmt.Errorf("%w: LibreOffice wrote something that is not a PDF", ErrRender)
	}
	return pdf, nil
}

// command is the shell command that turns the directory's answer.md into
// answer.pdf.
//
// pandoc reads GitHub's Markdown, as the chat does, with dollar maths. A
// picture an answer links to is shown as its description: the sandbox has
// no network, so pandoc cannot fetch it. (pandoc's own --sandbox would say
// the same more strictly, but the image's pandoc reads its built-in
// reference parts from disk, which --sandbox forbids.) Raw HTML in an answer
// is dropped, as the chat drops it. LibreOffice gets a profile directory of its own: two
// conversions sharing the default profile lock each other out.
func command(dir string) string {
	var b strings.Builder
	b.WriteString("cd " + quoted(dir) + " || exit 1\n")
	b.WriteString(`fail() { echo "` + markFailed + `$1"; exit 0; }` + "\n")
	b.WriteString(`pandoc --from=gfm+tex_math_dollars --to=docx --reference-doc=reference.docx --metadata-file=metadata.json --lua-filter=spacing.lua --output=answer.docx answer.md 2>pandoc.log || { cat pandoc.log; fail pandoc; }` + "\n")
	b.WriteString(`soffice --headless "-env:UserInstallation=file://$PWD/profile" --convert-to pdf --outdir "$PWD" answer.docx >soffice.log 2>&1; test -s answer.pdf || { cat soffice.log; fail converting; }` + "\n")
	return b.String()
}

// failedStep is the step the command said failed, or "".
func failedStep(output string) string {
	for _, line := range strings.Split(output, "\n") {
		if step, found := strings.CutPrefix(strings.TrimSpace(line), strings.TrimSpace(markFailed)); found {
			return strings.TrimSpace(step)
		}
	}
	return ""
}

// clip is a command's output cut for a log line.
func clip(output string) string {
	const limit = 2000
	if len(output) <= limit {
		return output
	}
	return output[:limit] + "…"
}

// quoted is text as one word of a shell command.
func quoted(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}

// randomName is a directory name no other render in the same sandbox has.
func randomName() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
