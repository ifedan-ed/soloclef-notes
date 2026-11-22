package accountprofile

import (
	"net/http/httptest"
	"testing"
	"time"
)

// The exact headers (CookiePolicy says why each detail is as it is):
//
//   - the value is `""` **with** the quotes;
//   - `expires` is the current time and **not** the epoch;
//   - the attributes come out in alphabetical order — domain, expires,
//     httponly, max-age, path, samesite, secure;
//   - `expires=` is lower case and the others are not.
//
// The names are the live ones, soloclef_session and soloclef_refresh.
func TestClearWritesTheExactDeletionHeaders(t *testing.T) {
	at := time.Date(2026, 11, 9, 0, 46, 14, 0, time.UTC)

	for _, each := range []struct {
		name   string
		policy CookiePolicy
		proto  string
		want   []string
	}{
		{
			name: "this deployment's defaults, over http",
			policy: CookiePolicy{
				SessionName: "soloclef_session", RefreshName: "soloclef_refresh",
				SameSite: "lax", SecurePolicy: "auto",
			},
			want: []string{
				`soloclef_session=""; expires=Mon, 09 Nov 2026 00:46:14 GMT; HttpOnly; Max-Age=0; Path=/; SameSite=lax`,
				`soloclef_refresh=""; expires=Mon, 09 Nov 2026 00:46:14 GMT; HttpOnly; Max-Age=0; Path=/; SameSite=lax`,
			},
		},
		{
			name: "the same request behind a proxy that terminated TLS",
			policy: CookiePolicy{
				SessionName: "soloclef_session", RefreshName: "soloclef_refresh",
				SameSite: "lax", SecurePolicy: "auto",
			},
			proto: "https",
			want: []string{
				`soloclef_session=""; expires=Mon, 09 Nov 2026 00:46:14 GMT; HttpOnly; Max-Age=0; Path=/; SameSite=lax; Secure`,
				`soloclef_refresh=""; expires=Mon, 09 Nov 2026 00:46:14 GMT; HttpOnly; Max-Age=0; Path=/; SameSite=lax; Secure`,
			},
		},
		{
			name: "a domain and a stricter same-site",
			policy: CookiePolicy{
				SessionName: "s", RefreshName: "r",
				Domain: ".example.invalid", SameSite: "strict", SecurePolicy: "always",
			},
			want: []string{
				`s=""; Domain=.example.invalid; expires=Mon, 09 Nov 2026 00:46:14 GMT; HttpOnly; Max-Age=0; Path=/; SameSite=strict; Secure`,
				`r=""; Domain=.example.invalid; expires=Mon, 09 Nov 2026 00:46:14 GMT; HttpOnly; Max-Age=0; Path=/; SameSite=strict; Secure`,
			},
		},
	} {
		t.Run(each.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			each.policy.Clear(response, each.proto, at)
			got := response.Header().Values("Set-Cookie")
			if len(got) != len(each.want) {
				t.Fatalf("got %d headers, want %d: %q", len(got), len(each.want), got)
			}
			for index := range got {
				if got[index] != each.want[index] {
					t.Errorf("header %d =\n  %q\nwant\n  %q", index, got[index], each.want[index])
				}
			}
		})
	}
}

// `_cookie_secure`'s three policies, and the one header `auto` reads. The
// first entry of a list wins, which is what `proto.split(",", 1)[0].strip()`
// does.
func TestSecureForIsCookieSecure(t *testing.T) {
	for _, each := range []struct {
		policy string
		proto  string
		want   bool
	}{
		{policy: "always", proto: "", want: true},
		{policy: "always", proto: "http", want: true},
		{policy: "never", proto: "https", want: false},
		{policy: "auto", proto: "", want: false},
		{policy: "auto", proto: "https", want: true},
		{policy: "auto", proto: "HTTPS", want: true},
		{policy: "auto", proto: "http", want: false},
		{policy: "auto", proto: "https, http", want: true},
		{policy: "auto", proto: " https , http", want: true},
		{policy: "auto", proto: "http, https", want: false},
	} {
		policy := CookiePolicy{SecurePolicy: each.policy}
		if got := policy.secureFor(each.proto); got != each.want {
			t.Errorf("policy %q with X-Forwarded-Proto %q = %v, want %v",
				each.policy, each.proto, got, each.want)
		}
	}
}
