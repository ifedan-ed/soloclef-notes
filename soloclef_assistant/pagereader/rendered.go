package pagereader

import (
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"git.danvics.com/danvics/soloclef/soloclef_agent/citation"
)

// BrowserToolName is what the model calls the browser reader
// (pagereader/browserbase): the tool for a page drawn by JavaScript. It is
// named here, beside ToolName, because Card reads both tools' results and
// this package cannot import the browser's.
const BrowserToolName = "browse_page"

// CheckAddress checks an address as the page reader does before it reads
// one, and returns it parsed, or nil and the sentence that says why not.
// The browser reader holds the model's addresses to the same rule.
func CheckAddress(raw string) (*url.URL, string) {
	return address(raw)
}

// Rendered is the Page for HTML a browser rendered: what the page showed
// after its scripts ran, extracted as a fetched page is (extract), so a
// rendered page loses its furniture and hidden text the same way. asked is
// the address as given, final where the browser ended up; truncated says
// the HTML was cut to the caller's limit.
func Rendered(asked string, final *url.URL, html string, truncated bool, maxBytes int64) Page {
	page := Page{Asked: asked, URL: final.String(), Status: Read}
	content, err := extract(strings.NewReader(html), final)
	if err != nil {
		// html.Parse fails on one thing only: a page nested deeper than
		// any real page is.
		return Page{Asked: asked, URL: page.URL, Status: Failed, Problem: "The page's HTML could not be read."}
	}
	page.Title, page.Text = firstRunes(content.Title, maxTitle), content.Text
	if page.Text == "" {
		page.Status = Empty
		page.Problem = "The page was opened in a browser and shows no readable text."
		return page
	}
	if truncated {
		page.Notes = append(page.Notes, fmt.Sprintf("Cut: the rendered page is larger than %d bytes and only its first %d bytes were read.", maxBytes, maxBytes))
	}
	if utf8.RuneCountInString(page.Text) < thinPage {
		// Said, not hidden: a page that is still drawing when it is read,
		// or one behind a wall, renders as next to nothing.
		page.Notes = append(page.Notes, "The page shows very little text even in a browser: it may need a sign-in, or it may be a page of pictures or controls.")
	}
	return page
}

// Format writes pages as the model reads them, cut to share maxChars
// between them: the form the page reader's own result has (render), which
// Card reads back. The browser reader formats its pages with it so that a
// page read either way is numbered, cut and shown alike.
func Format(pages []Page, maxChars int, registry *citation.Registry) string {
	(&Reader{settings: Settings{MaxChars: maxChars}}).share(pages)
	return render(pages, registry)
}
