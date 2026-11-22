package websearchconnect

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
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

func (s Store) Connections(ctx context.Context, ownerID string) ([]Connected, error) {
	rows, err := New(s.Pool).ConnectionsOfOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	connected := make([]Connected, len(rows))
	for index, row := range rows {
		connected[index] = Connected{Provider: row.Provider, KeyMask: row.KeyMask, ProjectID: text(row.ProjectID), ConnectedAt: row.UpdatedAt}
	}
	return connected, nil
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
	return Connected{Provider: row.Provider, KeyMask: row.KeyMask, ProjectID: text(row.ProjectID), ConnectedAt: row.UpdatedAt}, nil
}

func (s Store) Disconnect(ctx context.Context, ownerID, provider string) (bool, error) {
	removed, err := New(s.Pool).Disconnect(ctx, DisconnectParams{UserID: ownerID, Provider: provider})
	return removed > 0, err
}
