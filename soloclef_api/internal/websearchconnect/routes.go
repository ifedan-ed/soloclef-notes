package websearchconnect

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/danielgtaylor/huma/v2"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/errorenvelope"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/humawriter"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/principal"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestbody"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestcontext"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/keymode"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/pagereader/browserbase"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/websearch"
	"git.danvics.com/danvics/soloclef/soloclef_connectors/mcpserver"
	"git.danvics.com/danvics/soloclef/soloclef_connectors/sealedsecret"
)

// Routes serves the three routes. All fields are required.
type Routes struct {
	Rows     Rows
	Verifier Verifier
	// Browser checks a Browserbase account before it is saved.
	Browser BrowserVerifier
	// Modes is each provider's key mode (exa, tavily, browserbase), as the
	// deployment set it; Browserbase alone may be off, and is then not
	// listed at all.
	Modes map[string]keymode.Mode
	// Seal seals a key before it is stored: sealedsecret under the web
	// search purpose, the one the chat's tools open it with.
	Seal   sealedsecret.Seal
	Errors errorenvelope.Writer
	Logger *slog.Logger
}

// Check reports what is missing. Called once at start-up.
func (r Routes) Check() error {
	if r.Rows == nil || r.Verifier == nil || r.Browser == nil || !r.Seal.Ready() || r.Logger == nil {
		return errors.New("websearchconnect: the rows, the verifiers, the seal and the logger are all required")
	}
	for _, provider := range allProviders {
		mode, set := r.Modes[provider]
		switch {
		case !set:
			return errors.New("websearchconnect: no key mode for " + provider)
		case mode == keymode.Off && provider != Browserbase:
			return errors.New("websearchconnect: only Browserbase may be off")
		case mode != keymode.Server && mode != keymode.User && mode != keymode.Off:
			return errors.New("websearchconnect: " + provider + "'s key mode is not one of server, user, off")
		}
	}
	return nil
}

// What the routes say.
const (
	sessionRequired  = "This action requires an interactive session"
	unknownProvider  = "The providers are exa, tavily and browserbase"
	serverProvided   = "This server provides its own key for this service; it cannot be changed here"
	projectRequired  = "Enter the Browserbase project id"
	projectMalformed = "A project id is one line of letters, digits and dashes"
	notConnected     = "This provider is not connected"
	keyRequired      = "Enter the API key"
	keyMalformed     = "An API key is one line of letters, digits and punctuation, without spaces"
)

// mostKeyBytes is the longest key accepted: far beyond either provider's.
const mostKeyBytes = 512

// Register adds the three operations.
func (r Routes) Register(api huma.API) {
	stream := func(serve func(huma.Context)) *huma.StreamResponse { return &huma.StreamResponse{Body: serve} }
	type named struct {
		Provider string `path:"provider" doc:"exa, tavily or browserbase"`
	}
	huma.Register(api, huma.Operation{
		OperationID: "web-search-connections", Method: http.MethodGet, Path: ListPath,
		Summary:     "The account's web search connections",
		Description: "Exa, Tavily and Browserbase, each with the deployment's key mode and, in user mode, connected or not with the stored key's mask. Never a key.",
		Tags:        []string{"connectors"},
	}, func(context.Context, *struct{}) (*huma.StreamResponse, error) { return stream(r.list), nil })
	huma.Register(api, huma.Operation{
		OperationID: "connect-web-search", Method: http.MethodPut, Path: ProviderPath,
		Summary:     "Connect Exa, Tavily or Browserbase",
		Description: "Checks the key (and Browserbase's project) with the provider, then stores it sealed. User mode and a session only.",
		Tags:        []string{"connectors"},
	}, func(context.Context, *named) (*huma.StreamResponse, error) { return stream(r.connect), nil })
	huma.Register(api, huma.Operation{
		OperationID: "disconnect-web-search", Method: http.MethodDelete, Path: ProviderPath,
		Summary:     "Disconnect Exa, Tavily or Browserbase",
		Description: "Removes the stored key. User mode and a session only.", Tags: []string{"connectors"},
	}, func(context.Context, *named) (*huma.StreamResponse, error) { return stream(r.disconnect), nil })
}

// allProviders are the three, in the order the screen lists them.
var allProviders = []string{string(websearch.Exa), string(websearch.Tavily), Browserbase}

// shown is one provider as the screen reads it. Mode is the deployment's:
// "server" is connected for everyone, with nothing of the key shown;
// "user" is this account's own connection, or none.
type shown struct {
	Provider    string  `json:"provider"`
	Mode        string  `json:"mode"`
	Connected   bool    `json:"connected"`
	KeyMask     *string `json:"key_mask"`
	ProjectID   *string `json:"project_id"`
	ConnectedAt *string `json:"connected_at"`
}

func shownOf(provider string, mode keymode.Mode, connected *Connected) shown {
	answer := shown{Provider: provider, Mode: string(mode)}
	switch {
	case mode == keymode.Server:
		// Everyone's, and nobody's to see: no mask, no project, no date.
		answer.Connected = true
	case connected != nil:
		at := connected.ConnectedAt.UTC().Format(time.RFC3339)
		answer.Connected, answer.KeyMask, answer.ConnectedAt = true, &connected.KeyMask, &at
		if connected.ProjectID != "" {
			answer.ProjectID = &connected.ProjectID
		}
	}
	return answer
}

// providerNamed is the provider a path names, or false.
func providerNamed(name string) (string, bool) {
	for _, provider := range allProviders {
		if provider == name {
			return provider, true
		}
	}
	return "", false
}

// userMode answers a change to a provider that is not the account's to
// change (server mode, or Browserbase off), and reports whether it may go
// on. Unknown providers are 404, as before.
func (r Routes) userMode(c call, name string) (string, bool) {
	provider, known := providerNamed(name)
	mode := r.Modes[provider]
	switch {
	case !known || mode == keymode.Off:
		r.Errors.Write(c.response, http.StatusNotFound, unknownProvider, c.requestID)
		return "", false
	case mode == keymode.Server:
		r.Errors.Write(c.response, http.StatusConflict, serverProvided, c.requestID)
		return "", false
	}
	return provider, true
}

// call is one request's common parts.
type call struct {
	ctx       huma.Context
	response  http.ResponseWriter
	requestID string
	caller    principal.Principal
}

// begin answers a request with no caller and, where person is true, one
// that is not a person in a session. ok is false when it has answered.
func (r Routes) begin(ctx huma.Context, person bool) (call, bool) {
	c := call{ctx: ctx, response: humawriter.New(ctx), requestID: requestcontext.ID(ctx.Context())}
	caller, authenticated := principal.FromContext(ctx.Context())
	if !authenticated {
		r.failed(c, "the route ran without an authenticated caller", nil)
		return c, false
	}
	if person && !caller.IsSession() {
		r.Errors.Write(c.response, http.StatusForbidden, sessionRequired, c.requestID)
		return c, false
	}
	c.caller = caller
	return c, true
}

func (r Routes) failed(c call, reason string, cause error) {
	attributes := []slog.Attr{slog.String("request_id", c.requestID), slog.String("reason", reason)}
	if cause != nil {
		attributes = append(attributes, slog.String("error", cause.Error()))
	}
	r.Logger.LogAttrs(c.ctx.Context(), slog.LevelError, "a web search connection route failed", attributes...)
	r.Errors.Write(c.response, http.StatusInternalServerError, errorenvelope.GenericServerMessage, c.requestID)
}

func (r Routes) send(c call, status int, body any) {
	rendered, err := json.Marshal(body)
	if err != nil {
		r.failed(c, "could not render the response", err)
		return
	}
	wirejson.Send(c.response, status, rendered)
}

func (r Routes) list(ctx huma.Context) {
	c, ok := r.begin(ctx, false)
	if !ok {
		return
	}
	stored, err := r.Rows.Connections(ctx.Context(), c.caller.UserID)
	if err != nil {
		r.failed(c, "could not read the account's web search connections", err)
		return
	}
	answer := struct {
		Providers []shown `json:"providers"`
	}{Providers: make([]shown, 0, len(allProviders))}
	for _, provider := range allProviders {
		mode := r.Modes[provider]
		if mode == keymode.Off {
			continue
		}
		var held *Connected
		// A key stored for a server-mode provider is not read: the mode
		// decides, and the server's key is the one in use.
		for index := range stored {
			if mode == keymode.User && stored[index].Provider == provider {
				held = &stored[index]
			}
		}
		answer.Providers = append(answer.Providers, shownOf(provider, mode, held))
	}
	r.send(c, http.StatusOK, answer)
}

func (r Routes) connect(ctx huma.Context) {
	c, ok := r.begin(ctx, true)
	if !ok {
		return
	}
	provider, ok := r.userMode(c, ctx.Param("provider"))
	if !ok {
		return
	}
	body, failure, err := requestbody.Decode(ctx.Header("Content-Type"), requestbody.Buffered(ctx.Context()))
	if err != nil {
		r.failed(c, "a body reached the route that was never buffered", err)
		return
	}
	if failure != nil {
		r.Errors.WriteValidation(c.response, c.requestID, []errorenvelope.Failure{*failure})
		return
	}
	field := func(name string) (string, bool) {
		if body == nil {
			return "", true
		}
		text, isText := body.GetOrNil(name).(string)
		if !isText && body.GetOrNil(name) != nil {
			r.Errors.WriteValidation(c.response, c.requestID, []errorenvelope.Failure{
				{Location: []string{requestbody.BodyRoot, name}, Message: requestbody.NotAString}})
			return "", false
		}
		return strings.TrimSpace(text), true
	}
	key, ok := field("api_key")
	if !ok {
		return
	}
	if refusal := keyRefusal(key); refusal != "" {
		r.Errors.Write(c.response, http.StatusUnprocessableEntity, refusal, c.requestID)
		return
	}
	project := ""
	if provider == Browserbase {
		if project, ok = field("project_id"); !ok {
			return
		}
		if refusal := projectRefusal(project); refusal != "" {
			r.Errors.Write(c.response, http.StatusUnprocessableEntity, refusal, c.requestID)
			return
		}
	}

	// Asked before anything is stored: a key the provider refuses is never
	// saved, so the chat is never offered a tool that cannot run.
	label := labelOf(provider)
	if provider == Browserbase {
		err = r.Browser.Verify(ctx.Context(), browserbase.Account{APIKey: key, ProjectID: project, Own: true})
	} else {
		err = r.Verifier.Verify(ctx.Context(), websearch.Provider(provider), key)
	}
	if err != nil {
		status, message := http.StatusBadGateway, label+" could not be reached. Try again."
		switch {
		case errors.Is(err, websearch.ErrKeyRejected), errors.Is(err, browserbase.ErrKeyRejected):
			status, message = http.StatusUnprocessableEntity, label+" rejected this key"
		case errors.Is(err, browserbase.ErrProjectUnknown):
			status, message = http.StatusUnprocessableEntity, "This Browserbase key has no project with that id"
		case errors.Is(err, websearch.ErrQuota):
			status, message = http.StatusUnprocessableEntity, "This "+label+" account is out of credit or rate limited"
		}
		r.Logger.LogAttrs(ctx.Context(), slog.LevelInfo, "a web search key was not connected",
			slog.String("request_id", c.requestID), slog.String("provider", provider), slog.String("reason", err.Error()))
		r.Errors.Write(c.response, status, message, c.requestID)
		return
	}
	// Bound to the owner's id in lower case, the one spelling every opener
	// uses, whatever case this request's token carried.
	sealed, err := r.Seal.Seal(strings.ToLower(c.caller.UserID), key)
	if err != nil {
		r.failed(c, "could not seal the key", err)
		return
	}
	stored, err := r.Rows.Connect(ctx.Context(), c.caller.UserID, provider, sealed, mcpserver.MaskOf(key), project)
	if err != nil {
		r.failed(c, "could not store the key", err)
		return
	}
	r.Logger.LogAttrs(ctx.Context(), slog.LevelInfo, "web search connected",
		slog.String("user_id", c.caller.UserID), slog.String("provider", provider))
	r.send(c, http.StatusOK, shownOf(provider, keymode.User, &stored))
}

func (r Routes) disconnect(ctx huma.Context) {
	c, ok := r.begin(ctx, true)
	if !ok {
		return
	}
	provider, ok := r.userMode(c, ctx.Param("provider"))
	if !ok {
		return
	}
	removed, err := r.Rows.Disconnect(ctx.Context(), c.caller.UserID, provider)
	if err != nil {
		r.failed(c, "could not remove the key", err)
		return
	}
	if !removed {
		r.Errors.Write(c.response, http.StatusNotFound, notConnected, c.requestID)
		return
	}
	wirejson.SendNoContent(c.response)
}

// keyRefusal is why a key is refused before the provider is asked, or "".
// A key is one token: a pasted space or line break is a paste gone wrong,
// and would only be refused by the provider in vaguer words.
func keyRefusal(key string) string {
	switch {
	case key == "":
		return keyRequired
	case len(key) > mostKeyBytes:
		return keyMalformed
	}
	for _, character := range key {
		if unicode.IsSpace(character) || unicode.IsControl(character) || character > unicode.MaxASCII {
			return keyMalformed
		}
	}
	return ""
}

// labelOf is a provider's name as people read it.
func labelOf(provider string) string {
	if provider == Browserbase {
		return "Browserbase"
	}
	return websearch.Provider(provider).Label()
}

// projectRefusal is why a Browserbase project id is refused before
// Browserbase is asked, or "". It goes into the API's path, so it is held
// to the shape Browserbase's ids have.
func projectRefusal(project string) string {
	if project == "" {
		return projectRequired
	}
	if len(project) > 100 {
		return projectMalformed
	}
	for _, character := range project {
		if !(character == '-' || character == '_' || unicode.IsDigit(character) ||
			character <= unicode.MaxASCII && unicode.IsLetter(character)) {
			return projectMalformed
		}
	}
	return ""
}
