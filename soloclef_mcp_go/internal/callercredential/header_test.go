package callercredential_test

import (
	"context"
	"net/http"
	"testing"

	"git.danvics.com/danvics/soloclef/soloclef_mcp_go/internal/callercredential"
)

func TestTheBearerSlotIsReadFirstAndTheCustomHeaderIsTheFallback(t *testing.T) {
	cases := []struct {
		label  string
		set    map[string]string
		expect string
	}{
		{"bearer", map[string]string{"Authorization": "Bearer sc_pat_a"}, "sc_pat_a"},
		{"bearer, lower case scheme",
			map[string]string{"Authorization": "bearer sc_pat_a"}, "sc_pat_a"},
		{"bearer, mixed case scheme",
			map[string]string{"Authorization": "BeArEr sc_pat_a"}, "sc_pat_a"},
		{"bearer with padding",
			map[string]string{"Authorization": "Bearer   sc_pat_a  "}, "sc_pat_a"},
		{"custom header", map[string]string{"X-API-Key": "sc_pat_b"}, "sc_pat_b"},
		{"custom header with padding",
			map[string]string{"X-API-Key": "  sc_pat_b  "}, "sc_pat_b"},
		{"bearer wins over the custom header", map[string]string{
			"Authorization": "Bearer sc_pat_a", "X-API-Key": "sc_pat_b"}, "sc_pat_a"},
		{"an empty bearer falls back", map[string]string{
			"Authorization": "Bearer ", "X-API-Key": "sc_pat_b"}, "sc_pat_b"},
		{"another scheme falls back", map[string]string{
			"Authorization": "Basic abc", "X-API-Key": "sc_pat_b"}, "sc_pat_b"},
		{"another scheme with no fallback",
			map[string]string{"Authorization": "Basic abc"}, ""},
		{"nothing at all", map[string]string{}, ""},
	}
	for _, each := range cases {
		t.Run(each.label, func(t *testing.T) {
			headers := http.Header{}
			for name, value := range each.set {
				headers.Set(name, value)
			}
			if got := callercredential.FromHeaders(headers); got != each.expect {
				t.Errorf("read %q, want %q", got, each.expect)
			}
		})
	}
}

// An API key is its own identity, so what a caller chose stays with its key.
func TestTheIdentityIsTheCredentialThenTheLocalCaller(t *testing.T) {
	ctx := callercredential.Bind(context.Background(), "sc_pat_a")
	if got := callercredential.Identity(ctx); got != "sc_pat_a" {
		t.Errorf("identity is %q, want the key", got)
	}
	if got := callercredential.Credential(ctx); got != "sc_pat_a" {
		t.Errorf("credential is %q, want the key", got)
	}
}

// Under stdio there is no request and nothing is bound, so every call is the one
// local caller and shares its choice.
func TestWithNothingBoundEveryCallIsTheLocalCaller(t *testing.T) {
	if got := callercredential.Identity(context.Background()); got != callercredential.LocalIdentity {
		t.Errorf("identity is %q, want %q", got, callercredential.LocalIdentity)
	}
	if got := callercredential.Credential(context.Background()); got != "" {
		t.Errorf("credential is %q, want nothing", got)
	}
}
