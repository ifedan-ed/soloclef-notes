package jmapaccounts

import (
	"context"
	"errors"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/jmapmail"
)

// Connecting and disconnecting a mailbox: what the API's routes do with
// what a person typed. A connect signs in first and stores nothing that did
// not.

// ConnectAppPassword connects a mailbox with an app password: it signs in
// to the server's session (/.well-known/jmap on the address typed) with it,
// and only then seals and stores it. A *jmapmail.Failure is the server's
// answer in words for the person.
//
// The password goes to the typed address only. A session that names
// another origin as the server's own is refused with that origin in the
// message (jmapmail.Session), so the person retypes it: following the
// session's word would send the password to a host nobody typed.
//
// A mailbox already connected (same server, same username) is connected
// again in place: its id, its drafts and its added date stay.
func (m *Mail) ConnectAppPassword(ctx context.Context, ownerID, label, serverURL, username, password string) (Account, error) {
	origin, err := jmapmail.Origin(serverURL)
	if err != nil {
		return Account{}, &jmapmail.Failure{Message: "The server's address must be an https address, such as https://mail.example.org"}
	}
	credential := jmapmail.Credential{Username: username, Password: password}
	session, err := m.Client.Session(ctx, origin, credential)
	if err != nil {
		return Account{}, err
	}
	sealed, err := m.SignIn.Seal.Close(ownerID, Secrets{Password: password})
	if err != nil {
		return Account{}, err
	}
	account, err := m.SignIn.Rows.Save(ctx, ownerID, NewMailbox{Label: label, ServerURL: origin, Username: username,
		Sealed: sealed, CanSend: session.CanSend})
	if err != nil {
		return Account{}, err
	}
	// A reconnect replaced the credential a cached session was found with.
	// The cache is keyed by the credential, so nothing stale is reused, but
	// the old entry is dropped now rather than left to age out.
	m.forgetSessions()
	return account, nil
}

// Disconnect removes a mailbox and its drafts with it. The app password
// stays valid at the server until its owner deletes it there: revoking one
// takes an account-management scope this app never asks for.
func (m *Mail) Disconnect(ctx context.Context, ownerID, accountID string) error {
	if err := m.SignIn.Rows.Remove(ctx, ownerID, accountID); err != nil {
		return err
	}
	m.forgetSessions()
	return nil
}

// forgetSessions drops the session cache whole. An entry is keyed by a hash
// of its credential, which a removed or replaced row no longer gives, so it
// cannot be found to drop alone; starting again costs each mailbox one
// session lookup.
func (m *Mail) forgetSessions() {
	m.mu.Lock()
	m.sessions = nil
	m.mu.Unlock()
}

// IsNoAccount reports whether err is a mailbox that is not the owner's.
func IsNoAccount(err error) bool { return errors.Is(err, ErrNoAccount) }
