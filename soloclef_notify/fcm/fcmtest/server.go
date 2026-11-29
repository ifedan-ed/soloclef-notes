// Package fcmtest is a stand-in for Google's two services a push to an
// Android phone needs, for tests: the OAuth 2.0 token service, which checks
// the service account's signed assertion (its signature with the account's
// public key, its issuer, scope, audience and times) before it hands out an
// access token, and FCM's v1 send endpoint, which checks that token and
// records each push. It answers as told, in Google's own error shapes, so
// the real fcm.Client's assertion, its token keeping, its encoding and its
// reading of Google's answers are what is tested.
package fcmtest

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"git.danvics.com/danvics/soloclef/soloclef_notify/fcm"
)

// The account the fake's clients send as.
const (
	ProjectID   = "soloclef-test"
	ClientEmail = "pushes@soloclef-test.iam.gserviceaccount.com"
)

// Push is one message FCM took (or refused), as it was sent.
type Push struct {
	Token   string
	Data    map[string]string
	Android struct {
		Priority    string `json:"priority"`
		TTL         string `json:"ttl"`
		CollapseKey string `json:"collapse_key"`
	}
	// Access is the bearer token it came with.
	Access string
	// Answered is the status the fake answered it with.
	Answered int
}

// Answer is what the next push to a token is answered with: a status, and
// FCM's error code and message (both "" for a 200).
type Answer struct {
	Status  int
	Code    string
	Message string
	// TokenField adds the google.rpc.BadRequest detail naming
	// message.token, as FCM does for a token it cannot read.
	TokenField bool
}

// Server is the fake pair of services.
type Server struct {
	*httptest.Server
	// Key is the service account's key; the token service checks the
	// assertion against its public half.
	Key *rsa.PrivateKey

	mu       sync.Mutex
	pushes   []Push
	answers  map[string][]Answer
	grants   int
	issued   []string
	revoked  map[string]bool
	lifetime int
	// tokenFailures are statuses the next token requests answer.
	tokenFailures []int
}

// New starts the fake (plain HTTP: the client speaks to it as to any HTTP
// service). It is closed with the test.
func New(t testing.TB) *Server {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Key: key, answers: map[string][]Answer{}, revoked: map[string]bool{}, lifetime: 3600}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", s.token)
	mux.HandleFunc("POST /v1/projects/{project}/messages:send", s.send)
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

// KeyFile is the service account's JSON key file, as the Firebase console
// downloads it (fields the client does not read included).
func (s *Server) KeyFile(t testing.TB) []byte {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(s.Key)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]string{
		"type": "service_account", "project_id": ProjectID, "private_key_id": "0123abcd",
		"private_key":  string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		"client_email": ClientEmail, "client_id": "1234567890",
		"token_uri": "https://oauth2.googleapis.com/token",
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// Client is an fcm.Client of the key file, speaking to the fake.
func (s *Server) Client(t testing.TB, log *slog.Logger) *fcm.Client {
	t.Helper()
	account, err := fcm.ParseAccount(s.KeyFile(t))
	if err != nil {
		t.Fatal(err)
	}
	client := fcm.New(account, log)
	client.SendURL, client.TokenURL = s.URL, s.URL+"/token"
	if err := client.Check(); err != nil {
		t.Fatal(err)
	}
	return client
}

// Answer makes the next pushes to the token answer these, in order, before
// the fake accepts it again.
func (s *Server) Answer(token string, answers ...Answer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answers[token] = append(s.answers[token], answers...)
}

// Lifetime is the expires_in the token service answers from now on.
func (s *Server) Lifetime(seconds int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lifetime = seconds
}

// FailTokens makes the next token requests answer these statuses.
func (s *Server) FailTokens(statuses ...int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokenFailures = append(s.tokenFailures, statuses...)
}

// RevokeAccess makes FCM refuse every access token handed out so far with
// 401, as it does one Google revoked.
func (s *Server) RevokeAccess() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, token := range s.issued {
		s.revoked[token] = true
	}
}

// Grants is how many access tokens the token service handed out.
func (s *Server) Grants() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.grants
}

// Pushes is every push the fake was sent, accepted or not.
func (s *Server) Pushes() []Push {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Push(nil), s.pushes...)
}

// Accepted is the tokens of the pushes the fake accepted, in order.
func (s *Server) Accepted() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var tokens []string
	for _, push := range s.pushes {
		if push.Answered == http.StatusOK {
			tokens = append(tokens, push.Token)
		}
	}
	return tokens
}

// token is Google's token service: a jwt-bearer grant whose assertion is
// signed by the account's key and says what Google requires.
func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.tokenFailures) > 0 {
		status := s.tokenFailures[0]
		s.tokenFailures = s.tokenFailures[1:]
		oauthError(w, status, "invalid_grant")
		return
	}
	if r.ParseForm() != nil || r.PostForm.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
		oauthError(w, http.StatusBadRequest, "unsupported_grant_type")
		return
	}
	if problem := s.checkAssertion(r.PostForm.Get("assertion"), "http://"+r.Host+"/token"); problem != "" {
		oauthError(w, http.StatusBadRequest, "invalid_grant: "+problem)
		return
	}
	s.grants++
	access := fmt.Sprintf("ya29.test-%d", s.grants)
	s.issued = append(s.issued, access)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"access_token": access, "expires_in": s.lifetime, "token_type": "Bearer"})
}

// checkAssertion is "" for an assertion Google would take, otherwise what
// is wrong with it.
func (s *Server) checkAssertion(assertion, audience string) string {
	parts := strings.Split(assertion, ".")
	if len(parts) != 3 {
		return "not a JWT"
	}
	var header map[string]string
	if raw, err := base64.RawURLEncoding.DecodeString(parts[0]); err != nil || json.Unmarshal(raw, &header) != nil || header["alg"] != "RS256" {
		return "the header is not RS256"
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return "the signature is not base64url"
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(&s.Key.PublicKey, crypto.SHA256, sum[:], signature) != nil {
		return "the signature is not the account's"
	}
	var claims struct {
		Iss   string `json:"iss"`
		Scope string `json:"scope"`
		Aud   string `json:"aud"`
		Iat   int64  `json:"iat"`
		Exp   int64  `json:"exp"`
	}
	if raw, err := base64.RawURLEncoding.DecodeString(parts[1]); err != nil || json.Unmarshal(raw, &claims) != nil {
		return "the claims are not JSON"
	}
	switch {
	case claims.Iss != ClientEmail:
		return "the issuer is not the account"
	case claims.Scope != fcm.Scope:
		return "the scope is not FCM's"
	case claims.Aud != audience:
		return "the audience is not the token service"
	case claims.Exp-claims.Iat <= 0 || claims.Exp-claims.Iat > 3600:
		return "the assertion's life is not up to an hour"
	}
	return ""
}

func oauthError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}

// send is FCM's v1 messages:send.
func (s *Server) send(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Message struct {
			Token   string            `json:"token"`
			Data    map[string]string `json:"data"`
			Android json.RawMessage   `json:"android"`
			// Notification must be absent: the app presents the push.
			Notification json.RawMessage `json:"notification"`
		} `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Message.Token == "" {
		fcmError(w, Answer{Status: http.StatusBadRequest, Code: "INVALID_ARGUMENT", Message: "not a message"})
		return
	}
	push := Push{Token: body.Message.Token, Data: body.Message.Data, Access: strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")}
	_ = json.Unmarshal(body.Message.Android, &push.Android)

	s.mu.Lock()
	defer s.mu.Unlock()
	answer := Answer{Status: http.StatusOK}
	switch {
	case r.PathValue("project") != ProjectID:
		answer = Answer{Status: http.StatusForbidden, Code: "SENDER_ID_MISMATCH", Message: "another project"}
	case !s.known(push.Access):
		// Google answers a bad or revoked access token with a bare 401.
		answer = Answer{Status: http.StatusUnauthorized, Message: "Request had invalid authentication credentials."}
	case len(body.Message.Notification) > 0:
		answer = Answer{Status: http.StatusBadRequest, Code: "INVALID_ARGUMENT", Message: "the fake takes data-only messages"}
	default:
		if queued := s.answers[push.Token]; len(queued) > 0 {
			answer, s.answers[push.Token] = queued[0], queued[1:]
		}
	}
	push.Answered = answer.Status
	s.pushes = append(s.pushes, push)
	if answer.Status != http.StatusOK {
		fcmError(w, answer)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"name": fmt.Sprintf("projects/%s/messages/0:%d", ProjectID, len(s.pushes))})
}

func (s *Server) known(access string) bool {
	if s.revoked[access] {
		return false
	}
	for _, issued := range s.issued {
		if issued == access {
			return true
		}
	}
	return false
}

// fcmError writes a google.rpc.Status as FCM does: the FcmError detail with
// the code, and for a token FCM could not read, the BadRequest detail
// naming message.token.
func fcmError(w http.ResponseWriter, a Answer) {
	details := []map[string]any{}
	if a.Code != "" {
		details = append(details, map[string]any{"@type": "type.googleapis.com/google.firebase.fcm.v1.FcmError", "errorCode": a.Code})
	}
	if a.TokenField {
		details = append(details, map[string]any{"@type": "type.googleapis.com/google.rpc.BadRequest",
			"fieldViolations": []map[string]string{{"field": "message.token", "description": "Invalid registration token"}}})
	}
	status := map[int]string{400: "INVALID_ARGUMENT", 401: "UNAUTHENTICATED", 403: "PERMISSION_DENIED", 404: "NOT_FOUND", 429: "RESOURCE_EXHAUSTED", 500: "INTERNAL", 503: "UNAVAILABLE"}[a.Status]
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(a.Status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": a.Status, "message": a.Message, "status": status, "details": details}})
}
