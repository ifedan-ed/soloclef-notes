package signin

// Wrong passwords counted per account before the password is hashed, with
// the owner's known devices kept apart (internal/signintries for the rules
// and why, internal/knowndevice for the proof a device carries).
//
// Where each password check counts:
//
//	the sign-in forms (web, phone)   the account's unknown bucket, or the
//	                                 known bucket of (account, device) when
//	                                 the browser's cookie or the phone's
//	                                 token proves an earlier sign-in to it
//	an address with no account       an unknown bucket of its own, keyed by
//	                                 a keyed hash of the address, so its
//	                                 refusals and waits are the very ones a
//	                                 real account gets: the 429s cannot tell
//	                                 a stranger which addresses exist
//	the signed-in password change    a bucket of that sign-in (family) under
//	                                 the known numbers: the session already
//	                                 proved a completed sign-in on this
//	                                 device, and a stolen session can then
//	                                 guess no faster than 10 a day, without
//	                                 touching the owner's other buckets
//
// A reset by the mailed link proves the address, and clears the account's
// unknown bucket.

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/knowndevice"
	"git.danvics.com/danvics/soloclef/soloclef_api/internal/signintries"
)

// Buckets. The key parts never hold an address: an account is its id, an
// address with no account its keyed hash.
func unknownBucket(subject string) signintries.Bucket {
	return signintries.Bucket{Key: "password:" + subject, Rule: signintries.UnknownPassword}
}

func knownBucket(subject, deviceID string) signintries.Bucket {
	return signintries.Bucket{Key: "password:" + subject + ":d:" + deviceID, Rule: signintries.KnownPassword}
}

func sessionBucket(userID, familyID string) signintries.Bucket {
	return signintries.Bucket{Key: "password:" + userID + ":s:" + familyID, Rule: signintries.KnownPassword}
}

// signInBucket is the bucket a sign-in form's try counts in: the known
// bucket when token proves this account's earlier sign-in on the device.
func (r Routes) signInBucket(accountID, token string) signintries.Bucket {
	if device, ok := r.Devices.KnownFor(token, accountID, r.now()); ok {
		return knownBucket(accountID, device)
	}
	return unknownBucket(accountID)
}

// beginTry counts the try, or writes the refusal and answers false: the
// wait, or 503 when the counter cannot be reached (never let through
// uncounted). A deployment without a counter is a wiring mistake, said as
// a 500 rather than quietly counting nothing.
func (r Routes) beginTry(response http.ResponseWriter, request *http.Request, bucket signintries.Bucket) (*signintries.Try, bool) {
	if r.Tries.Store == nil {
		r.fail(response, request, "the sign-in routes have no try counter", nil)
		return nil, false
	}
	try, err := r.Tries.Begin(request.Context(), bucket)
	var wait *signintries.WaitError
	switch {
	case errors.As(err, &wait):
		r.refuseWait(response, request, wait)
		return nil, false
	case err != nil:
		r.Logger.WarnContext(request.Context(), "a password try could not be counted", "error", err.Error())
		r.refuse(response, request, http.StatusServiceUnavailable, "Signing in is unavailable right now. Try again in a minute.")
		return nil, false
	}
	return try, true
}

// wrongTry records a wrong password and writes the refusal: the route's
// own (status, message) while the try earns no wait, else the wait.
func (r Routes) wrongTry(response http.ResponseWriter, request *http.Request, try *signintries.Try, status int, message string) {
	var wait *signintries.WaitError
	if errors.As(try.Wrong(request.Context()), &wait) {
		r.refuseWait(response, request, wait)
		return
	}
	r.refuse(response, request, status, message)
}

// refuseWait is the 429 with the wait in words and in Retry-After.
func (r Routes) refuseWait(response http.ResponseWriter, request *http.Request, wait *signintries.WaitError) {
	response.Header().Set("Retry-After", strconv.FormatInt(int64((wait.For+time.Second-1)/time.Second), 10))
	r.refuse(response, request, http.StatusTooManyRequests, wait.Error())
}

// knownDeviceFor is the token a completed sign-in leaves on the device: the
// presented one with this account added, or a new one. A failure (no
// randomness) costs only the known-device leniency, never the sign-in.
func (r Routes) knownDeviceFor(ctx context.Context, presented, userID string) string {
	token, err := r.Devices.Add(presented, userID, r.now())
	if err != nil {
		r.Logger.WarnContext(ctx, "a known-device token could not be made", "error", err.Error())
		return ""
	}
	return token
}

// presentedKnownDevice is the web app's known-device cookie, or nothing.
func presentedKnownDevice(request *http.Request) string {
	if cookie, err := request.Cookie(knowndevice.CookieName); err == nil {
		return cookie.Value
	}
	return ""
}
