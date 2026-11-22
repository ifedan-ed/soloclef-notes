package browserbase

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// session is the part of Browserbase's session object this reader uses.
type session struct {
	ID string `json:"id"`
	// ConnectURL is the session's browser, over the DevTools Protocol.
	ConnectURL string `json:"connectUrl"`
}

// releaseTimeout bounds the one request that ends a session. It is not a
// setting: it is how long this reader waits to say goodbye, and a session
// it fails to release ends at SessionTimeout anyway.
const releaseTimeout = 10 * time.Second

// createSession opens a browser at Browserbase for one call.
func (r *Reader) createSession(ctx context.Context, account Account) (session, error) {
	body := map[string]any{
		"projectId": account.ProjectID,
		"timeout":   int(r.settings.SessionTimeout / time.Second),
		"keepAlive": false,
		"browserSettings": map[string]any{
			// What a person reads is not kept at Browserbase.
			"recordSession": false,
			"logSession":    false,
			// Advertisements are furniture the extraction would drop
			// anyway; not loading them makes the page settle sooner.
			"blockAds": true,
		},
	}
	var created session
	status, err := r.post(ctx, account, "/v1/sessions", body, &created)
	// Whose account it is decides who can fix a refusal: the person's own
	// key in Connectors, or the deployment's settings.
	whose, fix := "this server's", "the deployment's Browserbase settings need fixing"
	if account.Own {
		whose, fix = "the user's", "they can replace it in Settings, Connectors, Browserbase"
	}
	switch {
	case err != nil:
		return session{}, errors.New("the browser service could not be reached; read the page with web_crawl instead")
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return session{}, errors.New("the browser service refused " + whose + " key: " + fix)
	case status == http.StatusNotFound:
		return session{}, errors.New("the browser service has no such project for " + whose + " key: " + fix)
	case status == http.StatusPaymentRequired:
		return session{}, errors.New("the browser service's quota for " + whose + " account is used up")
	case status == http.StatusTooManyRequests:
		return session{}, errors.New("the browser service is busy with " + whose + " account's other pages; try again in a moment")
	case status != http.StatusOK && status != http.StatusCreated:
		return session{}, fmt.Errorf("the browser service failed to open a browser (HTTP %d)", status)
	case created.ID == "" || created.ConnectURL == "":
		return session{}, errors.New("the browser service answered without a browser to connect to")
	}
	return created, nil
}

// releaseSession ends the session so it is not billed past the call.
func (r *Reader) releaseSession(account Account, id string) {
	ctx, cancel := context.WithTimeout(context.Background(), releaseTimeout)
	defer cancel()
	// A failure is not the call's: the pages were read, and the session
	// ends at its own timeout.
	_, _ = r.post(ctx, account, "/v1/sessions/"+id, map[string]any{"status": "REQUEST_RELEASE"}, nil)
}

// post sends one API call and decodes a 2xx answer into into (nil drops
// it). The answer of a failed call is not read past its status: it is
// Browserbase's text, which the model is never shown.
func (r *Reader) post(ctx context.Context, account Account, path string, body any, into any) (int, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, r.settings.APIURL+path, bytes.NewReader(raw))
	if err != nil {
		return 0, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-BB-API-Key", account.APIKey)
	response, err := r.settings.HTTP.Do(request)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	if response.StatusCode/100 != 2 || into == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
		return response.StatusCode, nil
	}
	// A session object is small; a megabyte is far past any real one.
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(into); err != nil {
		return response.StatusCode, err
	}
	return response.StatusCode, nil
}
