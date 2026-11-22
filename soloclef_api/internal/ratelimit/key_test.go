package ratelimit

import (
	"testing"
	"time"
)

// The key is pinned here as a literal: a change to any part of it during a
// rolling deploy splits one budget into two.
func TestTheKeyIsPinned(t *testing.T) {
	got := Key(DefaultLimit, "203.0.113.7", "/api/v1/notebooks/1/notes")
	want := "LIMITS:LIMITER/203.0.113.7//api/v1/notebooks/1/notes/1024/1/minute"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// The 429's Retry-After is the window in delta-seconds (RFC 9110), rounded
// up, and never zero.
func TestTheRetryAfterIsTheWindowInSeconds(t *testing.T) {
	if got := DefaultLimit.String(); got != "1024 per 1 minute" {
		t.Errorf("limit text: got %q", got)
	}
	cases := map[time.Duration]string{
		time.Minute:             "60",
		time.Hour:               "3600",
		1500 * time.Millisecond: "2",
		100 * time.Millisecond:  "1",
	}
	for window, want := range cases {
		if got := (Limit{Window: window}).RetryAfter(); got != want {
			t.Errorf("window %v: retry-after %q, want %q", window, got, want)
		}
	}
	if got := DefaultLimit.RetryAfter(); got != "60" {
		t.Errorf("default retry-after: got %q", got)
	}
}
