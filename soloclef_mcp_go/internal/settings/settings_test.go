package settings_test

import (
	"strings"
	"testing"

	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/settings"
)

func resolve(t *testing.T) settings.Settings {
	t.Helper()
	resolved, err := settings.FromEnvironment()
	if err != nil {
		t.Fatalf("FromEnvironment: %v", err)
	}
	return resolved
}

// Every setting has a default, because a stdio launch from an agent's
// configuration usually sets nothing but the key.
func TestDefaultsWhenNothingIsSet(t *testing.T) {
	resolved := resolve(t)
	if resolved.BaseURL != settings.DefaultBaseURL {
		t.Errorf("base URL is %q", resolved.BaseURL)
	}
	if resolved.APIPrefix != settings.DefaultAPIPrefix {
		t.Errorf("API prefix is %q", resolved.APIPrefix)
	}
	if resolved.TimeoutSeconds != settings.DefaultTimeoutSeconds {
		t.Errorf("timeout is %v", resolved.TimeoutSeconds)
	}
	if resolved.Transport != settings.TransportStdio {
		t.Errorf("transport is %q", resolved.Transport)
	}
	if resolved.Host != settings.DefaultHTTPHost || resolved.Port != settings.DefaultHTTPPort {
		t.Errorf("listening on %s:%d", resolved.Host, resolved.Port)
	}
}

func TestEachSettingIsReadByItsName(t *testing.T) {
	t.Setenv("SOLOCLEF_MCP_API_KEY", " sc_pat_key ")
	t.Setenv("SOLOCLEF_MCP_BASE_URL", "http://backend:8000/")
	t.Setenv("SOLOCLEF_MCP_API_PREFIX", "api/v2/")
	t.Setenv("SOLOCLEF_MCP_TIMEOUT_SECONDS", "2.5")
	t.Setenv("SOLOCLEF_MCP_TRANSPORT", "streamable-http")
	t.Setenv("SOLOCLEF_MCP_HOST", "0.0.0.0")
	t.Setenv("SOLOCLEF_MCP_PORT", "9090")
	resolved := resolve(t)
	want := settings.Settings{
		APIKey: "sc_pat_key", BaseURL: "http://backend:8000", APIPrefix: "/api/v2",
		TimeoutSeconds: 2.5, Transport: "streamable-http", Host: "0.0.0.0", Port: 9090,
	}
	if resolved != want {
		t.Errorf("got %+v, want %+v", resolved, want)
	}
	if resolved.APIBase() != "http://backend:8000/api/v2" {
		t.Errorf("API base is %q", resolved.APIBase())
	}
}

// A value that is set but unreadable stops the server with an error naming
// the variable; it never falls back to the default.
func TestAnUnreadableValueIsAnError(t *testing.T) {
	cases := []struct{ variable, value string }{
		{"SOLOCLEF_MCP_TIMEOUT_SECONDS", "soon"},
		{"SOLOCLEF_MCP_TIMEOUT_SECONDS", "0"},
		{"SOLOCLEF_MCP_TIMEOUT_SECONDS", "-5"},
		{"SOLOCLEF_MCP_TIMEOUT_SECONDS", "Inf"},
		{"SOLOCLEF_MCP_TIMEOUT_SECONDS", "NaN"},
		{"SOLOCLEF_MCP_PORT", "later"},
		{"SOLOCLEF_MCP_PORT", "0"},
		{"SOLOCLEF_MCP_PORT", "65536"},
		{"SOLOCLEF_MCP_PORT", "80.5"},
		{"SOLOCLEF_MCP_TRANSPORT", "http"},
		{"SOLOCLEF_MCP_TRANSPORT", "sse"},
	}
	for _, c := range cases {
		t.Run(c.variable+"="+c.value, func(t *testing.T) {
			t.Setenv(c.variable, c.value)
			_, err := settings.FromEnvironment()
			if err == nil || !strings.Contains(err.Error(), c.variable) {
				t.Errorf("got %v, want an error naming %s", err, c.variable)
			}
		})
	}
}
