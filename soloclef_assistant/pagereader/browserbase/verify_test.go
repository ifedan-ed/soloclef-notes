package browserbase

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVerifyReadsTheProjectWithTheKey(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Header.Get("X-BB-API-Key") != "good":
			w.WriteHeader(http.StatusUnauthorized)
		case r.Method != http.MethodGet || r.URL.Path != "/v1/projects/proj-1":
			w.WriteHeader(http.StatusNotFound)
		default:
			_, _ = w.Write([]byte(`{"id":"proj-1"}`))
		}
	}))
	defer server.Close()
	v := Verifier{APIURL: server.URL, HTTP: server.Client()}
	ctx := context.Background()
	if err := v.Verify(ctx, Account{APIKey: "good", ProjectID: "proj-1"}); err != nil {
		t.Errorf("a good account: %v", err)
	}
	if err := v.Verify(ctx, Account{APIKey: "bad", ProjectID: "proj-1"}); !errors.Is(err, ErrKeyRejected) {
		t.Errorf("a bad key: %v", err)
	}
	if err := v.Verify(ctx, Account{APIKey: "good", ProjectID: "other"}); !errors.Is(err, ErrProjectUnknown) {
		t.Errorf("an unknown project: %v", err)
	}
	if err := v.Verify(ctx, Account{APIKey: "good", ProjectID: "a/b"}); err == nil {
		t.Error("a project id with a slash was sent")
	}
}
