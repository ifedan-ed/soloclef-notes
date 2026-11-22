package browserbase

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// What a check of an account can find wrong with it.
var (
	ErrKeyRejected    = errors.New("browserbase: the key was refused")
	ErrProjectUnknown = errors.New("browserbase: the key has no such project")
)

// Verifier checks a person's account before it is saved, by reading its
// project: one small request that proves both the key and the project,
// and opens no browser (a session is billed by the minute).
type Verifier struct {
	// APIURL is Browserbase's API (APIURL outside tests).
	APIURL string
	HTTP   *http.Client
}

// Verify is nil for an account Browserbase accepts, ErrKeyRejected or
// ErrProjectUnknown for one it does not, and another error when it could
// not be asked.
func (v Verifier) Verify(ctx context.Context, account Account) error {
	if err := CheckAccount(account); err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		strings.TrimRight(v.APIURL, "/")+"/v1/projects/"+url.PathEscape(account.ProjectID), nil)
	if err != nil {
		return err
	}
	request.Header.Set("X-BB-API-Key", account.APIKey)
	response, err := v.HTTP.Do(request)
	if err != nil {
		return fmt.Errorf("browserbase: could not be reached: %w", err)
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
	switch {
	case response.StatusCode == http.StatusOK:
		return nil
	case response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden:
		return ErrKeyRejected
	case response.StatusCode == http.StatusNotFound:
		return ErrProjectUnknown
	}
	return fmt.Errorf("browserbase: answered HTTP %d", response.StatusCode)
}
