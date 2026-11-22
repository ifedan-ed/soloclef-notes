package threads

import (
	"errors"
	"strings"
	"testing"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/answerpdf"
)

const answerPDF = "/api/v1/threads/1/messages/102/pdf"

func TestExportingAnAnswerAsPDF(t *testing.T) {
	w := newWorld(t)
	// The answer's citation is a passage of Ada's; a second answer cites
	// one of Ada's, one of Ben's and a web page, and comes after a question
	// and an answer that are not its own.
	w.exec(`INSERT INTO documents (id, user_id, title, document_type, content, content_hash, status) VALUES
	  (7, '` + ada + `', 'Cell cycle notes', 'FILE', 'x', 'h7', '{"state": "ready"}'),
	  (8, '` + ben + `', 'Ben private', 'FILE', 'x', 'h8', '{"state": "ready"}')`)
	w.exec(`INSERT INTO chunks (id, document_id, user_id, content, page_start) VALUES
	  (481, 7, '` + ada + `', 'a', 12), (482, 8, '` + ben + `', 'b', 1)`)
	w.exec(`INSERT INTO new_chat_messages (id, role, content, thread_id, author_id, turn_id, created_at) VALUES
	  (104, 'ASSISTANT', '[{"type":"text","text":"Yes [citation:482] and [citation:https://example.org/cells] then [citation:481]."}]', 1, NULL, '1:2000', '2026-01-01T23:30:00Z')`)

	got := w.call(ada, "GET", answerPDF, "")
	if got.status != 200 || got.raw != "%PDF-1.7 answer" {
		t.Fatalf("the PDF: %d %s", got.status, got.raw)
	}
	if got.header.Get("Content-Type") != "application/pdf" || got.header.Get("Cache-Control") != "private, no-store" {
		t.Errorf("headers %v", got.header)
	}
	// Named after the question, its "<" and "&" made spaces.
	if disposition := got.header.Get("Content-Disposition"); !strings.HasPrefix(disposition, `attachment; filename="What is mitosis why.pdf"`) {
		t.Errorf("Content-Disposition %q", disposition)
	}
	if len(w.printed) != 1 {
		t.Fatalf("printed %d times", len(w.printed))
	}
	first := w.printed[0]
	if first.userID != ada || first.threadID != 1 {
		t.Errorf("printed for %s in thread %d", first.userID, first.threadID)
	}
	want := answerpdf.Document{
		Question: "What is <mitosis> & why?",
		Date:     time.Date(2026, 1, 1, 10, 0, 1, 0, time.UTC),
		Answer:   "Four phases &#91;1&#93;.",
		Sources:  []answerpdf.Source{{Name: "Cell cycle notes, p. 12"}},
	}
	if first.doc.Question != want.Question || !first.doc.Date.Equal(want.Date) || first.doc.Answer != want.Answer ||
		len(first.doc.Sources) != 1 || first.doc.Sources[0] != want.Sources[0] {
		t.Errorf("document\n got %+v\nwant %+v", first.doc, want)
	}

	// The later answer: its question is 103, the nearest before it; Ben's
	// passage is not named for Ada; the day is the reader's.
	if later := w.call(ada, "GET", "/api/v1/threads/1/messages/104/pdf?time_zone=Africa/Lagos", ""); later.status != 200 {
		t.Fatalf("the later answer: %d %s", later.status, later.raw)
	}
	second := w.printed[1].doc
	if second.Question != "Thanks" || second.Date.Format("2 January 2006") != "2 January 2026" {
		t.Errorf("question %q, date %s", second.Question, second.Date)
	}
	names := []answerpdf.Source{{Name: answerpdf.UnnamedSource}, {Name: "https://example.org/cells", Href: "https://example.org/cells"}, {Name: "Cell cycle notes, p. 12"}}
	for i, source := range second.Sources {
		if source != names[i] {
			t.Errorf("source %d: %+v, want %+v", i+1, source, names[i])
		}
	}
}

func TestAnAnswerPDFIsTheOwnersAlone(t *testing.T) {
	w := newWorld(t)
	for _, stranger := range []string{ben, dee} {
		w.refusedWith("another account's answer", w.call(stranger, "GET", answerPDF, ""), 404, threadAbsent)
	}
	for _, path := range []string{
		"/api/v1/threads/1/messages/101/pdf", // a question, not an answer
		"/api/v1/threads/1/messages/301/pdf", // Ben's message, named through Ada's thread
		"/api/v1/threads/2/messages/102/pdf", // Ada's answer, through another of her threads
		"/api/v1/threads/1/messages/999/pdf",
		"/api/v1/threads/1/messages/0/pdf",
	} {
		w.refusedWith(path, w.call(ada, "GET", path, ""), 404, answerAbsent)
	}
	if len(w.printed) != 0 {
		t.Errorf("printed for a refused request: %+v", w.printed)
	}
	if got := w.call(ada, "GET", answerPDF+"?time_zone=Mars/Olympus", ""); got.status != 422 || !strings.Contains(got.raw, "time_zone") {
		t.Errorf("an unknown time zone: %d %s", got.status, got.raw)
	}
}

func TestAnAnswerPDFThatCannotBeMade(t *testing.T) {
	w := newWorld(t)
	for _, c := range []struct {
		err     error
		status  int
		message string
		retry   string
	}{
		{ErrPrintBusy, 503, ErrPrintBusy.Error(), "60"},
		{ErrPrintUnavailable, 503, ErrPrintUnavailable.Error(), ""},
		{errors.New("LibreOffice fell over at /tmp/x"), 500, printFailed, ""},
	} {
		w.printErr.Store(&c.err)
		got := w.call(ada, "GET", answerPDF, "")
		w.refusedWith(c.err.Error(), got, c.status, c.message)
		if got.header.Get("Retry-After") != c.retry {
			t.Errorf("%v: Retry-After %q", c.err, got.header.Get("Retry-After"))
		}
	}
}
