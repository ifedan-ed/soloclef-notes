// Package jmapaccounts keeps the mailboxes an account connected on a JMAP
// server: their rows, their sealed app passwords, and signing in to one.
//
// Two tiers use it. The API connects, lists, tests and removes a mailbox
// (soloclef_api/internal/jmapconnect) and sends a confirmed draft
// (internal/mailconfirm); the chat's mail tools read one in the API and in
// the worker (mailtools). One package, so both tiers mean the same thing by
// "this mailbox must be connected again".
//
// # Credentials
//
// A mailbox signs in with an app password: every JMAP server can issue one,
// and it needs no client registration with the server. The password is
// sealed with AES-256-GCM under a key derived from the deployment's secret
// for this purpose alone and bound to the owner (ownmodels.NewPurposeSeal):
// a ciphertext copied onto another account's row does not open. Nothing in
// this package returns it to a caller that shows things; Account, which
// every list is made of, has no field for it.
//
// # Refusals
//
// A server that refuses the password marks the mailbox to be reconnected;
// nothing reads it again until its owner adds it with a new app password,
// which replaces the row's credentials in place.
package jmapaccounts

import (
	"errors"
	"time"
)

// Account is what may be shown of a mailbox: never a credential or its
// ciphertext.
type Account struct {
	ID             string
	Label          string
	ServerURL      string
	Username       string
	CanSend        bool
	NeedsReconnect bool
	// LastTested is when the mailbox last signed in for a test or a
	// connect (zero: never); LastTestError why that failed ("" a pass).
	LastTested    time.Time
	LastTestError string
	CreatedAt     time.Time
}

// stored is a mailbox's whole row, its app password sealed.
type stored struct {
	Account
	Sealed string
}

// ErrNoAccount is a mailbox that is not the owner's, or is not there. The
// two are one answer, so an id says nothing about other accounts.
var ErrNoAccount = errors.New("jmapaccounts: no such mailbox")
