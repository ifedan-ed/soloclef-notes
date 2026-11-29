package modelchoices

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/errorenvelope"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestbody"
)

// RolesRoute serves the model that looks at pictures, as the settings
// screen shows it:
//
//	GET  -> {"vision": {selected, model, available, default, models}}
//	PUT  {"vision": "<name>" | null}
//
// A body that names nothing, or names anything but vision, is refused,
// because a write that changes nothing is a mistake nobody noticed (there
// is no image model: pictures are drawn by code).
type RolesRoute struct {
	Choices Choices
	Errors  errorenvelope.Writer
	Logger  *slog.Logger
}

// Register adds the two operations.
func (r RolesRoute) Register(api huma.API) {
	for _, operation := range []struct {
		id, method, summary string
		serve               func(huma.Context)
	}{
		{"read-model-roles", http.MethodGet, "The caller's vision model", r.read},
		{"choose-model-roles", http.MethodPut, "Choose the caller's vision model", r.choose},
	} {
		serve := operation.serve
		huma.Register(api, huma.Operation{
			OperationID: operation.id, Method: operation.method, Path: RolesPath,
			Summary: operation.summary, Tags: []string{"model choices"},
		}, func(context.Context, *struct{}) (*huma.StreamResponse, error) {
			return &huma.StreamResponse{Body: serve}, nil
		})
	}
}

func (r RolesRoute) read(ctx huma.Context) {
	request := begin(ctx, r.Errors, r.Logger, "an account's model roles could not be read")
	caller, ok := request.caller(false)
	if !ok {
		return
	}
	r.answer(request, caller.UserID)
}

func (r RolesRoute) answer(request request, userID string) {
	looked, err := r.Choices.Look(request.ctx.Context(), userID, Vision)
	if err != nil {
		request.refuse("could not read the models", err)
		return
	}
	request.send(map[string]answer{"vision": answerOf(looked[Vision])})
}

func (r RolesRoute) choose(ctx huma.Context) {
	request := begin(ctx, r.Errors, r.Logger, "an account's model roles could not be chosen")
	caller, ok := request.caller(true)
	if !ok {
		return
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(requestbody.Buffered(ctx.Context()), &body); err != nil {
		request.invalid("vision", "The body must be a JSON object naming vision")
		return
	}
	for key := range body {
		if key != "vision" {
			request.invalid(key, "Only vision can be chosen here")
			return
		}
	}
	raw, present := body["vision"]
	if !present {
		request.invalid("vision", "Name vision: a model's name, or null for the default")
		return
	}
	// The name is held to its list before anything is stored.
	looked, err := r.Choices.Look(ctx.Context(), caller.UserID, Vision)
	if err != nil {
		request.refuse("could not read the proxy's lists", err)
		return
	}
	name, cleared, readable := readName(raw)
	if !readable {
		request.invalid("vision", "vision must be a model's name, or null for the default")
		return
	}
	if !cleared && !slices.Contains(looked[Vision].Models, name) {
		request.invalid("vision", "The model "+name+" is not offered for this. Choose one from the list.")
		return
	}
	if !store(request, r.Choices, caller.UserID, Vision, "vision", raw) {
		return
	}
	r.answer(request, caller.UserID)
}
