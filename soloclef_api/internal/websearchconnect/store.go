package websearchconnect

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/keychoice"
)

// Store is Rows over the pool.
type Store struct {
	Pool *pgxpool.Pool
}

func text(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// connected is a row as the package reads it. A stored choice that is not
// one of the two is refused by the table's check, so it is an error here
// rather than a guess.
func connected(provider, mask string, project *string, uses string, at time.Time) (Connected, error) {
	choice, err := keychoice.Parse(uses)
	if err != nil {
		return Connected{}, err
	}
	return Connected{Provider: provider, KeyMask: mask, ProjectID: text(project), Uses: choice, ConnectedAt: at}, nil
}

func (s Store) Connections(ctx context.Context, ownerID string) ([]Connected, error) {
	rows, err := New(s.Pool).ConnectionsOfOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	list := make([]Connected, len(rows))
	for index, row := range rows {
		if list[index], err = connected(row.Provider, row.KeyMask, row.ProjectID, row.Uses, row.UpdatedAt); err != nil {
			return nil, err
		}
	}
	return list, nil
}

func (s Store) Connect(ctx context.Context, ownerID, provider, sealedKey, keyMask, projectID string) (Connected, error) {
	var project *string
	if projectID != "" {
		project = &projectID
	}
	row, err := New(s.Pool).Connect(ctx, ConnectParams{UserID: ownerID, Provider: provider, ApiKey: sealedKey, KeyMask: keyMask, ProjectID: project})
	if err != nil {
		return Connected{}, err
	}
	return connected(row.Provider, row.KeyMask, row.ProjectID, row.Uses, row.UpdatedAt)
}

func (s Store) Choose(ctx context.Context, ownerID, provider string, uses keychoice.Uses) (Connected, bool, error) {
	row, err := New(s.Pool).Choose(ctx, ChooseParams{UserID: ownerID, Provider: provider, Uses: string(uses)})
	if errors.Is(err, pgx.ErrNoRows) {
		return Connected{}, false, nil
	}
	if err != nil {
		return Connected{}, false, err
	}
	chosen, err := connected(row.Provider, row.KeyMask, row.ProjectID, row.Uses, row.UpdatedAt)
	return chosen, err == nil, err
}

func (s Store) Disconnect(ctx context.Context, ownerID, provider string) (bool, error) {
	removed, err := New(s.Pool).Disconnect(ctx, DisconnectParams{UserID: ownerID, Provider: provider})
	return removed > 0, err
}
