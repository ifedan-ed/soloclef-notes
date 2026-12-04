package appupdates

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/errorenvelope"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/humawriter"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/requestcontext"
)

// Served is the two routes as "METHOD /path" pairs (cmd/api's
// servedRoutes).
func Served() []string {
	return []string{http.MethodGet + " " + ManifestPath, http.MethodGet + " " + AssetPrefix + "{hash}"}
}

// Public is the same two, mounted outside the credential gate: an app asks
// for updates before anyone signs in (and whoever signs out keeps getting
// them), and what it gets is signed, so nothing between the server and the
// phone can change it unnoticed. The bundle is the app's own code, which is
// public anyway.
func Public() []string { return Served() }

// Routes answers phones.
type Routes struct {
	Store  *Store
	Errors errorenvelope.Writer
	Logger *slog.Logger
}

// Register mounts both routes. They are streaming operations: the answers
// are a multipart body and stored files, written through humawriter so
// that a refusal is the API's own error envelope like every other route's.
func (routes Routes) Register(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "app-update-manifest", Method: http.MethodGet, Path: ManifestPath,
		Summary: "The phone app's newest over-the-air update", Tags: []string{"app updates"},
		Description: "The Expo Updates protocol, version 1: the request names its platform, runtime and channel in the\n" +
			"expo-platform, expo-runtime-version and expo-channel-name headers and gets the newest signed manifest or\n" +
			"directive published for exactly those, or 204 when there is nothing new. No sign-in.",
	}, func(_ context.Context, _ *struct{}) (*huma.StreamResponse, error) {
		return &huma.StreamResponse{Body: func(ctx huma.Context) {
			routes.manifest(ctx.Context(), humawriter.New(ctx), ctx.Header)
		}}, nil
	})

	type assetInput struct {
		Hash string `path:"hash" doc:"The file's SHA-256 in base64url, as the manifest names it"`
	}
	huma.Register(api, huma.Operation{
		OperationID: "app-update-asset", Method: http.MethodGet, Path: AssetPrefix + "{hash}",
		Summary: "One file of an over-the-air update", Tags: []string{"app updates"},
		Description: "The file whose hash is in the path, Brotli- or gzip-encoded as Accept-Encoding allows, cached for a year\n" +
			"(the address is the content's hash). No sign-in.",
	}, func(_ context.Context, input *assetInput) (*huma.StreamResponse, error) {
		hash := input.Hash
		return &huma.StreamResponse{Body: func(ctx huma.Context) {
			routes.asset(ctx.Context(), humawriter.New(ctx), hash, ctx.Header("Accept-Encoding"))
		}}, nil
	})
}

// refuse answers with the API's error envelope. Only a person debugging a
// build ever reads one: expo-updates logs the status and keeps the update
// it has.
func (routes Routes) refuse(ctx context.Context, w http.ResponseWriter, status int, message string) {
	routes.Errors.Write(w, status, message, requestcontext.ID(ctx))
}
