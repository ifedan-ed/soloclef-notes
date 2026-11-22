package notebookresearch

import (
	"context"
	"errors"
	"sync"
	"testing"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/testpostgres"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/pagereader"
)

// browser stands in for the browser reader: what it shows at each address,
// and the addresses it was asked to open.
type browser struct {
	shows map[string]pagereader.Page
	fails error
	mu    sync.Mutex
	asked []string
}

// Available: the browser has an account for everyone but Bob (a user-mode
// deployment where Bob connected none).
func (b *browser) Available(_ context.Context, userID string) (bool, error) {
	return userID != testpostgres.Bob, nil
}

func (b *browser) Read(_ context.Context, _ string, addresses []string) ([]pagereader.Page, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.asked = append(b.asked, addresses...)
	if b.fails != nil {
		return nil, b.fails
	}
	out := make([]pagereader.Page, len(addresses))
	for i, address := range addresses {
		out[i] = b.shows[address]
	}
	return out, nil
}

// With the browser switched on, a pasted page the crawler found drawn by
// script is read in the browser and says so; a page the crawler read, or
// one that failed for another reason, is not sent there. The research box
// is told the browser reads pages exactly when it does.
func TestAPageDrawnByScriptIsReadInTheBrowser(t *testing.T) {
	h := newHarness(t)
	const alice = testpostgres.Alice
	status, body := h.as(alice, "GET", "/api/v1/notebooks/10/research/sources", "")
	expect(t, "without a browser", status, body, 200, `"page_reader":"crawler"`)

	h.pages.byAddress["https://app.example/tides"] = pagereader.Page{Asked: "https://app.example/tides", URL: "https://app.example/tides",
		Status: pagereader.Empty, Scripted: true, Problem: "drawn by JavaScript"}
	shown := &browser{shows: map[string]pagereader.Page{
		"https://app.example/tides": {Asked: "https://app.example/tides", URL: "https://app.example/tides", Status: pagereader.Read, Title: "Live tides", Text: "High water at 06:12."},
	}}
	h.reads.RenderWith(shown)
	status, body = h.as(alice, "GET", "/api/v1/notebooks/10/research/sources", "")
	expect(t, "with a browser", status, body, 200, `"page_reader":"browserbase"`)

	out, err := chatSources(h).Add(context.Background(), approved(alice, 10, "https://app.example/tides", "https://tides.example/tables", "https://gone.example/"))
	if err != nil {
		t.Fatal(err)
	}
	if got := statuses(out); got != "added added added" {
		t.Fatalf("outcomes %s: %+v", got, out)
	}
	h.settle()
	if h.count(`documents WHERE user_id = '`+alice+`' AND document_metadata ->> 'read_from' = 'browser' AND title = 'Live tides' AND content LIKE '%High water at 06:12.%'`) != 1 {
		t.Error("the script-drawn page was not read in the browser")
	}
	if h.count(`documents WHERE user_id = '`+alice+`' AND document_metadata ->> 'read_from' = 'page' AND title = 'Tide tables'`) != 1 {
		t.Error("the page the crawler read was not kept as the crawler read it")
	}
	if len(shown.asked) != 1 || shown.asked[0] != "https://app.example/tides" {
		t.Errorf("the browser was asked for %v; only the script-drawn page goes there", shown.asked)
	}
}

// A browser that cannot open the page leaves the source unread, saying why
// in its words; nothing stands in for it.
func TestABrowserThatFailsLeavesThePageUnread(t *testing.T) {
	h := newHarness(t)
	const alice = testpostgres.Alice
	h.pages.byAddress["https://app.example/tides"] = pagereader.Page{Asked: "https://app.example/tides", URL: "https://app.example/tides",
		Status: pagereader.Empty, Scripted: true, Problem: "drawn by JavaScript"}
	h.reads.RenderWith(&browser{fails: errors.New("the browser service's quota for this server is used up")})
	if _, err := chatSources(h).Add(context.Background(), approved(alice, 10, "https://app.example/tides")); err != nil {
		t.Fatal(err)
	}
	h.settle()
	if h.count(`documents WHERE user_id = '`+alice+`' AND document_metadata ->> 'fetched' = 'false' AND document_metadata ->> 'fetch_problem' LIKE '%quota%'`) != 1 {
		t.Error("the unread page does not say the browser could not open it")
	}
}
