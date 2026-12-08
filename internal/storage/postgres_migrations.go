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
		seller_name TEXT NOT NULL DEFAULT '',
		fair_market_value DOUBLE PRECISION NOT NULL DEFAULT 0,
		updated_debt DOUBLE PRECISION NOT NULL DEFAULT 0,
		total_debt DOUBLE PRECISION NOT NULL DEFAULT 0,
		worksheet_equity DOUBLE PRECISION NOT NULL DEFAULT 0,
		subsequent_encumbrances DOUBLE PRECISION NOT NULL DEFAULT 0,
		true_equity DOUBLE PRECISION NOT NULL DEFAULT 0,
		worksheet_date TEXT NOT NULL DEFAULT '',
		pdf_url TEXT NOT NULL DEFAULT '',
		judicial_docket_url TEXT NOT NULL DEFAULT '',
		extraction_method TEXT NOT NULL DEFAULT '',
		ocr_used BOOLEAN NOT NULL DEFAULT FALSE,
		status TEXT NOT NULL DEFAULT 'New',
		notes TEXT NOT NULL DEFAULT '',
		scraped_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);

	ALTER TABLE foreclosure_leads ADD COLUMN IF NOT EXISTS seller_name TEXT NOT NULL DEFAULT '';
	ALTER TABLE foreclosure_leads ADD COLUMN IF NOT EXISTS fair_market_value DOUBLE PRECISION NOT NULL DEFAULT 0;
	ALTER TABLE foreclosure_leads ADD COLUMN IF NOT EXISTS updated_debt DOUBLE PRECISION NOT NULL DEFAULT 0;
	ALTER TABLE foreclosure_leads ADD COLUMN IF NOT EXISTS total_debt DOUBLE PRECISION NOT NULL DEFAULT 0;
	ALTER TABLE foreclosure_leads ADD COLUMN IF NOT EXISTS worksheet_equity DOUBLE PRECISION NOT NULL DEFAULT 0;
	ALTER TABLE foreclosure_leads ADD COLUMN IF NOT EXISTS subsequent_encumbrances DOUBLE PRECISION NOT NULL DEFAULT 0;
	ALTER TABLE foreclosure_leads ADD COLUMN IF NOT EXISTS true_equity DOUBLE PRECISION NOT NULL DEFAULT 0;
	ALTER TABLE foreclosure_leads ADD COLUMN IF NOT EXISTS worksheet_date TEXT NOT NULL DEFAULT '';
	ALTER TABLE foreclosure_leads ADD COLUMN IF NOT EXISTS pdf_url TEXT NOT NULL DEFAULT '';
	ALTER TABLE foreclosure_leads ADD COLUMN IF NOT EXISTS judicial_docket_url TEXT NOT NULL DEFAULT '';
	ALTER TABLE foreclosure_leads ADD COLUMN IF NOT EXISTS extraction_method TEXT NOT NULL DEFAULT '';
	ALTER TABLE foreclosure_leads ADD COLUMN IF NOT EXISTS ocr_used BOOLEAN NOT NULL DEFAULT FALSE;

	CREATE TABLE IF NOT EXISTS evaluated_dockets (
		docket_number TEXT PRIMARY KEY,
		normalized_address TEXT NOT NULL DEFAULT '',
		worksheet_status TEXT NOT NULL,
		true_equity DOUBLE PRECISION NOT NULL DEFAULT 0,
		evaluated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);

	CREATE INDEX IF NOT EXISTS idx_foreclosure_leads_norm_addr ON foreclosure_leads(normalized_address);
	CREATE INDEX IF NOT EXISTS idx_foreclosure_leads_scraped_at ON foreclosure_leads(scraped_at DESC);
	CREATE INDEX IF NOT EXISTS idx_foreclosure_leads_status ON foreclosure_leads(status);
	CREATE INDEX IF NOT EXISTS idx_foreclosure_leads_town ON foreclosure_leads(town);
	CREATE INDEX IF NOT EXISTS idx_foreclosure_leads_true_equity ON foreclosure_leads(true_equity DESC);
	CREATE INDEX IF NOT EXISTS idx_evaluated_dockets_status ON evaluated_dockets(worksheet_status);
	`
	if _, err := r.db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("run postgres migrations: %w", err)
	}
	return nil
}
