package answerpdf

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_studio/sandbox"
)

// The real render, opt-in: SOLOCLEF_ANSWERPDF_TEST_IMAGE names the sandbox
// image (docker/sandbox, e.g. "soloclefgo-sandbox:local"), and each command
// runs in a fresh container of it with no network, as a sandbox runs. Set
// SOLOCLEF_ANSWERPDF_TEST_OUT to a directory to keep the PDF and look at it.

// dockerBench is a sandbox made of `docker run`: /tmp inside is a directory
// of the test's, so the files written and read are the container's.
type dockerBench struct {
	image, tmp string
}

func (b dockerBench) host(path string) (string, error) {
	rest, ok := strings.CutPrefix(path, "/tmp/")
	if !ok {
		return "", errors.New("the docker bench holds files under /tmp only")
	}
	return filepath.Join(b.tmp, rest), nil
}

func (b dockerBench) Run(ctx context.Context, command string) (sandbox.Result, error) {
	run := exec.CommandContext(ctx, "docker", "run", "--rm", "--network", "none", "-v", b.tmp+":/tmp",
		"--entrypoint", "bash", b.image, "-c", command)
	output, err := run.CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return sandbox.Result{Output: string(output), ExitCode: exit.ExitCode()}, nil
	}
	return sandbox.Result{Output: string(output)}, err
}

func (b dockerBench) ReadFile(_ context.Context, path string, limit int64) ([]byte, error) {
	at, err := b.host(path)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(at)
	if int64(len(data)) > limit {
		return nil, sandbox.ErrTooLarge
	}
	return data, err
}

func (b dockerBench) WriteFile(_ context.Context, path string, data []byte) error {
	at, err := b.host(path)
	if err != nil {
		return err
	}
	return os.WriteFile(at, data, 0o644)
}

const realAnswer = "## The formula\n\n" +
	"The roots of $$ax^2 + bx + c = 0$$ are [citation:812], and a price of $3 or $5 stays text.\n\n" +
	"$$\nx = \\frac{-b \\pm \\sqrt{b^2 - 4ac}}{2a}\n$$\n\n" +
	"- **Discriminant** \\(\\Delta = b^2 - 4ac\\) decides the kind of root, which is a long enough item to wrap onto a second line under its bullet [citation:https://en.wikipedia.org/wiki/Quadratic_formula].\n" +
	"  - nested item\n" +
	"- Two real roots when $$\\Delta > 0$$ [citation:812, 90]\n\n" +
	"1. First\n2. Second\n\n" +
	"| Case | Roots | Notes |\n|---|---|---|\n| $$\\Delta > 0$$ | two real | crosses the axis twice, and this cell is long enough to wrap |\n| $$\\Delta = 0$$ | one double | touches |\n\n" +
	"```python\ndef roots(a, b, c):\n    return (-b + (b*b - 4*a*c) ** 0.5) / (2*a)  # costs $0, a comment long enough to reach past the right edge of the page\n```\n\n" +
	"> A quotation with `inline $code` and *emphasis*.\n\n" +
	"![a picture](https://example.com/x.png)\n\n" +
	"### Third level\n\nText with a [link](https://example.com) and ~~struck~~ words.\n\n" +
	// What follows a list, and what follows a table: each must keep its
	// distance (spacing.lua and the styles).
	"## After lists\n\n- a list item\n- the last item\n\n| Drug | Dose |\n|---|---|\n| Amoxicillin | 45 mg/kg |\n\nA paragraph right after the table.\n\n" +
	"- another list\n- its last item\n\n### A heading after a list\n\n1. numbered\n2. list\n\n```\ncode after a list\n```\n\n" +
	"- a list before a paragraph\n\nThe paragraph after it.\n\n| Last | Table |\n|---|---|\n| ends | the answer |\n"

func TestRenderInTheSandboxImage(t *testing.T) {
	image := os.Getenv("SOLOCLEF_ANSWERPDF_TEST_IMAGE")
	if image == "" {
		t.Skip("SOLOCLEF_ANSWERPDF_TEST_IMAGE is not set")
	}
	numbered := Number([]string{realAnswer})
	doc := Document{
		Question: "What is the quadratic formula, and when does it give two real roots? (asked with *stars* and $9)",
		Date:     time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC),
		Answer:   numbered.Text,
		Sources: Sources(numbered.Citations, map[int64]Passage{
			812: {Title: "Algebra notes", Page: 4},
		}),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pdf, err := Render(ctx, dockerBench{image: image, tmp: t.TempDir()}, doc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("not a PDF: %q", pdf[:min(len(pdf), 20)])
	}
	if out := os.Getenv("SOLOCLEF_ANSWERPDF_TEST_OUT"); out != "" {
		if err := os.WriteFile(filepath.Join(out, "answer.pdf"), pdf, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
