package storage

import (
	"context"
	"strings"

	"go-auction-scraper/internal/domain"
)

// NewRepository selects PostgreSQL when databaseURL is provided, otherwise falls back to local SQLite.
func NewRepository(ctx context.Context, databaseURL, sqlitePath string) (domain.LeadRepository, string, error) {
	if strings.TrimSpace(databaseURL) != "" {
		repo, err := NewPostgresRepo(ctx, databaseURL)
		return repo, "postgres", err
	}

	repo, err := NewSQLiteRepo(ctx, sqlitePath)
	return repo, "sqlite", err
}
