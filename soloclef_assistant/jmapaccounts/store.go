package jmapaccounts

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Rows is an account's JMAP mailboxes in the database. Every method takes
// the owner, and every statement names it (queries.sql).
type Rows interface {
	// Accounts is the owner's mailboxes, oldest first.
	Accounts(ctx context.Context, ownerID string) ([]Account, error)
	// account is one mailbox with its sealed credentials, or ErrNoAccount.
	account(ctx context.Context, ownerID, accountID string) (stored, error)
	// MarkReconnect flags a mailbox whose password the server refused.
	MarkReconnect(ctx context.Context, ownerID, accountID string) error
	// RecordTest records a test: failure "" is a pass, which also records
	// canSend; a failure leaves what the last pass found. It returns the
	// time recorded, or ErrNoAccount.
	RecordTest(ctx context.Context, ownerID, accountID, failure string, canSend *bool) (time.Time, error)
	// Save connects a mailbox, or connects one again: the owner's mailbox
	// of the same user on the same server is replaced in place (its id and
	// added date kept).
	Save(ctx context.Context, ownerID string, mailbox NewMailbox) (Account, error)
	// Remove deletes a mailbox, its drafts with it; ErrNoAccount when
	// there was none.
	Remove(ctx context.Context, ownerID, accountID string) error
}

// NewMailbox is a mailbox being connected, its app password already sealed.
type NewMailbox struct {
	// Label is what the person called it; "" keeps a reconnected
	// mailbox's label, and names a new one by its username.
	Label     string
	ServerURL string
	Username  string
	Sealed    string
	CanSend   bool
}

// Store is Rows over the pool.
type Store struct {
	Pool *pgxpool.Pool
}

func (s Store) Accounts(ctx context.Context, ownerID string) ([]Account, error) {
	rows, err := New(s.Pool).AccountsOfOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	out := make([]Account, 0, len(rows))
	for _, row := range rows {
		out = append(out, Account{ID: row.ID, Label: row.Label, ServerURL: row.ServerUrl, Username: row.Username,
			CanSend: row.CanSend, NeedsReconnect: row.NeedsReconnect, LastTested: when(row.LastTestedAt),
			LastTestError: text(row.LastTestError), CreatedAt: row.CreatedAt})
	}
	return out, nil
}

// text and when read a nullable column as its zero value.
func text(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func when(value *time.Time) time.Time {
	if value == nil {
		return time.Time{}
	}
	return *value
}

// fromRow is a full row, from any of the queries that select one (sqlc
// gives each its own type with the same fields).
func fromRow(row AccountOfOwnerRow) stored {
	return stored{
		Account: Account{ID: row.ID, Label: row.Label, ServerURL: row.ServerUrl, Username: row.Username,
			CanSend: row.CanSend, NeedsReconnect: row.NeedsReconnect, LastTested: when(row.LastTestedAt),
			LastTestError: text(row.LastTestError), CreatedAt: row.CreatedAt},
		Sealed: row.Credentials,
	}
}

// isUUID guards an id before it reaches a uuid column: a string that is
// not one would fail the statement, and it is simply not a mailbox.
func isUUID(text string) bool {
	if len(text) != 36 {
		return false
	}
	for index, r := range text {
		switch {
		case index == 8 || index == 13 || index == 18 || index == 23:
			if r != '-' {
				return false
			}
		case !('0' <= r && r <= '9' || 'a' <= r && r <= 'f' || 'A' <= r && r <= 'F'):
			return false
		}
	}
	return true
}

func (s Store) account(ctx context.Context, ownerID, accountID string) (stored, error) {
	if !isUUID(accountID) {
		return stored{}, ErrNoAccount
	}
	row, err := New(s.Pool).AccountOfOwner(ctx, AccountOfOwnerParams{ID: accountID, UserID: ownerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return stored{}, ErrNoAccount
	}
	if err != nil {
		return stored{}, err
	}
	return fromRow(row), nil
}

func (s Store) MarkReconnect(ctx context.Context, ownerID, accountID string) error {
	_, err := New(s.Pool).MarkReconnect(ctx, MarkReconnectParams{ID: accountID, UserID: ownerID})
	return err
}

func (s Store) RecordTest(ctx context.Context, ownerID, accountID, failure string, canSend *bool) (time.Time, error) {
	if !isUUID(accountID) {
		return time.Time{}, ErrNoAccount
	}
	tested, err := New(s.Pool).RecordTest(ctx, RecordTestParams{LastTestError: optional(failure), CanSend: canSend,
		ID: accountID, UserID: ownerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, ErrNoAccount
	}
	return when(tested), err
}

// errOwnerGone is a save for an account removed meanwhile.
var errOwnerGone = errors.New("jmapaccounts: the account is no longer there")

func optional(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

func (s Store) Save(ctx context.Context, ownerID string, mailbox NewMailbox) (Account, error) {
	var saved Account
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		queries := New(tx)
		// The owner's row is the lock: two connects of one mailbox at once
		// queue, and the second replaces the first instead of failing on
		// the unique constraint.
		if _, err := queries.LockOwner(ctx, ownerID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errOwnerGone
			}
			return err
		}
		held, err := queries.MailboxOfOwnerByAddress(ctx, MailboxOfOwnerByAddressParams{
			UserID: ownerID, ServerUrl: mailbox.ServerURL, Username: mailbox.Username})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			id, err := newUUID()
			if err != nil {
				return err
			}
			label := mailbox.Label
			if label == "" {
				label = mailbox.Username
			}
			created, err := queries.InsertAccount(ctx, InsertAccountParams{
				ID: id, UserID: ownerID, Label: label, ServerUrl: mailbox.ServerURL, Username: mailbox.Username,
				Credentials: mailbox.Sealed, CanSend: mailbox.CanSend,
			})
			if err != nil {
				return err
			}
			saved = Account{ID: id, Label: label, ServerURL: mailbox.ServerURL, Username: mailbox.Username,
				CanSend: mailbox.CanSend, LastTested: when(created.LastTestedAt), CreatedAt: created.CreatedAt}
			return nil
		case err != nil:
			return err
		}
		old := fromRow(AccountOfOwnerRow(held))
		tested, err := queries.ReplaceAccount(ctx, ReplaceAccountParams{
			Label: optional(mailbox.Label), Credentials: mailbox.Sealed, CanSend: mailbox.CanSend, ID: old.ID, UserID: ownerID,
		})
		if err != nil {
			return err
		}
		saved = old.Account
		if mailbox.Label != "" {
			saved.Label = mailbox.Label
		}
		saved.CanSend, saved.NeedsReconnect = mailbox.CanSend, false
		saved.LastTested, saved.LastTestError = when(tested), ""
		return nil
	})
	if err != nil {
		return Account{}, err
	}
	return saved, nil
}

func (s Store) Remove(ctx context.Context, ownerID, accountID string) error {
	if !isUUID(accountID) {
		return ErrNoAccount
	}
	removed, err := New(s.Pool).DeleteAccountOfOwner(ctx, DeleteAccountOfOwnerParams{ID: accountID, UserID: ownerID})
	if err != nil {
		return err
	}
	if removed == 0 {
		return ErrNoAccount
	}
	return nil
}

// newUUID is a random UUID (version 4), made here and not by the column's
// default so the row's id is known before it is written.
func newUUID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	raw[6] = raw[6]&0x0f | 0x40
	raw[8] = raw[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16]), nil
}
