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
	"git.danvics.com/danvics/soloclef/soloclef_assistant/keychoice"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/pagereader/browserbase"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/websearch"
	"git.danvics.com/danvics/soloclef/soloclef_connectors/mcpserver"
	"git.danvics.com/danvics/soloclef/soloclef_connectors/sealedsecret"
)

// Routes serves the four routes. All fields are required.
type Routes struct {
	Rows     Rows
	Verifier Verifier
	// Browser checks a Browserbase account before it is saved.
	Browser BrowserVerifier
	// ServerKeys says which providers (exa, tavily, browserbase) the
	// deployment has a key of its own for: every provider is named, true
	// or false. It is never the key: these routes have no use for it.
	ServerKeys map[string]bool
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
		if _, said := r.ServerKeys[provider]; !said {
			return errors.New("websearchconnect: whether the server has a key for " + provider + " is not said")
		}
	}
	if len(r.ServerKeys) != len(allProviders) {
		return errors.New("websearchconnect: ServerKeys names a provider that is not one")
	}
	return nil
}

// What the routes say.
const (
	sessionRequired  = "This action requires an interactive session"
	unknownProvider  = "The providers are exa, tavily and browserbase"
	noServerKey      = "This server has no key for this service"
	noOwnKey         = "Add your own key first"
	usesRequired     = "Choose server or own"
	projectRequired  = "Enter the Browserbase project id"
	projectMalformed = "A project id is one line of letters, digits and dashes"
	notConnected     = "You have no key of your own for this service"
	keyRequired      = "Enter the API key"
	keyMalformed     = "An API key is one line of letters, digits and punctuation, without spaces"
)

// mostKeyBytes is the longest key accepted: far beyond either provider's.
const mostKeyBytes = 512

// Register adds the four operations.
func (r Routes) Register(api huma.API) {
	stream := func(serve func(huma.Context)) *huma.StreamResponse { return &huma.StreamResponse{Body: serve} }
	type named struct {
		Provider string `path:"provider" doc:"exa, tavily or browserbase"`
	}
	huma.Register(api, huma.Operation{
		OperationID: "web-search-connections", Method: http.MethodGet, Path: ListPath,
		Summary:     "The account's keys for Exa, Tavily and Browserbase",
		Description: "Each provider: whether the server has a key, the account's own key's mask if it added one, and which of the two its calls use. Never a key.",
		Tags:        []string{"connectors"},
	}, func(context.Context, *struct{}) (*huma.StreamResponse, error) { return stream(r.list), nil })
	huma.Register(api, huma.Operation{
		OperationID: "connect-web-search", Method: http.MethodPut, Path: ProviderPath,
		Summary:     "Add your own Exa, Tavily or Browserbase key",
		Description: "Checks the key (and Browserbase's project) with the provider, then stores it sealed and chooses it. A session only.",
		Tags:        []string{"connectors"},
	}, func(context.Context, *named) (*huma.StreamResponse, error) { return stream(r.connect), nil })
	huma.Register(api, huma.Operation{
		OperationID: "disconnect-web-search", Method: http.MethodDelete, Path: ProviderPath,
		Summary:     "Remove your own Exa, Tavily or Browserbase key",
		Description: "Removes the account's own key and its choice. A session only.", Tags: []string{"connectors"},
	}, func(context.Context, *named) (*huma.StreamResponse, error) { return stream(r.disconnect), nil })
	huma.Register(api, huma.Operation{
		OperationID: "choose-web-search-key", Method: http.MethodPut, Path: UsesPath,
		Summary:     "Choose which key Exa, Tavily or Browserbase uses",
		Description: `Body {"uses": "server" | "own"}: the server's key, where it has one, or the account's own, once added. A session only.`,
		Tags:        []string{"connectors"},
	}, func(context.Context, *named) (*huma.StreamResponse, error) { return stream(r.choose), nil })
}

// allProviders are the three, in the order the screen lists them.
var allProviders = []string{string(websearch.Exa), string(websearch.Tavily), Browserbase}

// shown is one provider as the screen reads it. ServerKey says only that
// the deployment has a key: nothing of it is ever shown. OwnKey is the
// account's own key, or null. Uses is the key the account's calls use now
// (keychoice.Decide, the rule the tools follow), or null when there is
// none: the provider is not set up for the account.
type shown struct {
	Provider  string  `json:"provider"`
	ServerKey bool    `json:"server_key"`
	OwnKey    *ownKey `json:"own_key"`
	Uses      *string `json:"uses"`
}

// ownKey is the account's own key as the screen shows it: its mask, and
// Browserbase's project, which is an id and not a secret.
type ownKey struct {
	KeyMask   string  `json:"key_mask"`
	ProjectID *string `json:"project_id"`
	AddedAt   string  `json:"added_at"`
}

func shownOf(provider string, serverKey bool, stored *Connected) shown {
	answer := shown{Provider: provider, ServerKey: serverKey}
	var choice *keychoice.Uses
	if stored != nil {
		answer.OwnKey = &ownKey{KeyMask: stored.KeyMask, AddedAt: stored.ConnectedAt.UTC().Format(time.RFC3339)}
		if stored.ProjectID != "" {
			answer.OwnKey.ProjectID = &stored.ProjectID
		}
		choice = &stored.Uses
	}
	if uses, ok := keychoice.Decide(serverKey, choice); ok {
		value := string(uses)
		answer.Uses = &value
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

// known answers a path that names no provider, and reports whether the
// request may go on.
func (r Routes) known(c call, name string) (string, bool) {
	provider, known := providerNamed(name)
	if !known {
		r.Errors.Write(c.response, http.StatusNotFound, unknownProvider, c.requestID)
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
		var held *Connected
		for index := range stored {
			if stored[index].Provider == provider {
				held = &stored[index]
			}
		}
		answer.Providers = append(answer.Providers, shownOf(provider, r.ServerKeys[provider], held))
	}
	r.send(c, http.StatusOK, answer)
}

func (r Routes) connect(ctx huma.Context) {
	c, ok := r.begin(ctx, true)
	if !ok {
		return
	}
	provider, ok := r.known(c, ctx.Param("provider"))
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
	r.Logger.LogAttrs(ctx.Context(), slog.LevelInfo, "an own web search key was added",
		slog.String("user_id", c.caller.UserID), slog.String("provider", provider))
	r.send(c, http.StatusOK, shownOf(provider, r.ServerKeys[provider], &stored))
}

func (r Routes) disconnect(ctx huma.Context) {
	c, ok := r.begin(ctx, true)
	if !ok {
		return
	}
	provider, ok := r.known(c, ctx.Param("provider"))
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

// choose sets which key the account's calls use. A key that is not there
// cannot be chosen: the server's where the deployment has none, the
// account's own before it is added. Choosing the server's key with no key
// of its own stores nothing, since the server's is then the only one, and
// answers the provider as it stands.
func (r Routes) choose(ctx huma.Context) {
	c, ok := r.begin(ctx, true)
	if !ok {
		return
	}
	provider, ok := r.known(c, ctx.Param("provider"))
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
	asked := ""
	if body != nil {
		asked, _ = body.GetOrNil("uses").(string)
	}
	uses, err := keychoice.Parse(asked)
	if err != nil {
		r.Errors.WriteValidation(c.response, c.requestID, []errorenvelope.Failure{
			{Location: []string{requestbody.BodyRoot, "uses"}, Message: usesRequired}})
		return
	}
	serverKey := r.ServerKeys[provider]
	if uses == keychoice.Server && !serverKey {
		r.Errors.Write(c.response, http.StatusConflict, noServerKey, c.requestID)
		return
	}
	chosen, found, err := r.Rows.Choose(ctx.Context(), c.caller.UserID, provider, uses)
	switch {
	case err != nil:
		r.failed(c, "could not store the choice", err)
		return
	case !found && uses == keychoice.Own:
		r.Errors.Write(c.response, http.StatusConflict, noOwnKey, c.requestID)
		return
	case !found:
		r.send(c, http.StatusOK, shownOf(provider, serverKey, nil))
		return
	}
	r.Logger.LogAttrs(ctx.Context(), slog.LevelInfo, "a web search key was chosen",
		slog.String("user_id", c.caller.UserID), slog.String("provider", provider), slog.String("uses", string(uses)))
	r.send(c, http.StatusOK, shownOf(provider, serverKey, &chosen))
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
