package answerpdf

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestMathsContactSheet typesets every formula of the corpus on a page of
// its own, as the PDF sets a displayed formula, and keeps the pictures for
// a side-by-side sheet with KaTeX's drawing of the same formula: opt-in,
// with the real typesetter and SOLOCLEF_ANSWERPDF_TEST_SHEET naming the
// directory. It writes corpus.json (each formula's category, LaTeX and
// Typst) and typst/NNN.png; the sheet itself is put together from them by
// rendering the LaTeX with KaTeX (soloclef_web's version) in a browser.
func TestMathsContactSheet(t *testing.T) {
	out := os.Getenv("SOLOCLEF_ANSWERPDF_TEST_SHEET")
	if out == "" {
		t.Skip("SOLOCLEF_ANSWERPDF_TEST_SHEET is not set")
	}
	typesetter := realTypesetter(t)
	if err := os.MkdirAll(filepath.Join(out, "typst"), 0o755); err != nil {
		t.Fatal(err)
	}
	type entry struct {
		Index    int    `json:"index"`
		Category string `json:"category"`
		LaTeX    string `json:"latex"`
		Typst    string `json:"typst"`
	}
	var entries []entry
	var doc strings.Builder
	doc.WriteString(template)
	doc.WriteString("\n#set page(width: 16cm, height: auto, margin: 6pt, footer: none)\n" +
		"#set text(font: body-fonts, size: 11pt, fill: ink)\n" +
		"#show math.equation: set text(font: maths-fonts)\n")
	for i, c := range mathsCorpus {
		typst := translateMaths(c.latex)
		entries = append(entries, entry{Index: i, Category: c.category, LaTeX: c.latex, Typst: typst})
		if i > 0 {
			doc.WriteString("#pagebreak()\n")
		}
		doc.WriteString("$ " + typst + " $\n")
	}
	raw, _ := json.MarshalIndent(entries, "", " ")
	if err := os.WriteFile(filepath.Join(out, "corpus.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "corpus.typ"), []byte(doc.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(context.Background(), typesetter.program, "compile", "--root", typesetter.empty,
		"--font-path", typesetter.fonts, "--ignore-system-fonts", "--ignore-embedded-fonts",
		"--package-path", typesetter.empty, "--package-cache-path", typesetter.empty, "--diagnostic-format", "short",
		"--format", "png", "--ppi", "254", "-", filepath.Join(out, "typst", "{0p}.png"))
	cmd.Stdin = strings.NewReader(doc.String())
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil || stderr.Len() > 0 {
		t.Fatalf("typst (%v):\n%s", err, stderr.String())
	}
	fmt.Fprintf(os.Stderr, "%d formulas\n", len(entries))
}
