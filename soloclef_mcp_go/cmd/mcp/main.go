// Command mcp runs the Soloclef Notes MCP server.
//
// Two transports share one build. Over stdio, a client launches one process per
// user and the key comes from the environment, so it is required there. Over
// streamable HTTP, one process serves many users, each passing its own key per
// request, which the transport's identity middleware checks with the API before
// it answers anything.
//
// For stdio, stdout is the protocol channel, so every log line goes to stderr.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/httptransport"
	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/keycheck"
	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/mcpserver"
	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/settings"
	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/toolmanifest"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(arguments []string) error {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))

	if len(arguments) > 0 {
		switch arguments[0] {
		case "dump-tools":
			return dumpTools()
		case "selfcheck":
			return selfcheck()
		default:
			return fmt.Errorf("unknown command %q; use dump-tools or selfcheck", arguments[0])
		}
	}

	configuration, err := settings.FromEnvironment()
	if err != nil {
		return err
	}
	server, _, err := mcpserver.Build(configuration)
	if err != nil {
		return err
	}

	// settings has already refused any other transport.
	if configuration.Transport == settings.TransportHTTP {
		return serveHTTP(server, configuration)
	}
	if configuration.APIKey == "" {
		return fmt.Errorf(
			"%s is required for stdio transport. Create an API key in Soloclef "+
				"Notes (Settings -> API) and pass it via the %s environment variable.",
			settings.APIKeyVariable, settings.APIKeyVariable)
	}
	return server.Run(context.Background(), &mcp.StdioTransport{})
}

// keyCheckTimeout bounds the API's answer to whether a key works.
const keyCheckTimeout = 10 * time.Second

func serveHTTP(server *mcp.Server, configuration settings.Settings) error {
	address := net.JoinHostPort(configuration.Host, fmt.Sprintf("%d", configuration.Port))
	// A key check is one small read; it gets its own short bound rather than
	// the tool calls' long one, so a slow API refuses a connect in seconds
	// instead of holding an agent's initialize for minutes.
	keys := keycheck.New(configuration.APIBase(), keyCheckTimeout, time.Now)
	slog.Info("serving MCP over streamable HTTP", "address", address)
	return http.ListenAndServe(address, httptransport.Build(server, keys))
}

func dumpTools() error {
	tools, err := toolmanifest.Collect()
	if err != nil {
		return err
	}
	dumped, err := toolmanifest.Dump(tools)
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(dumped)
	return err
}

func selfcheck() error {
	tools, err := toolmanifest.Collect()
	if err != nil {
		return err
	}
	problems := toolmanifest.Problems(tools)
	for _, problem := range problems {
		fmt.Fprintln(os.Stderr, problem)
	}
	if len(problems) > 0 {
		return fmt.Errorf("%d problem(s) in the tool manifest", len(problems))
	}
	fmt.Printf("%d tools registered, manifest healthy\n", len(tools))
	return nil
}
