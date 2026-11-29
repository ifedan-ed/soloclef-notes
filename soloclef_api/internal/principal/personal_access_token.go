package principal

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
)

// TokenPrefix opens every API key. A credential starting with it is an API
// key and is never tried as a session token. Changing it retires every key
// already issued: a key with another prefix is tried as a session token and
// refused, so its owner must make a new one.
const TokenPrefix = "sc_pat_"

// LastUsedThrottle is how often last_used_at is written: only
// written once every ten minutes per token, so a polled route does not turn
// every read into a write.
const LastUsedThrottle = 10 * time.Minute

// HashToken is the stored form of a key: the hex sha256 of the
// token text, so the token itself is never in the database or in a log.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func isPersonalAccessToken(credential string) bool {
	return strings.HasPrefix(credential, TokenPrefix)
}

// PersonalAccessTokenOwner is a live API key and the account it acts as.
type PersonalAccessTokenOwner struct {
	TokenID    int64
	UserID     string
	LastUsedAt time.Time
	// APIAccessEnabled is the account's switch, read with the key so the
	// check costs no query of its own.
	APIAccessEnabled bool
	// Access and Tools are the key's scope, read on the same row.
	Access string
	Tools  []string
}

// NeedsLastUsedTouch reports whether last_used_at is due to be written
// (LastUsedThrottle).
func (o PersonalAccessTokenOwner) NeedsLastUsedTouch(now time.Time) bool {
	return o.LastUsedAt.IsZero() || now.Sub(o.LastUsedAt) >= LastUsedThrottle
}
