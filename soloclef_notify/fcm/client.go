// Package fcm pushes Android phones straight through Google's Firebase
// Cloud Messaging, with its HTTP v1 API: one POST to
// projects/<project>/messages:send per phone, authorised by an OAuth 2.0
// access token this server gets for itself from the Firebase service
// account's key (Account).
//
// Before this, Android phones were pushed through Expo's push service,
// which relayed to FCM with credentials Expo held. Sending directly takes a
// third party out of every push (Expo no longer sees who is pushed, or
// when), a hop out of its path, and with it the receipts Expo answered
// later: FCM answers each push at once, so a token that is gone is known
// from the answer and deleted then.
//
// Client is pushsend.Sender, so the delivery job sends through it exactly as
// through the APNs sender (soloclef_notify/apns).
//
// # The message
//
// Data only, in the keys expo-notifications presents a push from on Android
// (its NotificationData: title, message, body as JSON, channelId, tag,
// badge), which are the keys Expo's own service sent. The app therefore
// shows it in its "soloclef" channel and hands a tap's data to the same
// code as before, and the app's data sits under "body" on both platforms
// (apns.payload says the same of iOS). A message with Android's own
// "notification" block would be shown by the system itself when the app is
// in the background, bypassing expo-notifications, and a tap would then
// carry the data in another shape.
package fcm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_notify/pushsend"
)

// Google's addresses. They are fixed public services, not deployment
// settings; a test points the client's fields at a fake.
const (
	// SendURL is FCM's v1 API.
	SendURL = "https://fcm.googleapis.com"
	// TokenURL is Google's OAuth 2.0 token service, which is also the
	// assertion's audience.
	TokenURL = "https://oauth2.googleapis.com/token"
	// Scope is the one permission the access token asks for.
	Scope = "https://www.googleapis.com/auth/firebase.messaging"
)

const (
	// streams is how many pushes of one batch are in flight at once.
	// FCM's v1 API takes one message a request; twenty keeps a batch of a
	// hundred to a few round trips over the kept connections, as for APNs.
	streams = 20
	// requestTimeout bounds one request. FCM answers in tens of
	// milliseconds; ten seconds is a connection that is not coming back,
	// and the push is tried again later from the queue.
	requestTimeout = 10 * time.Second
	// renewBefore is how long before an access token runs out a new one is
	// asked for: Google's last an hour, and a push started a second before
	// the end must not arrive with a token that has just expired.
	renewBefore = 5 * time.Minute
	// maxData is FCM's limit for a message's data, in bytes (4096); the
	// keys and values together are counted here as their JSON, which is a
	// little more than FCM counts, so a push under it is never refused.
	maxData = 4096
	// maxAnswer bounds what is read of an answer.
	maxAnswer = 64 << 10
)

// tokenShape is an FCM registration token as getDevicePushTokenAsync hands
// it over on Android: letters, digits, '-', '_' and ':'. They are about 160
// characters today and Google promises no length, so anything from 20 to
// pushsend.MaxTokenLength is taken. A token is also sent inside JSON, never
// a URL, so its shape matters only to tell a stored row that can never work.
var tokenShape = regexp.MustCompile(`^[A-Za-z0-9_:-]+$`)

// ValidToken is whether a token has an FCM registration token's shape. The
// API checks it before storing one, and the client before sending.
func ValidToken(token string) bool {
	return len(token) >= 20 && len(token) <= pushsend.MaxTokenLength && tokenShape.MatchString(token)
}

// Client is pushsend.Sender over FCM's HTTP v1 API. One is shared by every
// delivery of the worker: it holds the access token.
type Client struct {
	Account *Account
	HTTP    *http.Client
	Log     *slog.Logger
	// SendURL and TokenURL are the package's constants in production; only
	// a test names others.
	SendURL, TokenURL string
	// Now is nil for the system clock; only a test names another.
	Now func() time.Time

	mu      sync.Mutex
	access  string
	expires time.Time
}

var _ pushsend.Sender = (*Client)(nil)

// New is the client for an account, with Google's own addresses and an
// HTTP client whose every request is bounded.
func New(account *Account, log *slog.Logger) *Client {
	return &Client{
		Account: account, Log: log, SendURL: SendURL, TokenURL: TokenURL,
		HTTP: &http.Client{Timeout: requestTimeout},
	}
}

// Check reports what is missing.
func (c *Client) Check() error {
	if c.Account == nil || c.Account.key == nil || c.HTTP == nil || c.Log == nil || c.SendURL == "" || c.TokenURL == "" {
		return errors.New("fcm: the client has no account, HTTP client, log or addresses")
	}
	return nil
}

func (c *Client) now() time.Time {
	if c.Now == nil {
		return time.Now()
	}
	return c.Now()
}

// errRefused is the token service refusing this server's account: a
// setting to fix, not a moment to wait out.
var errRefused = errors.New("fcm: Google's token service refused the service account")

// accessToken is a token for the requests: the one held, until renewBefore
// its end, otherwise a new one from Google. The lock is held while asking,
// so the twenty streams of a batch that all find it expired ask once
// between them, not twenty times.
func (c *Client) accessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if c.access != "" && now.Before(c.expires.Add(-renewBefore)) {
		return c.access, nil
	}
	assertion, err := c.Account.assertion(c.TokenURL, now)
	if err != nil {
		return "", fmt.Errorf("%w: signing the assertion: %w", errRefused, err)
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion}}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := c.HTTP.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if err != nil {
		return "", fmt.Errorf("reading Google's token answer: %w", err)
	}
	if response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= 500 {
		// Google's own trouble: the pushes are tried again later.
		return "", fmt.Errorf("the token service answered HTTP %d", response.StatusCode)
	}
	var answer struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		// Error is OAuth's code ("invalid_grant": a key Google deleted or a
		// clock far off); safe to log, it names no secret.
		Error string `json:"error"`
	}
	if response.StatusCode != http.StatusOK || json.Unmarshal(raw, &answer) != nil || answer.AccessToken == "" || answer.ExpiresIn <= 0 {
		return "", fmt.Errorf("%w: HTTP %d %s", errRefused, response.StatusCode, answer.Error)
	}
	c.access, c.expires = answer.AccessToken, now.Add(time.Duration(answer.ExpiresIn)*time.Second)
	return c.access, nil
}

// forget drops the access token FCM just refused, unless another stream has
// already replaced it, so the next request asks Google for a new one.
func (c *Client) forget(token string) {
	c.mu.Lock()
	if c.access == token {
		c.access = ""
	}
	c.mu.Unlock()
}

// Send is pushsend.Sender: each message is its own request, up to streams
// of them at once, and each answers in its own ticket. The call itself
// fails only for a batch over the limit.
func (c *Client) Send(ctx context.Context, messages []pushsend.Message) ([]pushsend.Ticket, error) {
	if len(messages) > pushsend.MaxBatch {
		return nil, fmt.Errorf("fcm: %d messages in one call; the most is %d", len(messages), pushsend.MaxBatch)
	}
	tickets := make([]pushsend.Ticket, len(messages))
	// A refusal of this server's own account is the same for every push of
	// the batch: logged once, as the error it is.
	var faultOnce sync.Once
	slots := make(chan struct{}, streams)
	var wg sync.WaitGroup
	for i, message := range messages {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			// The job's time is up: what was not sent is tried again later.
			tickets[i] = pushsend.Ticket{Retry: true, Error: "NotSent", Message: ctx.Err().Error()}
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			tickets[i] = c.push(ctx, message)
			if isFault(tickets[i].Error) {
				faultOnce.Do(func() {
					c.Log.Error("Google refused this server's FCM service account; check SOLOCLEF_WORKER_FCM_SERVICE_ACCOUNT_FILE",
						"error", tickets[i].Error, "message", tickets[i].Message, "project", c.Account.ProjectID)
				})
			}
		}()
	}
	wg.Wait()
	return tickets, nil
}

// push sends one message, asking for a new access token once if FCM says
// the one it was sent with is no longer good.
func (c *Client) push(ctx context.Context, message pushsend.Message) pushsend.Ticket {
	if !ValidToken(message.To) {
		// Never valid, so never sent: the API stores only tokens of this
		// shape, and a row that is not one can never be pushed.
		return pushsend.Ticket{Gone: true, Error: codeUnregistered, Message: "the token is not an FCM registration token"}
	}
	body, err := encode(message)
	if err != nil {
		return pushsend.Ticket{Error: "PayloadTooLarge", Message: err.Error()}
	}
	for attempt := 0; ; attempt++ {
		access, err := c.accessToken(ctx)
		switch {
		case errors.Is(err, errRefused):
			return pushsend.Ticket{Error: codeAccessToken, Message: err.Error()}
		case err != nil:
			return pushsend.Ticket{Retry: true, Error: "Unreachable", Message: "token service: " + err.Error()}
		}
		status, answer, err := c.post(ctx, body, access)
		if err != nil {
			return pushsend.Ticket{Retry: true, Error: "Unreachable", Message: err.Error()}
		}
		if status == http.StatusUnauthorized {
			// The access token was revoked or Google's clock and ours
			// disagree about its age: a new one, once, then this push again
			// at once (the refusal was about this server, not the phone).
			c.forget(access)
			if attempt == 0 {
				continue
			}
		}
		return classify(status, answer)
	}
}

// post is one request to FCM. It answers the status and the body.
func (c *Client) post(ctx context.Context, body []byte, access string) (int, []byte, error) {
	address := strings.TrimRight(c.SendURL, "/") + "/v1/projects/" + url.PathEscape(c.Account.ProjectID) + "/messages:send"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	request.Header.Set("Authorization", "Bearer "+access)
	request.Header.Set("Content-Type", "application/json")
	response, err := c.HTTP.Do(request)
	if err != nil {
		return 0, nil, err
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if err != nil {
		return 0, nil, fmt.Errorf("reading FCM's answer: %w", err)
	}
	return response.StatusCode, answer, nil
}

// FCM's error codes (the FcmError detail's errorCode) that the client turns
// into a decision, and two of this client's own for the log.
const (
	codeUnregistered    = "UNREGISTERED"
	codeInvalidArgument = "INVALID_ARGUMENT"
	codeSenderMismatch  = "SENDER_ID_MISMATCH"
	codeThirdPartyAuth  = "THIRD_PARTY_AUTH_ERROR"
	codeQuotaExceeded   = "QUOTA_EXCEEDED"
	codeUnavailable     = "UNAVAILABLE"
	codeInternal        = "INTERNAL"
	// codeAccessToken is Google's token service refusing the account.
	codeAccessToken = "ACCESS_TOKEN"
	// codeUnauthenticated is FCM refusing a fresh access token too.
	codeUnauthenticated = "UNAUTHENTICATED"
)

// failure is FCM's error body: a google.rpc.Status whose details carry the
// FCM error code and, for a bad request, the fields that were wrong.
type failure struct {
	Error struct {
		Message string `json:"message"`
		Status  string `json:"status"`
		Details []struct {
			Type            string `json:"@type"`
			ErrorCode       string `json:"errorCode"`
			FieldViolations []struct {
				Field string `json:"field"`
			} `json:"fieldViolations"`
		} `json:"details"`
	} `json:"error"`
}

// classify is FCM's answer as a decision (Google's "FCM error codes" lists
// them):
//
//   - 200: accepted; the message's name is kept as the reference.
//   - UNREGISTERED (404): the app was removed or the token replaced; the
//     token is deleted.
//   - INVALID_ARGUMENT (400) about the token (a field violation naming
//     message.token, or Google's sentence about the registration token):
//     the token can never work; it is deleted. Every other INVALID_ARGUMENT
//     is about the message this server built (too big, a bad TTL) and would
//     answer the same for every phone: deleting every token for it would
//     sign every Android phone out of pushes, so it is logged and the token
//     kept.
//   - QUOTA_EXCEEDED (429), UNAVAILABLE (503), INTERNAL (500): may pass;
//     tried again later from the queue.
//   - 401 on a fresh access token, 403, SENDER_ID_MISMATCH,
//     THIRD_PARTY_AUTH_ERROR: this server's account or project is wrong
//     (a token of another Firebase project, a key without the permission).
//     Logged once a batch; the token is kept, as above.
func classify(status int, raw []byte) pushsend.Ticket {
	if status == http.StatusOK {
		var accepted struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(raw, &accepted)
		return pushsend.Ticket{Accepted: true, Reference: accepted.Name}
	}
	var answer failure
	_ = json.Unmarshal(raw, &answer)
	code, aboutToken := "", false
	for _, detail := range answer.Error.Details {
		if detail.ErrorCode != "" {
			code = detail.ErrorCode
		}
		for _, violation := range detail.FieldViolations {
			if violation.Field == "message.token" {
				aboutToken = true
			}
		}
	}
	if code == "" {
		// An answer with no FCM detail (a proxy's, or a bare 404): the
		// google.rpc status, or the HTTP status.
		code = answer.Error.Status
	}
	if strings.Contains(strings.ToLower(answer.Error.Message), "registration token") {
		aboutToken = true
	}
	reason := answer.Error.Message
	if reason == "" {
		reason = "HTTP " + strconv.Itoa(status)
	}
	switch {
	case code == codeUnregistered || (status == http.StatusNotFound && code == "NOT_FOUND"):
		return pushsend.Ticket{Gone: true, Error: codeUnregistered, Message: reason}
	case code == codeInvalidArgument && aboutToken:
		return pushsend.Ticket{Gone: true, Error: codeInvalidArgument, Message: reason}
	case status == http.StatusUnauthorized:
		return pushsend.Ticket{Error: codeUnauthenticated, Message: reason}
	case code == codeSenderMismatch || code == codeThirdPartyAuth || status == http.StatusForbidden:
		if code == "" {
			code = "HTTP " + strconv.Itoa(status)
		}
		return pushsend.Ticket{Error: code, Message: reason}
	case status == http.StatusTooManyRequests || status >= 500 || code == codeQuotaExceeded || code == codeUnavailable || code == codeInternal:
		if code == "" {
			code = "HTTP " + strconv.Itoa(status)
		}
		return pushsend.Ticket{Retry: true, Error: code, Message: reason}
	}
	if code == "" {
		code = "HTTP " + strconv.Itoa(status)
	}
	return pushsend.Ticket{Error: code, Message: reason}
}

// isFault is a refusal of this server's own setup rather than of one push.
func isFault(code string) bool {
	switch code {
	case codeAccessToken, codeUnauthenticated, codeSenderMismatch, codeThirdPartyAuth, "HTTP 403":
		return true
	}
	return false
}

// request is FCM v1's body: the token, the data, and Android's delivery
// options.
type request struct {
	Message struct {
		Token   string            `json:"token"`
		Data    map[string]string `json:"data"`
		Android struct {
			// HIGH: delivered at once, even to a phone dozing, which FCM
			// allows for a push that shows the person a notification (every
			// one of these does).
			Priority string `json:"priority"`
			// TTL is how long FCM keeps trying a phone that is off, "86400s".
			TTL string `json:"ttl,omitempty"`
			// CollapseKey makes a newer push replace an older one still
			// waiting at FCM for a phone that is off.
			CollapseKey string `json:"collapse_key,omitempty"`
		} `json:"android"`
	} `json:"message"`
}

// encode is the message as FCM's JSON (the package's # The message),
// refused when its data is over FCM's limit rather than sent to be refused.
func encode(message pushsend.Message) ([]byte, error) {
	appData, err := json.Marshal(message.Data)
	if err != nil {
		return nil, fmt.Errorf("encoding the push's data: %w", err)
	}
	data := map[string]string{"title": message.Title, "body": string(appData)}
	if message.Body != "" {
		data["message"] = message.Body
	}
	if message.ChannelID != "" {
		data["channelId"] = message.ChannelID
	}
	if message.CollapseID != "" {
		// The notification's identifier on the phone: a newer push of the
		// same key replaces the one in the tray, as apns-collapse-id does
		// on an iPhone.
		data["tag"] = message.CollapseID
	}
	if message.Badge != nil {
		data["badge"] = strconv.Itoa(*message.Badge)
	}
	// Sound: expo-notifications plays the channel's sound when "sound" is
	// absent and looks for a sound file of that name when it is set, so the
	// phone's own sound ("default", the only one sent) is no key at all.
	if size, err := json.Marshal(data); err != nil || len(size) > maxData {
		return nil, fmt.Errorf("the push's data is %d bytes; FCM takes %d", len(size), maxData)
	}
	var body request
	body.Message.Token = message.To
	body.Message.Data = data
	body.Message.Android.Priority = "HIGH"
	if message.TTL > 0 {
		// Whole seconds, rounded up so a short TTL is never "0s" (which FCM
		// reads as "now or never").
		body.Message.Android.TTL = strconv.FormatInt(int64((message.TTL+time.Second-1)/time.Second), 10) + "s"
	}
	body.Message.Android.CollapseKey = message.CollapseID
	return json.Marshal(body)
}
