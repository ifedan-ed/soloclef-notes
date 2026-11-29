// Package knowndevice is the signed proof that a browser or phone has
// completed a sign-in to an account before: what lets the per-account count
// of wrong passwords (internal/signintries) keep the owner's own devices
// apart from a stranger's, so a stranger guessing cannot lock the owner out
// of the laptop or phone they always use.
//
// # The token
//
// One token per device, holding a random 128-bit device id and the accounts
// that completed a sign-in on it (at most MaxAccounts, newest first), each
// with the day it was added. The web app keeps it in an HttpOnly cookie
// (CookieName); the phone app is handed it in the sign-in's answer and sends
// it back with its next password sign-in.
//
//	token = base64url(body) "." base64url(HMAC-SHA256(macKey, "soloclef known-device v1|" + body))
//	body  = 0x01 | device id (16) | n (1) | n × (account tag (16) | day (4, big-endian, days since 1970))
//
// An account appears only as its tag, HMAC-SHA256(tagKey, "account|" + id)
// cut to 16 bytes: no address, no name, no raw id, so the cookie says nothing
// about who uses the device to anyone who reads it, and a tag cannot be
// computed without the server's key. An entry is good for Lifetime (400
// days, the longest a browser keeps a cookie) from its day.
//
// Anything that fails -- a bad signature, a tampered or truncated body, an
// entry too old, no entry for this account -- simply makes the device
// unknown for this account. It is never an error the person sees: the worst
// a broken token does is count the try in the stricter bucket.
//
// # The key
//
// Both keys are derived (HKDF-SHA256, info "soloclef known-device v1") from
// the API's session secret, the one that already signs every access token.
// A separate setting would be one more secret to deploy for no gain: HKDF
// with its own label makes keys that are independent of the access tokens'
// for every practical purpose. Rotating the session secret makes every
// device unknown again, which is the right outcome of a rotation.
package knowndevice

import (
	"bytes"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

const (
	// CookieName is the web app's cookie. It is not soloclef_session or
	// soloclef_refresh, so the proxy's "has a session" rule never matches it.
	CookieName = "soloclef_known_device"
	// Lifetime is how long one account's entry stays good, and the cookie's
	// Max-Age: 400 days, the longest a browser keeps a cookie.
	Lifetime = 400 * 24 * time.Hour
	// MaxAccounts bounds the token (a shared family laptop), newest kept.
	MaxAccounts = 5

	version    = 1
	idSize     = 16
	tagSize    = 16
	entrySize  = tagSize + 4
	headerSize = 1 + idSize + 1
	macLabel   = "soloclef known-device v1|"
)

// Keys are the two keys: one signs a token, one makes account tags.
type Keys struct {
	mac, tag []byte
}

// NewKeys derives the keys from the API's session secret.
func NewKeys(sessionSecret string) (Keys, error) {
	if sessionSecret == "" {
		return Keys{}, errors.New("known devices need the session secret")
	}
	material, err := hkdf.Key(sha256.New, []byte(sessionSecret), nil, "soloclef known-device v1", 64)
	if err != nil {
		return Keys{}, err
	}
	return Keys{mac: material[:32], tag: material[32:]}, nil
}

// entry is one account the device signed in to.
type entry struct {
	tag [tagSize]byte
	day uint32
}

// AddressTag names an address that has no account, for the try counter's
// key: a keyed hash of the address as the sign-in query matches it (trimmed,
// lower case), so Valkey never holds an address, and nobody without the key
// can turn a key back into one by trying a list of addresses.
func (k Keys) AddressTag(address string) string {
	mac := hmac.New(sha256.New, k.tag)
	mac.Write([]byte("address|" + strings.ToLower(strings.TrimSpace(address))))
	return "addr-" + hex.EncodeToString(mac.Sum(nil)[:tagSize])
}

// Device is a verified token: its id, and the accounts it may claim.
type Device struct {
	id      [idSize]byte
	entries []entry
}

// ID is the device's id as text, for the known bucket's key.
func (d Device) ID() string { return hex.EncodeToString(d.id[:]) }

func (k Keys) tagOf(accountID string) [tagSize]byte {
	mac := hmac.New(sha256.New, k.tag)
	mac.Write([]byte("account|" + accountID))
	var tag [tagSize]byte
	copy(tag[:], mac.Sum(nil))
	return tag
}

func (k Keys) sign(body []byte) []byte {
	mac := hmac.New(sha256.New, k.mac)
	mac.Write([]byte(macLabel))
	mac.Write(body)
	return mac.Sum(nil)
}

func day(t time.Time) uint32 { return uint32(t.Unix() / 86400) }

// Read verifies a token. ok is false for anything that is not a token this
// server signed, whole and unaltered.
func (k Keys) Read(token string) (Device, bool) {
	encodedBody, encodedMAC, found := strings.Cut(token, ".")
	if !found || len(token) > 512 {
		return Device{}, false
	}
	body, err := base64.RawURLEncoding.DecodeString(encodedBody)
	if err != nil {
		return Device{}, false
	}
	mac, err := base64.RawURLEncoding.DecodeString(encodedMAC)
	if err != nil || !hmac.Equal(mac, k.sign(body)) {
		return Device{}, false
	}
	if len(body) < headerSize || body[0] != version {
		return Device{}, false
	}
	n := int(body[1+idSize])
	if n > MaxAccounts || len(body) != headerSize+n*entrySize {
		return Device{}, false
	}
	var d Device
	copy(d.id[:], body[1:1+idSize])
	for i := 0; i < n; i++ {
		at := headerSize + i*entrySize
		var e entry
		copy(e.tag[:], body[at:at+tagSize])
		e.day = binary.BigEndian.Uint32(body[at+tagSize : at+entrySize])
		d.entries = append(d.entries, e)
	}
	return d, true
}

// KnownFor answers the device id when token proves a completed sign-in to
// accountID within Lifetime, else ok false. The comparison of tags is in
// constant time, as the signature's is.
func (k Keys) KnownFor(token, accountID string, now time.Time) (deviceID string, ok bool) {
	if token == "" || accountID == "" {
		return "", false
	}
	d, valid := k.Read(token)
	if !valid {
		return "", false
	}
	want, oldest := k.tagOf(accountID), oldestDay(now)
	for _, e := range d.entries {
		if hmac.Equal(e.tag[:], want[:]) && e.day >= oldest {
			return d.ID(), true
		}
	}
	return "", false
}

func oldestDay(now time.Time) uint32 { return day(now.Add(-Lifetime)) }

// Add answers the token after a completed sign-in to accountID: the device
// of the token given, if it is a good one, else a new device; this account
// first with today's day; the others it held kept while still good, at most
// MaxAccounts in all.
func (k Keys) Add(token, accountID string, now time.Time) (string, error) {
	d, valid := k.Read(token)
	if !valid {
		d = Device{}
		if _, err := rand.Read(d.id[:]); err != nil {
			return "", err
		}
	}
	tag, oldest := k.tagOf(accountID), oldestDay(now)
	kept := []entry{{tag: tag, day: day(now)}}
	for _, e := range d.entries {
		if len(kept) == MaxAccounts {
			break
		}
		if e.day >= oldest && !bytes.Equal(e.tag[:], tag[:]) {
			kept = append(kept, e)
		}
	}
	body := make([]byte, 0, headerSize+len(kept)*entrySize)
	body = append(body, version)
	body = append(body, d.id[:]...)
	body = append(body, byte(len(kept)))
	for _, e := range kept {
		body = append(body, e.tag[:]...)
		body = binary.BigEndian.AppendUint32(body, e.day)
	}
	return base64.RawURLEncoding.EncodeToString(body) + "." + base64.RawURLEncoding.EncodeToString(k.sign(body)), nil
}
