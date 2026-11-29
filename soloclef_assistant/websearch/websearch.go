// Package websearch is the chat's two web search tools, Exa and Tavily.
//
// They are two tools and stay two: the person picks which one a message
// uses, each bills its own provider account, and each is offered only to a
// person who has a key for it, the server's or their own (ChosenKeys).
// Nothing here chooses between them or falls from one to the other, and a
// call is made with the one key chosen, never retried on another.
//
// # Design
//
//   - The model calls the search itself, with no specialist agent wrapped
//     round it to delegate to and summarise.
//   - Every result is its own source, cited by its address, so a chip leads
//     to the page a claim came from, not to the search as a whole.
//   - A provider's key is looked up when a call is made and held nowhere, so
//     a key removed in settings is gone from the next call.
//   - A person's own key is added natively, checked against the provider
//     before it is saved (Verify), and stored sealed, never read out of an
//     MCP server the person happened to add for that provider.
package websearch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"git.danvics.com/danvics/soloclef/soloclef_agent/citation"
	"git.danvics.com/danvics/soloclef/soloclef_agent/tool"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/cite"
)

// Provider is one search service.
type Provider string

const (
	Exa    Provider = "exa"
	Tavily Provider = "tavily"
)

// ToolName is the tool a provider is offered to the model as.
func (p Provider) ToolName() string { return string(p) + "_web_search" }

// Providers is every provider, in the order screens list them.
var Providers = []Provider{Exa, Tavily}

// ProviderNamed is the provider a name is, or false.
func ProviderNamed(name string) (Provider, bool) {
	for _, provider := range Providers {
		if string(provider) == name {
			return provider, true
		}
	}
	return "", false
}

func (p Provider) label() string {
	if p == Exa {
		return "Exa"
	}
	return "Tavily"
}

// The providers' search endpoints. They are constants, not settings: a key
// for Exa is only ever sent to Exa.
const (
	exaEndpoint    = "https://api.exa.ai/search"
	tavilyEndpoint = "https://api.tavily.com/search"
)

// maxResults is the most results one search returns, and the default.
const maxResults = 10

// Key is the key an account's call is made with, and whose it is: Own is
// the account's own key, false the deployment's. Whose it is changes only
// what a refusal tells the person to fix.
type Key struct {
	Value string
	Own   bool
}

// Keys finds the key an account's calls to a provider use (ChosenKeys in a
// deployment). found is false when there is none for the account: the
// provider is not set up for it.
type Keys interface {
	Key(ctx context.Context, userID string, provider Provider) (key Key, found bool, err error)
}

// Search is the two tools' shared machinery.
type Search struct {
	Keys Keys
	HTTP *http.Client
	// endpoints is replaced by tests; nil means the real ones.
	endpoints map[Provider]string
}

// Check reports what is missing. Called once at start-up.
func (s Search) Check() error {
	switch {
	case s.Keys == nil:
		return errors.New("websearch: Keys is not set")
	case s.HTTP == nil:
		return errors.New("websearch: the HTTP client is not set")
	}
	return nil
}

// Connected reports whether the account has a key to use for provider,
// the server's or its own, which is whether its tool is offered this turn.
func (s Search) Connected(ctx context.Context, userID string, provider Provider) (bool, error) {
	_, found, err := s.Keys.Key(ctx, userID, provider)
	return found, err
}

var parameters = json.RawMessage(`{"type":"object","properties":{"query":{"type":"string","minLength":1,"maxLength":400,"description":"What to search the web for, in plain words."},"max_results":{"type":"integer","minimum":1,"maximum":10,"description":"How many results to return. Default 10."}},"required":["query"]}`)

// Tool is provider's search for one account. It asks for no approval: it
// sends the provider a query and nothing of the user's documents.
func (s Search) Tool(userID string, provider Provider) tool.Tool {
	return tool.Tool{
		Name: provider.ToolName(),
		Description: "Search the web with " + provider.label() + ". Returns up to 10 results, each labelled [n]: title, address, a short matching passage, and the site and date when known. " +
			"Cite a result by writing its [n] right after the claim it supports.",
		Parameters: parameters,
		Approval:   tool.Auto,
		Parallel:   true,
		Run: func(ctx context.Context, call tool.Call) (string, error) {
			var args struct {
				Query      string `json:"query"`
				MaxResults *int   `json:"max_results"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return "", fmt.Errorf("the arguments are not readable: %w", err)
			}
			query := strings.TrimSpace(args.Query)
			if query == "" || len([]rune(query)) > 400 {
				return "", errors.New("the query must be 1 to 400 characters")
			}
			limit := maxResults
			if args.MaxResults != nil {
				limit = min(max(*args.MaxResults, 1), maxResults)
			}
			// Read now, not when the turn was built: a turn can pause for
			// an approval for hours, and the key may have been removed.
			key, found, err := s.Keys.Key(ctx, userID, provider)
			if err != nil {
				return "", fmt.Errorf("the user's %s key could not be read; they can enter it again in Settings, Connectors", provider.label())
			}
			if !found {
				return "", fmt.Errorf("%s is not set up for the user any more; they can add a key in Settings, Connectors", provider.label())
			}
			results, err := s.search(ctx, provider, key, query, limit)
			if err != nil {
				return "", err
			}
			if len(results) == 0 {
				return fmt.Sprintf("%s found nothing for %q.", provider.label(), query), nil
			}
			return Render(results, call.Citations), nil
		},
	}
}

// Result is one page a search found.
type Result struct {
	Title   string
	URL     string
	Snippet string
	// Meta is the site, author and date when known, already joined.
	Meta string
}

// Render writes results as the model reads them, numbering each page in the
// thread's registry by its address.
func Render(results []Result, registry *citation.Registry) string {
	var b strings.Builder
	for i, r := range results {
		if i > 0 {
			b.WriteString("\n\n")
		}
		n := registry.Number(citation.Source{Kind: cite.Web, Ref: r.URL})
		b.WriteString("[" + strconv.Itoa(n) + "] ")
		b.WriteString(oneLine(r.Title))
		b.WriteString("\n" + r.URL)
		if r.Meta != "" {
			b.WriteString("\n" + oneLine(r.Meta))
		}
		if r.Snippet != "" {
			b.WriteString("\n" + oneLine(r.Snippet))
		}
	}
	return b.String()
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func (s Search) endpoint(p Provider) string {
	if address, replaced := s.endpoints[p]; replaced {
		return address
	}
	if p == Exa {
		return exaEndpoint
	}
	return tavilyEndpoint
}

// search sends one request. There is no retry: a search the provider
// refused is reported to the model, which can try again or say so, and a
// retry loop here would spend the account's quota without anyone deciding
// to.
func (s Search) search(ctx context.Context, provider Provider, key Key, query string, limit int) ([]Result, error) {
	var payload any
	header := http.Header{"Content-Type": {"application/json"}}
	switch provider {
	case Exa:
		header.Set("x-api-key", key.Value)
		payload = map[string]any{
			"query": query, "type": "auto", "numResults": limit,
			"contents": map[string]any{"highlights": map[string]any{"maxCharacters": 400, "query": query}},
		}
	case Tavily:
		header.Set("Authorization", "Bearer "+key.Value)
		payload = map[string]any{
			"query": query, "search_depth": "basic", "max_results": limit, "topic": "general",
			"include_answer": false, "include_raw_content": false, "include_images": false, "include_favicon": false,
		}
	default:
		return nil, fmt.Errorf("websearch: unknown provider %q", provider)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint(provider), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header = header
	response, err := s.HTTP.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// The cause can carry the address with a key in its query; the
		// model and the page get a sentence.
		return nil, &refusal{fmt.Sprintf("%s could not be reached just now", provider.label()), ErrUnavailable}
	}
	defer response.Body.Close()
	// Whose key it is decides who can fix a refusal: the person, in their
	// Connectors settings, or whoever runs the deployment. Either way the
	// call ends here; it is not tried on the other key.
	whose, fix := "this server's", "the deployment's settings need fixing, or the user can add their own key in Settings, Connectors"
	if key.Own {
		whose, fix = "the user's own", "they can replace it in Settings, Connectors"
	}
	switch status := response.StatusCode; {
	case status == http.StatusOK:
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return nil, &refusal{fmt.Sprintf("%s rejected %s key: %s", provider.label(), whose, fix), ErrKeyRejected}
	case status == http.StatusPaymentRequired || status == http.StatusTooManyRequests || status == 432 || status == 433:
		return nil, &refusal{fmt.Sprintf("%s %s account is out of quota or rate limited", strings.ToUpper(whose[:1])+whose[1:], provider.label()), ErrQuota}
	default:
		return nil, &refusal{fmt.Sprintf("%s is busy just now (status %d)", provider.label(), status), ErrUnavailable}
	}
	// A search answer is a few kilobytes; a megabyte is a wrong answer.
	raw, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, &refusal{fmt.Sprintf("%s's answer could not be read", provider.label()), ErrUnavailable}
	}
	return parse(provider, raw, limit)
}

// verifyQuery is the search a key is checked with. Neither provider has a
// documented endpoint that checks a key without searching, so the check is
// the smallest search there is (one result, no page contents): the very
// request the tools make, so a key that passes is a key the tools can use.
const verifyQuery = "soloclef connection check"

// Verify asks the provider whether key is a key it accepts, before it is
// saved. nil is yes; otherwise the error wraps ErrKeyRejected, ErrQuota or
// ErrUnavailable, and its sentence never contains the key.
func (s Search) Verify(ctx context.Context, provider Provider, key string) error {
	if provider != Exa && provider != Tavily {
		return fmt.Errorf("websearch: unknown provider %q", provider)
	}
	_, err := s.search(ctx, provider, Key{Value: key, Own: true}, verifyQuery, 1)
	return err
}

// Label is the provider's name as a person reads it.
func (p Provider) Label() string { return p.label() }

func parse(provider Provider, raw []byte, limit int) ([]Result, error) {
	var answer struct {
		Results []struct {
			URL   string `json:"url"`
			Title string `json:"title"`
			// Exa
			Highlights    []string `json:"highlights"`
			Summary       string   `json:"summary"`
			Text          string   `json:"text"`
			Author        string   `json:"author"`
			PublishedDate string   `json:"publishedDate"`
			// Tavily
			Content     string `json:"content"`
			PublishedOn string `json:"published_date"`
		} `json:"results"`
	}
	if err := json.Unmarshal(raw, &answer); err != nil {
		return nil, &refusal{fmt.Sprintf("%s's answer is not readable", provider.label()), ErrUnavailable}
	}
	out := make([]Result, 0, min(limit, len(answer.Results)))
	for _, r := range answer.Results {
		if len(out) == limit {
			break
		}
		parsed, err := url.Parse(r.URL)
		// Only a web address can be cited and opened; anything else a
		// provider returns is dropped.
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
			continue
		}
		snippet := strings.Join(r.Highlights, " ")
		for _, alternative := range []string{r.Summary, r.Text, r.Content} {
			if snippet == "" {
				snippet = alternative
			}
		}
		date := r.PublishedDate
		if date == "" {
			date = r.PublishedOn
		}
		if len(date) > 10 {
			date = date[:10]
		}
		var meta []string
		for _, part := range []string{strings.TrimPrefix(parsed.Hostname(), "www."), r.Author, date} {
			if part = strings.TrimSpace(part); part != "" {
				meta = append(meta, part)
			}
		}
		title := strings.TrimSpace(r.Title)
		if title == "" {
			title = r.URL
		}
		out = append(out, Result{Title: title, URL: r.URL, Snippet: clip(snippet, 600), Meta: strings.Join(meta, " · ")})
	}
	return out, nil
}

// clip cuts s to at most n runes, on a rune boundary.
func clip(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "…"
}
