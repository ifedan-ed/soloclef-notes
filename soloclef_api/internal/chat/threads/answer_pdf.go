package threads

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	// The reader's time zone is looked up by name, and the API's image has
	// no zone files of its own.
	_ "time/tzdata"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/artifacts"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/citedsources"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/errorenvelope"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/answerpdf"
)

// AnswerPDFPath is one answer of a thread as a PDF (soloclef_assistant/answerpdf).
const AnswerPDFPath = "/api/v1/threads/{thread_id}/messages/{message_id}/pdf"

// Print typesets an answer of the caller's thread. It runs in the thread's
// own sandbox, so it is handed in by the chat, which holds the sandbox
// client. It answers ErrPrintUnavailable or ErrPrintBusy when no sandbox
// can be had.
type Print func(ctx context.Context, userID string, threadID int64, doc answerpdf.Document) ([]byte, error)

// Why an answer could not be printed, in words for the person.
var (
	// ErrPrintUnavailable is a deployment with no sandbox service.
	ErrPrintUnavailable = errors.New("PDF export is not available on this server.")
	// ErrPrintBusy is an account whose sandboxes are all in use.
	ErrPrintBusy = errors.New("All of your code sandboxes are in use. Try again in a few minutes.")
)

// printLimit bounds one export, sandbox included. It is held under the
// phone app's 30 seconds for a read's answer to begin (READ_ANSWER_MS in
// soloclef_mobile/src/lib/api/client.ts), so a stuck render is answered with
// a sentence the app can show rather than dropped as a lost connection. A
// typical answer takes a few seconds; the first export of a thread a few
// more while its sandbox starts.
const printLimit = 25 * time.Second

const (
	answerAbsent = "Answer not found"
	printFailed  = "The PDF could not be made. Try again, and if it fails again, report it."
	printSlow    = "The PDF took too long to make. Try again."
	// printNamed is the stem a download is named after when the answer
	// has no question before it.
	printNamed    = "Answer"
	timeZoneQuery = "time_zone"
)

var errAnswerAbsent = &refusal{status: http.StatusNotFound, message: answerAbsent}

// answerPDF answers the PDF of one answer of the caller's thread: its
// question as the title, the day it was written, the answer, and the
// sources its citations point at.
//
// An answer of another account's thread is "Thread not found", as on every
// thread route; an id in the caller's thread that is not an answer (a
// question, or another thread's message) is "Answer not found".
func (r Routes) answerPDF(ctx huma.Context) {
	s := r.Service
	answer := r.answerer(ctx, "an answer could not be exported as PDF")
	caller, thread, ok := r.threadFor(answer)
	if !ok {
		return
	}
	messageID, ok := answer.pathID("message_id")
	if !ok {
		return
	}
	zone, failure := readTimeZone(queryOf(ctx))
	if failure != nil {
		answer.invalid([]errorenvelope.Failure{*failure})
		return
	}
	found, err := s.Store.AnswerWithQuestion(ctx.Context(), caller.UserID, thread.ID, messageID)
	if err != nil {
		answer.refuse(err, "could not read the answer")
		return
	}
	numbered := answerpdf.Number(texts(found.Answer))
	passages, err := s.Store.CitedPassages(ctx.Context(), caller.UserID, answerpdf.ChunkIDs(numbered.Citations))
	if err != nil {
		answer.fail("could not name the answer's sources", err)
		return
	}
	question := strings.Join(texts(found.Question), "\n\n")
	doc := answerpdf.Document{
		Question: question,
		Date:     found.CreatedAt.In(zone),
		Answer:   numbered.Text,
		Sources:  answerpdf.Sources(numbered.Citations, passages),
	}

	printing, cancel := context.WithTimeout(ctx.Context(), printLimit)
	defer cancel()
	pdf, err := s.Print(printing, caller.UserID, thread.ID, doc)
	switch {
	case errors.Is(err, ErrPrintUnavailable), errors.Is(err, ErrPrintBusy):
		if errors.Is(err, ErrPrintBusy) {
			answer.response.Header().Set("Retry-After", "60")
		}
		answer.errors.Write(answer.response, http.StatusServiceUnavailable, err.Error(), answer.requestID)
		return
	case err != nil && ctx.Context().Err() != nil:
		// The caller went away; nobody is left to answer.
		return
	case err != nil && printing.Err() != nil:
		answer.logger.WarnContext(ctx.Context(), "an answer took too long to typeset",
			"request_id", answer.requestID, "thread_id", thread.ID, "message_id", messageID, "error", err.Error())
		answer.errors.Write(answer.response, http.StatusServiceUnavailable, printSlow, answer.requestID)
		return
	case err != nil:
		answer.logger.ErrorContext(ctx.Context(), "an answer could not be typeset",
			"request_id", answer.requestID, "thread_id", thread.ID, "message_id", messageID, "error", err.Error())
		answer.errors.Write(answer.response, http.StatusInternalServerError, printFailed, answer.requestID)
		return
	}

	stem := strings.Join(strings.Fields(question), " ")
	if stem == "" {
		stem = printNamed
	}
	header := answer.response.Header()
	header.Set("Content-Type", "application/pdf")
	header.Set("Content-Length", strconv.Itoa(len(pdf)))
	// Named after the question, as a Studio download is named after its
	// title, and saved rather than shown: the apps hand it to a download
	// or the share sheet.
	header.Set("Content-Disposition", artifacts.ContentDisposition(artifacts.DownloadName(stem, "answer.pdf"), false))
	// The person's own words, made on request: kept by no cache.
	header.Set("Cache-Control", "private, no-store")
	answer.response.WriteHeader(http.StatusOK)
	_, _ = answer.response.Write(pdf)
}

// readTimeZone is the reader's time zone, the day the PDF is dated in: an
// IANA name ("Africa/Lagos"). Absent is UTC, said plainly rather than
// guessed from the server's own zone.
func readTimeZone(query map[string][]string) (*time.Location, *errorenvelope.Failure) {
	values := query[timeZoneQuery]
	if len(values) == 0 {
		return time.UTC, nil
	}
	// The last of a repeated value is the one read, as everywhere in the
	// API (internal/requestnumber).
	name := values[len(values)-1]
	if name != "" && name != "Local" && strings.TrimSpace(name) == name && len(name) <= 64 {
		if zone, err := time.LoadLocation(name); err == nil {
			return zone, nil
		}
	}
	return nil, &errorenvelope.Failure{Location: []string{"query", timeZoneQuery},
		Message: "time_zone must be an IANA time zone, such as Africa/Lagos"}
}

// texts are the text parts of a message's saved content, in order. Content
// that is not a list of parts (a row written by something else) has none.
func texts(content []byte) []string {
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if len(content) == 0 || json.Unmarshal(content, &parts) != nil {
		return nil
	}
	var out []string
	for _, part := range parts {
		if part.Type == "text" {
			out = append(out, part.Text)
		}
	}
	return out
}

// AnsweredQuestion is an answer with the question before it.
type AnsweredQuestion struct {
	// Answer and Question are saved content; Question is nil for an answer
	// with no question before it.
	Answer, Question []byte
	CreatedAt        time.Time
}

// AnswerWithQuestion is one answer of the account's thread with its
// question, or errAnswerAbsent.
func (s Store) AnswerWithQuestion(ctx context.Context, userID string, threadID, messageID int64) (AnsweredQuestion, error) {
	if messageID < 1 {
		return AnsweredQuestion{}, errAnswerAbsent
	}
	row, err := New(s.Pool).AnswerWithQuestion(ctx, AnswerWithQuestionParams{UserID: userID, ThreadID: threadID, MessageID: messageID})
	if errors.Is(err, pgx.ErrNoRows) {
		return AnsweredQuestion{}, errAnswerAbsent
	}
	if err != nil {
		return AnsweredQuestion{}, err
	}
	return AnsweredQuestion{Answer: row.Content, Question: row.Question, CreatedAt: row.CreatedAt}, nil
}

// CitedPassages names the cited passages that are the account's, by chunk
// id: the statement the web's copy names its sources with
// (internal/citedsources), so a PDF and a copy list the same titles.
func (s Store) CitedPassages(ctx context.Context, userID string, chunkIDs []int64) (map[int64]answerpdf.Passage, error) {
	named := map[int64]answerpdf.Passage{}
	if len(chunkIDs) == 0 {
		return named, nil
	}
	rows, err := citedsources.New(s.Pool).CitedPassages(ctx, citedsources.CitedPassagesParams{ChunkIds: chunkIDs, UserID: userID})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		passage := answerpdf.Passage{Title: row.Title}
		if row.PageStart != nil {
			passage.Page = *row.PageStart
		}
		named[row.ChunkID] = passage
	}
	return named, nil
}
