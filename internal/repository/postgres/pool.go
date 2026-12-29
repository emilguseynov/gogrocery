// Package postgres provides PostgreSQL repositories and connection setup.
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// OpenPool validates the database URL and checks connectivity before returning.
func OpenPool(databaseURL string) (*pgxpool.Pool, error) {
	if databaseURL == "" {
		return nil, errors.New("DATABASE_URL is not set")
	}
	if _, err := pgxpool.ParseConfig(databaseURL); err != nil {
		return nil, errors.New("DATABASE_URL is invalid")
	}

	pool, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		return nil, errors.New("database pool could not be created")
	}

	pingCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, errors.New("database unreachable")
	}
	return pool, nil
}
