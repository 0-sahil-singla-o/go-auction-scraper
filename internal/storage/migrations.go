package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

func (r *SQLiteRepo) migrate(ctx context.Context) error {
	const schema = `
	CREATE TABLE IF NOT EXISTS foreclosure_leads (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		town TEXT NOT NULL,
		source_url TEXT NOT NULL DEFAULT '',
		docket_number TEXT NOT NULL UNIQUE,
		sale_date TEXT NOT NULL DEFAULT '',
		type_of_sale TEXT NOT NULL DEFAULT '',
		property_address TEXT NOT NULL DEFAULT '',
		normalized_address TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'New',
		notes TEXT NOT NULL DEFAULT '',
		scraped_at DATETIME NOT NULL,
		updated_at DATETIME
	);
	`
	if _, err := r.db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("create foreclosure_leads table: %w", err)
	}

	// Non-destructively upgrade any Phase 1 database created before CRM fields existed.
	if err := r.ensureColumns(ctx); err != nil {
		return err
	}

	const indexes = `
	CREATE INDEX IF NOT EXISTS idx_foreclosure_leads_norm_addr ON foreclosure_leads(normalized_address);
	CREATE INDEX IF NOT EXISTS idx_foreclosure_leads_scraped_at ON foreclosure_leads(scraped_at DESC);
	CREATE INDEX IF NOT EXISTS idx_foreclosure_leads_status ON foreclosure_leads(status);
	CREATE INDEX IF NOT EXISTS idx_foreclosure_leads_town ON foreclosure_leads(town);
	`
	if _, err := r.db.ExecContext(ctx, indexes); err != nil {
		return fmt.Errorf("create indexes: %w", err)
	}
	return nil
}

func (r *SQLiteRepo) ensureColumns(ctx context.Context) error {
	rows, err := r.db.QueryContext(ctx, `PRAGMA table_info(foreclosure_leads)`)
	if err != nil {
		return fmt.Errorf("inspect table columns: %w", err)
	}
	defer rows.Close()

	existing := make(map[string]struct{})
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return fmt.Errorf("scan table_info: %w", err)
		}
		existing[strings.ToLower(name)] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate table_info: %w", err)
	}

	migrations := []struct {
		column string
		ddl    string
	}{
		{"status", `ALTER TABLE foreclosure_leads ADD COLUMN status TEXT NOT NULL DEFAULT 'New'`},
		{"notes", `ALTER TABLE foreclosure_leads ADD COLUMN notes TEXT NOT NULL DEFAULT ''`},
		{"updated_at", `ALTER TABLE foreclosure_leads ADD COLUMN updated_at DATETIME`},
	}

	for _, m := range migrations {
		if _, ok := existing[m.column]; ok {
			continue
		}
		if _, err := r.db.ExecContext(ctx, m.ddl); err != nil {
			return fmt.Errorf("add column %s: %w", m.column, err)
		}
	}

	if _, err := r.db.ExecContext(ctx, `UPDATE foreclosure_leads SET updated_at = scraped_at WHERE updated_at IS NULL`); err != nil {
		return fmt.Errorf("backfill updated_at: %w", err)
	}
	return nil
}
