package signin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/knowndevice"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/signintries"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/testpostgres"
)

// The per-account count of wrong passwords and the known device (tries.go),
// through the routes themselves.

// webSignInWith is the web sign-in sending the known-device cookie (empty:
// none).
func (h *harness) webSignInWith(address, password, knownDevice string) *httptest.ResponseRecorder {
	form := url.Values{"username": {address}, "password": {password}}
	request := httptest.NewRequest(http.MethodPost, PasswordPath, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("X-Forwarded-Proto", "https")
	if knownDevice != "" {
		request.AddCookie(&http.Cookie{Name: knowndevice.CookieName, Value: knownDevice})
	}
	return h.do(request)
}

func (h *harness) phoneSignInWith(address, password, knownDevice string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]any{"email": address, "password": password,
		"device_label": "phone", "known_device": knownDevice})
	request := httptest.NewRequest(http.MethodPost, PhonePath, strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json")
	return h.do(request)
}

// knownCookie is the known-device cookie a sign-in answer set.
func knownCookie(t *testing.T, answer *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	c := cookiesOf(answer)[knowndevice.CookieName]
	if c == nil {
		t.Fatalf("no known-device cookie: %v", answer.Header().Values("Set-Cookie"))
	}
	return c
}

// waits asserts a 429 whose sentence names the wait.
func waits(t *testing.T, why string, got *httptest.ResponseRecorder, wait string) {
	t.Helper()
	want := "Too many tries. Wait " + wait + ", or use “Forgot password?”."
	if got.Code != http.StatusTooManyRequests || !strings.Contains(got.Body.String(), want) {
		t.Fatalf("%s: answered %d %s, want 429 %q", why, got.Code, got.Body, want)
	}
	if got.Header().Get("Retry-After") == "" {
		t.Fatalf("%s: a 429 with no Retry-After", why)
	}
}

func wrongPassword(t *testing.T, why string, got *httptest.ResponseRecorder) {
	t.Helper()
	if got.Code != http.StatusBadRequest || refusalOf(t, got) != badCredentials {
		t.Fatalf("%s: answered %d %s, want the plain refusal", why, got.Code, got.Body)
	}
}

// strangerCloses walks address's unknown bucket to its day's close, waiting
// out each shorter wait on the test clock.
func (h *harness) strangerCloses(address string) {
	h.t.Helper()
	for _, wait := range []time.Duration{0, 0, time.Minute, 5 * time.Minute, 0} {
		_ = h.webSignInWith(address, "guess", "")
		h.clock = h.clock.Add(wait)
	}
}

// A stranger guessing from anywhere walks the unknown bucket to its day's
// close -- even the right password is held during a wait -- while the owner
// on the browser she signed in on before keeps signing in, and her own
// slips there are counted on the lenient known numbers.
func TestAStrangerNeverHoldsUpTheOwnersKnownBrowser(t *testing.T) {
	h, _ := newHarness(t)
	const alice = "alice@example.test"
	first := h.webSignInWith(alice, alicePassword, "")
	if first.Code != http.StatusOK {
		t.Fatalf("her first sign-in: %d %s", first.Code, first.Body)
	}
	cookie := knownCookie(t, first)
	if !cookie.HttpOnly || !cookie.Secure || cookie.MaxAge != int(knowndevice.Lifetime/time.Second) ||
		strings.Contains(cookie.Value, testpostgres.Alice) || strings.Contains(cookie.Value, "alice") {
		t.Fatalf("the cookie is %+v", cookie)
	}
	mine := cookie.Value

	wrongPassword(t, "stranger 1", h.webSignInWith(alice, "guess 1", ""))
	wrongPassword(t, "stranger 2", h.phoneSignInWith(alice, "guess 2", ""))
	waits(t, "stranger 3", h.webSignInWith(alice, "guess 3", ""), "1 minute")
	waits(t, "the right password during the wait", h.webSignInWith(alice, alicePassword, ""), "1 minute")
	h.clock = h.clock.Add(time.Minute)
	waits(t, "stranger 4", h.webSignInWith(alice, "guess 4", ""), "5 minutes")
	h.clock = h.clock.Add(5 * time.Minute)
	waits(t, "stranger 5", h.webSignInWith(alice, "guess 5", ""), "24 hours")
	waits(t, "the right password from a new device", h.webSignInWith(alice, alicePassword, ""), "24 hours")

	// Her browser: in.
	if got := h.webSignInWith(alice, alicePassword, mine); got.Code != http.StatusOK {
		t.Fatalf("her known browser: %d %s", got.Code, got.Body)
	}
	// Her own slips there: four free, the fifth a minute.
	for i := 1; i <= 4; i++ {
		wrongPassword(t, "her slip", h.webSignInWith(alice, "typo", mine))
	}
	waits(t, "her fifth slip", h.webSignInWith(alice, "typo", mine), "1 minute")
	h.clock = h.clock.Add(time.Minute)
	if got := h.webSignInWith(alice, alicePassword, mine); got.Code != http.StatusOK {
		t.Fatalf("her known browser after her wait: %d %s", got.Code, got.Body)
	}
	// Her success there cleared only her bucket: the stranger still waits.
	waits(t, "the stranger after her success", h.webSignInWith(alice, "guess 6", ""), "24 hours")
	// A day after the stranger's last guess the count is gone: a wait, never a lock.
	h.clock = h.clock.Add(24 * time.Hour)
	if got := h.webSignInWith(alice, alicePassword, ""); got.Code != http.StatusOK {
		t.Fatalf("a new device a day later: %d %s", got.Code, got.Body)
	}
}

// Only a good proof for this very account counts as known: another
// account's cookie, a tampered one, or one this server never signed are the
// stranger's bucket.
func TestOnlyThisAccountsProofIsKnown(t *testing.T) {
	h, _ := newHarness(t)
	bobs := knownCookie(t, h.webSignInWith("bob@example.test", bobPassword, "")).Value
	alices := knownCookie(t, h.webSignInWith("alice@example.test", alicePassword, "")).Value
	other, _ := knowndevice.NewKeys("another server's secret")
	forged, _ := other.Add("", testpostgres.Alice, h.clock)
	tampered := alices[:len(alices)-2] + "AA"
	h.strangerCloses("alice@example.test")
	for name, proof := range map[string]string{"bob's cookie": bobs, "a forged cookie": forged, "a tampered cookie": tampered} {
		waits(t, name, h.webSignInWith("alice@example.test", alicePassword, proof), "24 hours")
	}
	if got := h.webSignInWith("alice@example.test", alicePassword, alices); got.Code != http.StatusOK {
		t.Fatalf("her own cookie: %d", got.Code)
	}
	// One browser, both accounts: signing her in kept Bob on the cookie.
	both := knownCookie(t, h.webSignInWith("bob@example.test", bobPassword, alices)).Value
	if _, ok := h.routes.Devices.KnownFor(both, testpostgres.Alice, h.clock); !ok {
		t.Fatal("signing Bob in on her browser dropped her")
	}
	if _, ok := h.routes.Devices.KnownFor(both, testpostgres.Bob, h.clock); !ok {
		t.Fatal("Bob is not known on the browser he signed in on")
	}
}

// An address with no account is refused and made to wait exactly as a real
// account is, so the 429s cannot tell a stranger which addresses exist.
func TestAnAddressWithNoAccountWaitsAsAnAccountDoes(t *testing.T) {
	h, _ := newHarness(t)
	sequence := func(address string) []string {
		var out []string
		for i := 0; i < 6; i++ {
			got := h.webSignInWith(address, "guess", "")
			out = append(out, http.StatusText(got.Code)+" "+refusalOf(t, got))
		}
		return out
	}
	real, none := sequence("alice@example.test"), sequence("nobody@example.test")
	if strings.Join(real, "|") != strings.Join(none, "|") {
		t.Fatalf("an account:\n%v\nno account:\n%v", real, none)
	}
	if !strings.HasPrefix(real[2], "Too Many Requests") {
		t.Fatalf("the third guess was not held: %v", real)
	}
}

// The phone is handed its proof with the token pair and is known with it.
func TestThePhoneIsKnownByTheTokenItWasHanded(t *testing.T) {
	h, _ := newHarness(t)
	pair := pairOf(t, h.phoneSignInWith("bob@example.test", bobPassword, ""))
	if pair.KnownDevice == "" {
		t.Fatal("the phone was handed no known-device token")
	}
	h.strangerCloses("bob@example.test")
	waits(t, "a phone without its token", h.phoneSignInWith("bob@example.test", bobPassword, ""), "24 hours")
	again := pairOf(t, h.phoneSignInWith("bob@example.test", bobPassword, pair.KnownDevice))
	first, _ := h.routes.Devices.KnownFor(pair.KnownDevice, testpostgres.Bob, h.clock)
	next, _ := h.routes.Devices.KnownFor(again.KnownDevice, testpostgres.Bob, h.clock)
	if first == "" || first != next {
		t.Fatalf("the phone's device id changed across sign-ins: %q then %q", first, next)
	}
}

// Thirty wrong passwords sent at once on one account: two get the plain
// refusal, every other one the wait, and no more than the cap are hashed.
func TestWrongPasswordsSentAtOnceAreHeldToTheCap(t *testing.T) {
	h, _ := newHarness(t)
	codes := make(chan int, 30)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			codes <- h.webSignInWith("bob@example.test", "guess", "").Code
		}()
	}
	close(start)
	wg.Wait()
	close(codes)
	plain, held := 0, 0
	for code := range codes {
		switch code {
		case http.StatusBadRequest:
			plain++
		case http.StatusTooManyRequests:
			held++
		default:
			t.Errorf("answered %d", code)
		}
	}
	if plain != 2 || held != 28 {
		t.Fatalf("%d plain refusals and %d held, want 2 and 28", plain, held)
	}
	if n := h.tries.Count("password:" + testpostgres.Bob); n < 3 || n > signintries.UnknownPassword.Max {
		t.Fatalf("%d tries counted (each one hashed), want 3 to the cap", n)
	}
}

// The counter away refuses (never lets through uncounted), and a reset by
// the mailed link clears the stranger's count.
func TestAnOutageRefusesAndAResetClears(t *testing.T) {
	h, _ := newHarness(t)
	h.tries.Down = true
	if got := h.webSignInWith("alice@example.test", alicePassword, ""); got.Code != http.StatusServiceUnavailable {
		t.Fatalf("with the counter away: %d", got.Code)
	}
	h.tries.Down = false
	h.strangerCloses("alice@example.test")
	waits(t, "before the reset", h.webSignInWith("alice@example.test", alicePassword, ""), "24 hours")
	if got := h.do(jsonPost(ForgotPath, map[string]string{"email": "alice@example.test"})); got.Code != http.StatusAccepted {
		t.Fatal(got.Code)
	}
	const fresh = "an entirely new passphrase"
	if got := h.do(jsonPost(ResetPath, map[string]string{"token": tokenIn(t, h.mail.messages()[0]), "password": fresh})); got.Code != http.StatusOK {
		t.Fatalf("the reset: %d %s", got.Code, got.Body)
	}
	if got := h.webSignInWith("alice@example.test", fresh, ""); got.Code != http.StatusOK {
		t.Fatalf("after the reset, from a new device: %d %s", got.Code, got.Body)
	}
}

// The signed-in change counts in its own sign-in's bucket: a stolen session
// guesses on the known numbers and never spends her other devices' tries.
func TestAPasswordChangeCountsInItsOwnSignIn(t *testing.T) {
	h, _ := newHarness(t)
	stolen := pairOf(t, h.phoneSignIn("alice@example.test", alicePassword, "her phone"))
	hers := pairOf(t, h.phoneSignIn("alice@example.test", alicePassword, "her tablet"))
	for i := 1; i <= 4; i++ {
		refusedWith(t, "a guess", h.changePassword(testpostgres.Alice, *stolen.SessionID, "guess", "a brand new passphrase"),
			http.StatusBadRequest, changeBadCurrent)
	}
	waits(t, "the fifth guess", h.changePassword(testpostgres.Alice, *stolen.SessionID, "guess", "a brand new passphrase"), "1 minute")
	if got := h.changePassword(testpostgres.Alice, *hers.SessionID, alicePassword, "a brand new passphrase"); got.Code != http.StatusOK {
		t.Fatalf("her own tablet: %d %s", got.Code, got.Body)
	}
}
