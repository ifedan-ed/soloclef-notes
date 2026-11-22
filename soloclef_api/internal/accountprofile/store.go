package accountprofile

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrAccountGone is the caller's own row not being there.
//
// It is unreachable behind the gate — internal/principal has just read that
// row to decide the account is active — so it is a failure and not a 404.
var ErrAccountGone = errors.New("accountprofile: the caller's own account row is gone")

// Store reads the caller's own profile. The writes are free functions taking
// the transaction, as every other slice's are.
type Store struct {
	Pool *pgxpool.Pool
}

// Profile is get_current_user_profile's row.
func (s Store) Profile(ctx context.Context, userID string) (Profile, error) {
	row, err := New(s.Pool).AccountProfile(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Profile{}, ErrAccountGone
	}
	if err != nil {
		return Profile{}, err
	}
	return Profile{
		ID:          row.ID,
		Email:       row.Email,
		Active:      row.IsActive,
		Superuser:   row.IsSuperuser,
		Verified:    row.IsVerified,
		DisplayName: row.DisplayName,
		AvatarURL:   row.AvatarUrl,
	}, nil
}

// ProfileIn reads the same row on a write's own transaction, which is what the
// update needs: it answers with the row it has just updated, so the read and
// the write are one transaction.
func ProfileIn(ctx context.Context, tx pgx.Tx, userID string) (Profile, error) {
	row, err := New(tx).AccountProfile(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Profile{}, ErrAccountGone
	}
	if err != nil {
		return Profile{}, err
	}
	return Profile{
		ID:          row.ID,
		Email:       row.Email,
		Active:      row.IsActive,
		Superuser:   row.IsSuperuser,
		Verified:    row.IsVerified,
		DisplayName: row.DisplayName,
		AvatarURL:   row.AvatarUrl,
	}, nil
}

// Update writes the columns the body mentioned and nothing else, and answers
// with the row as it then stands.
func Update(ctx context.Context, tx pgx.Tx, userID string, changes Changes) (Profile, error) {
	row, err := New(tx).UpdateAccountProfile(ctx, UpdateAccountProfileParams{
		SetDisplayName: changes.DisplayName.Present,
		DisplayName:    changes.DisplayName.Value,
		SetAvatarUrl:   changes.AvatarURL.Present,
		AvatarUrl:      changes.AvatarURL.Value,
		ID:             userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Profile{}, ErrAccountGone
	}
	if err != nil {
		return Profile{}, err
	}
	return Profile{
		ID:          row.ID,
		Email:       row.Email,
		Active:      row.IsActive,
		Superuser:   row.IsSuperuser,
		Verified:    row.IsVerified,
		DisplayName: row.DisplayName,
		AvatarURL:   row.AvatarUrl,
	}, nil
}

// LockOut is the delete's first commit: deactivate the account and end every
// sign-in it has.
//
// Three statements in one transaction, so an account is never left
// deactivated with its refresh tokens still live because a second write
// failed (an inactive account is turned away on every credential path
// anyway, but the tokens should not outlive the deletion they belong to).
func LockOut(ctx context.Context, tx pgx.Tx, userID string, at time.Time) error {
	queries := New(tx)
	if err := queries.DeactivateAccount(ctx, userID); err != nil {
		return err
	}
	if err := queries.RevokeEveryRefreshToken(ctx, RevokeEveryRefreshTokenParams{
		UserID:    userID,
		RevokedAt: &at,
	}); err != nil {
		return err
	}
	return queries.ForgetPushDevices(ctx, userID)
}

// Reactivate is the compensation for an erasure that could not be queued. It
// puts back only `is_active`: the
// refresh tokens stay revoked and the push registrations stay deleted, so the
// account is signed in nowhere and can sign in again.
func Reactivate(ctx context.Context, tx pgx.Tx, userID string) error {
	return New(tx).ReactivateAccount(ctx, userID)
}
