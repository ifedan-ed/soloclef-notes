package jmapaccounts

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/jmapmail"
)

// What a person, or the model on their behalf, is told about a mailbox
// that cannot be signed in to. Both name the one place it is fixed.
const (
	ReconnectMessage = "This mailbox must be connected again in Settings, Connectors, Mail, with a new app password, before it can be read"
	unreadableSecret = "This mailbox's stored app password can no longer be read; connect it again in Settings, Connectors, Mail"
)

// SignIn turns a stored mailbox into a credential the server accepts.
type SignIn struct {
	Rows   Rows
	Seal   Seal
	Now    func() time.Time
	Logger *slog.Logger
}

// Check reports what is missing.
func (s SignIn) Check() error {
	if s.Rows == nil || !s.Seal.Ready() || s.Now == nil || s.Logger == nil {
		return errors.New("jmapaccounts: SignIn needs Rows, a Seal made by NewSeal, Now and Logger")
	}
	return nil
}

// Credential is the app password of one of the owner's mailboxes, and the
// mailbox. ErrNoAccount is a mailbox that is not the owner's; a
// *jmapmail.Failure with SignIn set is one to be reconnected, worded for
// its owner.
func (s SignIn) Credential(ctx context.Context, ownerID, accountID string) (Account, jmapmail.Credential, error) {
	row, err := s.Rows.account(ctx, ownerID, accountID)
	if err != nil {
		return Account{}, jmapmail.Credential{}, err
	}
	// Checked before the seal is opened: a row marked to reconnect may be
	// one whose credential is not a password at all (see Secrets).
	if row.NeedsReconnect {
		return row.Account, jmapmail.Credential{}, &jmapmail.Failure{Message: ReconnectMessage, SignIn: true}
	}
	secrets, err := s.Seal.open(ownerID, row.Sealed)
	if err != nil || secrets.Password == "" {
		return row.Account, jmapmail.Credential{}, &jmapmail.Failure{Message: unreadableSecret, SignIn: true}
	}
	return row.Account, jmapmail.Credential{Username: row.Username, Password: secrets.Password}, nil
}
