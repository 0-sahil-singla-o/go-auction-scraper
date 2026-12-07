package storage

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// PostgresRepo implements domain.LeadRepository backed by PostgreSQL (e.g. Neon or Supabase).
type PostgresRepo struct {
	db *sql.DB
}

// NewPostgresRepo connects to PostgreSQL, verifies connectivity, and ensures schema/indexes exist.
func NewPostgresRepo(ctx context.Context, databaseURL string) (*PostgresRepo, error) {
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}

	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	repo := &PostgresRepo{db: db}
	if err := repo.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return repo, nil
}

// Close closes the underlying PostgreSQL connection pool.
func (r *PostgresRepo) Close() error {
	if r.db == nil {
		return nil
	}
	return r.db.Close()
}
