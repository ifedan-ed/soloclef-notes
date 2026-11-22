// Package database opens this service's connection pool.
//
// The pool is capped by configuration (SOLOCLEF_API_DATABASE_MAX_CONNECTIONS,
// each replica's share). In the Compose stack the URL names pgbouncer, which
// lends a few dozen Postgres backends to every replica, the indexer and the
// worker a transaction at a time, so the cap bounds this replica's client
// connections to pgbouncer rather than Postgres's processes. Pointed straight
// at Postgres, the caps of every replica and service add up against its
// max_connections. Nothing here may depend on a session lasting longer than
// a transaction (LISTEN, a session advisory lock, a plain SET), because
// through pgbouncer the next statement may run on another backend.
package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Open returns a pool that has answered one query, so a bad URL or an
// unreachable database fails at startup rather than on the first request.
func Open(ctx context.Context, url string, maxConnections int32) (*pgxpool.Pool, error) {
	settings, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("database url: %w", err)
	}
	settings.MaxConns = maxConnections

	pool, err := pgxpool.NewWithConfig(ctx, settings)
	if err != nil {
		return nil, fmt.Errorf("database pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("database unreachable: %w", err)
	}
	return pool, nil
}
