package browserbase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/pagereader"
)

// settlePoll is how often the text's length is measured while a page
// settles: often enough to stop soon after it is done, rarely enough that
// measuring is not what keeps the page busy.
const settlePoll = 300 * time.Millisecond

// page opens one address in a tab of its own and reads what it shows.
func (r *Reader) page(ctx context.Context, b *browser, asked string) pagereader.Page {
	failed := func(problem string) pagereader.Page {
		return pagereader.Page{Asked: asked, URL: asked, Status: pagereader.Failed, Problem: problem}
	}
	ctx, cancel := context.WithTimeout(ctx, r.settings.PageTimeout)
	defer cancel()

	var created struct {
		TargetID string `json:"targetId"`
	}
	if err := b.call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank"}, &created); err != nil {
		return failed(r.why(ctx, err))
	}
	// The tab is closed on the way out, on a context of its own, so a page
	// that ran out of time does not keep drawing in the session.
	defer func() {
		closing, stop := context.WithTimeout(context.Background(), releaseTimeout)
		defer stop()
		_ = b.call(closing, "", "Target.closeTarget", map[string]any{"targetId": created.TargetID}, nil)
	}()
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := b.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": created.TargetID, "flatten": true}, &attached); err != nil {
		return failed(r.why(ctx, err))
	}
	tab := attached.SessionID
	if err := b.call(ctx, tab, "Page.enable", nil, nil); err != nil {
		return failed(r.why(ctx, err))
	}
	var navigated struct {
		ErrorText string `json:"errorText"`
	}
	if err := b.call(ctx, tab, "Page.navigate", map[string]any{"url": asked}, &navigated); err != nil {
		return failed(r.why(ctx, err))
	}
	if navigated.ErrorText != "" {
		return failed(r.why(ctx, errNavigation))
	}
	if err := b.waitEvent(ctx, tab, "Page.loadEventFired"); err != nil {
		return failed(r.why(ctx, err))
	}
	r.settle(ctx, b, tab)

	// The HTML is cut in the page, so no more than MaxHTMLChars of it
	// crosses the connection.
	expression := `JSON.stringify({href: location.href, length: document.documentElement.outerHTML.length, html: document.documentElement.outerHTML.slice(0, ` + strconv.Itoa(r.settings.MaxHTMLChars) + `)})`
	var shown struct {
		Href   string `json:"href"`
		Length int    `json:"length"`
		HTML   string `json:"html"`
	}
	if err := r.evaluate(ctx, b, tab, expression, &shown); err != nil {
		return failed(r.why(ctx, err))
	}
	final, problem := pagereader.CheckAddress(shown.Href)
	if final == nil {
		return failed("The page moved to an address that cannot be read: " + problem)
	}
	// Where the page ended up is held to the rule the address was: a
	// redirect or a script may have gone somewhere else.
	if problem := r.public(ctx, final.Hostname()); problem != "" {
		page := failed(problem)
		page.URL = final.String()
		return page
	}
	return pagereader.Rendered(asked, final, shown.HTML, shown.Length > r.settings.MaxHTMLChars, int64(r.settings.MaxHTMLChars))
}

// settle waits, up to Settle, until the page's text has stopped growing
// between two measurements. A page that never settles is read as it is.
func (r *Reader) settle(ctx context.Context, b *browser, tab string) {
	ctx, cancel := context.WithTimeout(ctx, r.settings.Settle)
	defer cancel()
	last := -1
	for {
		var length int
		if err := r.evaluate(ctx, b, tab, `document.body ? document.body.innerText.length : 0`, &length); err != nil {
			return
		}
		if length == last && length > 0 {
			return
		}
		last = length
		select {
		case <-ctx.Done():
			return
		case <-time.After(settlePoll):
		}
	}
}

// evaluate runs an expression in the tab and decodes its value. A JSON
// string the page built is decoded once more into into.
func (r *Reader) evaluate(ctx context.Context, b *browser, tab, expression string, into any) error {
	var answer struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := b.call(ctx, tab, "Runtime.evaluate", map[string]any{"expression": expression, "returnByValue": true}, &answer); err != nil {
		return err
	}
	if answer.ExceptionDetails != nil {
		return fmt.Errorf("browserbase: the page's script failed: %s", answer.ExceptionDetails.Text)
	}
	if _, wanted := into.(*int); wanted {
		return json.Unmarshal(answer.Result.Value, into)
	}
	var text string
	if err := json.Unmarshal(answer.Result.Value, &text); err != nil {
		return err
	}
	return json.Unmarshal([]byte(text), into)
}

// why is a failed page in a sentence for the model and the person. The
// browser's own error is not shown: it is written for a programmer.
func (r *Reader) why(ctx context.Context, err error) string {
	switch {
	case errors.Is(err, errNavigation):
		return "The browser could not open this address: the site may not exist or may not answer."
	case ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded):
		return fmt.Sprintf("The page did not finish loading in the browser within %s.", r.settings.PageTimeout)
	default:
		return "The browser stopped answering while it read this page."
	}
}
