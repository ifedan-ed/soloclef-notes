package answerpdf

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The real render, opt-in: SOLOCLEF_ANSWERPDF_TEST_TYPST names a Typst
// program (the version soloclef_api/Dockerfile pins) and
// SOLOCLEF_ANSWERPDF_TEST_FONTS the font directory the API image holds.
// Set SOLOCLEF_ANSWERPDF_TEST_OUT to a directory to keep the PDFs, the
// Typst sources and the timings, and look at them.

// realTypesetter is the Typesetter the environment names, or a skip.
func realTypesetter(t testing.TB) *Typesetter {
	t.Helper()
	program, fonts := os.Getenv("SOLOCLEF_ANSWERPDF_TEST_TYPST"), os.Getenv("SOLOCLEF_ANSWERPDF_TEST_FONTS")
	if program == "" || fonts == "" {
		t.Skip("SOLOCLEF_ANSWERPDF_TEST_TYPST and SOLOCLEF_ANSWERPDF_TEST_FONTS are not set")
	}
	typesetter, err := NewTypesetter(context.Background(), program, fonts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(typesetter.Close)
	return typesetter
}

// sampleDate is late in the evening in UTC and already the next day in
// Lagos, so a sample shows the date is the reader's.
var sampleDate = time.Date(2026, 11, 22, 23, 30, 0, 0, time.UTC).In(time.FixedZone("WAT", 3600))

func sampleDocument(t testing.TB, s sample) Document {
	parts := texts(s.texts...)
	if s.content != nil {
		parts = ReadAnswer(s.content(t))
	}
	numbered := Number(parts)
	return Document{
		Question: s.question,
		Date:     sampleDate,
		Parts:    numbered.Parts,
		Sources:  Sources(numbered.Citations, s.passages),
	}
}

func TestRenderSamples(t *testing.T) {
	typesetter := realTypesetter(t)
	out := os.Getenv("SOLOCLEF_ANSWERPDF_TEST_OUT")
	var timings strings.Builder
	for _, s := range samples() {
		t.Run(s.name, func(t *testing.T) {
			doc := sampleDocument(t, s)
			var pdf []byte
			for round := 0; round < 3; round++ {
				start := time.Now()
				var err error
				pdf, err = typesetter.Render(context.Background(), doc)
				took := time.Since(start)
				if err != nil {
					t.Fatal(err)
				}
				fmt.Fprintf(&timings, "%s\tround %d\t%v\t%d bytes\n", s.name, round, took.Round(time.Millisecond), len(pdf))
			}
			if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
				t.Fatalf("not a PDF: %q", pdf[:min(len(pdf), 20)])
			}
			// The same answer is the same bytes.
			again, err := typesetter.Render(context.Background(), doc)
			if err != nil || !bytes.Equal(again, pdf) {
				t.Errorf("a second render differs (err %v)", err)
			}
			if out != "" {
				if err := os.WriteFile(filepath.Join(out, s.name+".pdf"), pdf, 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(out, s.name+".typ"), Compose(doc), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
	t.Log("\n" + timings.String())
	if out != "" {
		if err := os.WriteFile(filepath.Join(out, "timings.tsv"), []byte(timings.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
