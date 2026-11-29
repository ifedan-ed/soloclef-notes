package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/keyscope"
)

// withinKeyScope lists only the tools the caller's key may call and refuses
// a call to any other, as an errored result the model can read and move on
// from. It is the outermost middleware, so the list it filters is already in
// registration order and a refused call reaches nothing.
//
// The API is still the judge: every call it lets through here carries the
// key, and the API refuses one outside the scope whatever this says. This
// spares a model offered a tool it can never use.
func withinKeyScope(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
		scope, bound := keyscope.From(ctx)
		if !bound {
			return next(ctx, method, request)
		}
		if call, isCall := request.(*mcp.CallToolRequest); isCall && !scope.Allows(call.Params.Name) {
			return &mcp.CallToolResult{
				IsError: true,
				Content: []mcp.Content{&mcp.TextContent{Text: keyscope.Refusal}},
			}, nil
		}
		result, err := next(ctx, method, request)
		listed, isList := result.(*mcp.ListToolsResult)
		if err != nil || !isList {
			return result, err
		}
		kept := make([]*mcp.Tool, 0, len(listed.Tools))
		for _, tool := range listed.Tools {
			if scope.Allows(tool.Name) {
				kept = append(kept, tool)
			}
		}
		listed.Tools = kept
		return listed, nil
	}
}
