// Package settings resolves a server process's configuration from the
// environment, once.
//
// Secrets never live in code or in a client's configuration file: the client
// passes a key as an environment variable when it launches a stdio server, and
// a remote caller sends its own per request.
package settings

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
)

// The environment variables, one name each and no aliases. They share the
// SOLOCLEF_MCP_ prefix so an agent's configuration says plainly which server
// they are for.
const (
	APIKeyVariable    = "SOLOCLEF_MCP_API_KEY"
	BaseURLVariable   = "SOLOCLEF_MCP_BASE_URL"
	APIPrefixVariable = "SOLOCLEF_MCP_API_PREFIX"
	TimeoutVariable   = "SOLOCLEF_MCP_TIMEOUT_SECONDS"
	TransportVariable = "SOLOCLEF_MCP_TRANSPORT"
	HostVariable      = "SOLOCLEF_MCP_HOST"
	PortVariable      = "SOLOCLEF_MCP_PORT"
)

// The defaults for a setting left unset. Every setting has one because a
// stdio launch from an agent's configuration usually sets nothing but the key
// (and the address of the deployment). A setting that is set but unreadable is
// an error, never the default: a typo must stop the server, not quietly run it
// with a timeout or port nobody chose.
const (
	DefaultBaseURL        = "http://localhost:8000"
	DefaultAPIPrefix      = "/api/v1"
	DefaultTimeoutSeconds = 180.0
	DefaultTransport      = TransportStdio
	DefaultHTTPHost       = "127.0.0.1"
	DefaultHTTPPort       = 8080
)

// The transports the server speaks.
const (
	TransportStdio = "stdio"
	TransportHTTP  = "streamable-http"
)

// Settings is the resolved configuration for a server process.
type Settings struct {
	BaseURL string
	// APIKey is optional: a remote caller passes its own key per request, and
	// only stdio, which has no header, needs one here.
	APIKey         string
	APIPrefix      string
	TimeoutSeconds float64
	// Transport is TransportStdio or TransportHTTP.
	Transport string
	Host      string
	Port      int
}

// APIBase is where every REST call is addressed.
func (s Settings) APIBase() string { return s.BaseURL + s.APIPrefix }

// FromEnvironment reads the server's variables. A variable that is set but not
// a valid value is an error naming it, so the process stops at start rather
// than serving with a value it guessed.
func FromEnvironment() (Settings, error) {
	timeout, timeoutErr := seconds(TimeoutVariable, DefaultTimeoutSeconds)
	port, portErr := port(PortVariable, DefaultHTTPPort)
	transport, transportErr := transport(TransportVariable, DefaultTransport)
	for _, err := range []error{timeoutErr, portErr, transportErr} {
		if err != nil {
			return Settings{}, err
		}
	}
	return Settings{
		APIKey:         trimmed(APIKeyVariable),
		BaseURL:        strings.TrimRight(withDefault(BaseURLVariable, DefaultBaseURL), "/"),
		APIPrefix:      "/" + strings.Trim(withDefault(APIPrefixVariable, DefaultAPIPrefix), "/"),
		TimeoutSeconds: timeout,
		Transport:      transport,
		Host:           withDefault(HostVariable, DefaultHTTPHost),
		Port:           port,
	}, nil
}

func trimmed(name string) string { return strings.TrimSpace(os.Getenv(name)) }

func withDefault(name, fallback string) string {
	if value := trimmed(name); value != "" {
		return value
	}
	return fallback
}

// seconds reads a positive, finite number of seconds. Zero or less would make
// every request fail at once, which no one sets on purpose.
func seconds(name string, unset float64) (float64, error) {
	raw := trimmed(name)
	if raw == "" {
		return unset, nil
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || value <= 0 || math.IsInf(value, 0) || math.IsNaN(value) {
		return 0, fmt.Errorf("%s is %q: it must be a number of seconds greater than zero", name, raw)
	}
	return value, nil
}

// port reads a TCP port, 1 to 65535.
func port(name string, unset int) (int, error) {
	raw := trimmed(name)
	if raw == "" {
		return unset, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 || value > 65535 {
		return 0, fmt.Errorf("%s is %q: it must be a port number from 1 to 65535", name, raw)
	}
	return value, nil
}

// transport reads one of the two transports, each by its one name.
func transport(name, unset string) (string, error) {
	switch raw := trimmed(name); raw {
	case "":
		return unset, nil
	case TransportStdio, TransportHTTP:
		return raw, nil
	default:
		return "", fmt.Errorf("%s is %q: it must be %s or %s", name, raw, TransportStdio, TransportHTTP)
	}
}
