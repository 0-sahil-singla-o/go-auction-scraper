package storage

import (
	"context"
	"fmt"
)

func (r *PostgresRepo) migrate(ctx context.Context) error {
	const schema = `
	CREATE TABLE IF NOT EXISTS foreclosure_leads (
		id BIGSERIAL PRIMARY KEY,
		town TEXT NOT NULL,
		source_url TEXT NOT NULL DEFAULT '',
		docket_number TEXT NOT NULL UNIQUE,
		sale_date TEXT NOT NULL DEFAULT '',
		type_of_sale TEXT NOT NULL DEFAULT '',
		property_address TEXT NOT NULL DEFAULT '',
		normalized_address TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'New',
		notes TEXT NOT NULL DEFAULT '',
		scraped_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);
	CREATE INDEX IF NOT EXISTS idx_foreclosure_leads_norm_addr ON foreclosure_leads(normalized_address);
	CREATE INDEX IF NOT EXISTS idx_foreclosure_leads_scraped_at ON foreclosure_leads(scraped_at DESC);
	CREATE INDEX IF NOT EXISTS idx_foreclosure_leads_status ON foreclosure_leads(status);
	CREATE INDEX IF NOT EXISTS idx_foreclosure_leads_town ON foreclosure_leads(town);
	`
	if _, err := r.db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("run postgres migrations: %w", err)
	}
	return nil
}
