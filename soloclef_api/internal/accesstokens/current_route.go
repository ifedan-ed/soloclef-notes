package accesstokens

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/apikeyscopes"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/humawriter"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestcontext"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/wirejson"
)

// CurrentPath is the key describing itself: what the MCP server asks at
// connect time, to offer a client only the tools the key may call. A
// session asking is answered as all access, which is what it has.
const CurrentPath = apikeyscopes.CurrentPath

func (r Routes) registerCurrent(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "read-current-personal-access-token",
		Method:      http.MethodGet,
		Path:        CurrentPath,
		Summary:     "The API key this request presents, and what it may do",
		Tags:        []string{"pats"},
	}, func(ctx context.Context, _ *struct{}) (*huma.StreamResponse, error) {
		return &huma.StreamResponse{Body: r.serveCurrent}, nil
	})
}

func (r Routes) serveCurrent(ctx huma.Context) {
	response := humawriter.New(ctx)
	requestID := requestcontext.ID(ctx.Context())

	caller, ok := r.caller(ctx, response, requestID)
	if !ok {
		return
	}
	if !caller.IsGated() {
		// A signed-in session is its person, with everything the person
		// may do: all access, and no key to name.
		entry := wirejson.NewObject()
		entry.Set("id", nil)
		entry.Set("label", nil)
		entry.Set("expires_at", nil)
		setScope(entry, apikeyscopes.Scope{Access: apikeyscopes.AccessAll})
		r.send(ctx, response, requestID, entry)
		return
	}
	// Read again rather than taken from the gate's row, so the answer is
	// the key's label and expiry too; the scope is the same row's.
	row, err := New(r.Pool).CurrentToken(ctx.Context(), CurrentTokenParams{ID: caller.KeyID, UserID: caller.UserID})
	if errors.Is(err, pgx.ErrNoRows) {
		// Revoked between the gate's read and this one.
		r.Errors.Write(response, http.StatusUnauthorized, "Unauthorized", requestID)
		return
	}
	if err != nil {
		r.fail(ctx, response, requestID, "could not read the key", err)
		return
	}
	entry := wirejson.NewObject()
	entry.Set("id", row.ID)
	entry.Set("label", row.Label)
	entry.Set("expires_at", momentOrNil(row.ExpiresAt))
	setScope(entry, apikeyscopes.FromStored(row.Access, row.Tools))
	r.send(ctx, response, requestID, entry)
}

func (r Routes) send(ctx huma.Context, response http.ResponseWriter, requestID string, entry *wirejson.Object) {
	body, err := wirejson.Marshal(entry)
	if err != nil {
		r.fail(ctx, response, requestID, "could not render the key", err)
		return
	}
	wirejson.Send(response, http.StatusOK, body)
}
