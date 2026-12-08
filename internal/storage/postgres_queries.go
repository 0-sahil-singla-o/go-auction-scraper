package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"go-auction-scraper/internal/domain"

	"github.com/jackc/pgx/v5/pgconn"
)

const pgSelectCols = `
	id, town, source_url, docket_number, sale_date, type_of_sale,
	property_address, normalized_address, seller_name,
	fair_market_value, updated_debt, total_debt, worksheet_equity,
	subsequent_encumbrances, true_equity, worksheet_date, pdf_url,
	judicial_docket_url, extraction_method, ocr_used,
	status, notes, scraped_at, updated_at
`

// LoadExistingCache pre-fetches saved leads and non-expired evaluated dockets into O(1) memory sets.
func (r *PostgresRepo) LoadExistingCache(ctx context.Context, noWorksheetRetryAfter time.Duration) (*domain.ExistingLeadCache, error) {
	cache := domain.NewExistingLeadCache()

	rows, err := r.db.QueryContext(ctx, `SELECT docket_number, normalized_address FROM foreclosure_leads`)
	if err != nil {
		return nil, fmt.Errorf("query existing leads: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var docket, normAddr string
		if err := rows.Scan(&docket, &normAddr); err != nil {
			return nil, fmt.Errorf("scan existing lead: %w", err)
		}
		addCacheEntry(cache, docket, normAddr)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate existing leads: %w", err)
	}

	evalRows, err := r.db.QueryContext(ctx, `SELECT docket_number, normalized_address, worksheet_status, evaluated_at FROM evaluated_dockets`)
	if err != nil {
		return nil, fmt.Errorf("query evaluated dockets: %w", err)
	}
	defer evalRows.Close()

	cutoff := time.Now().UTC().Add(-noWorksheetRetryAfter)
	for evalRows.Next() {
		var docket, normAddr, wsStatus string
		var evaluatedAt time.Time
		if err := evalRows.Scan(&docket, &normAddr, &wsStatus, &evaluatedAt); err != nil {
			return nil, fmt.Errorf("scan evaluated docket: %w", err)
		}
		if wsStatus == domain.EvalStatusNoWorksheet && noWorksheetRetryAfter > 0 && evaluatedAt.Before(cutoff) {
			continue
		}
		addCacheEntry(cache, docket, normAddr)
	}
	if err := evalRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate evaluated dockets: %w", err)
	}

	return cache, nil
}

// SaveNewLeads inserts qualified leads using batched multi-row INSERTs for minimal WAN round-trips.
func (r *PostgresRepo) SaveNewLeads(ctx context.Context, records []domain.ForeclosureRecord) (int, error) {
	const colsPerRow = 23
	const batchSize = 100

	valid := make([]domain.ForeclosureRecord, 0, len(records))
	for _, rec := range records {
		if domain.CleanDocket(rec.DocketNumber) != "" {
			valid = append(valid, rec)
		}
	}
	if len(valid) == 0 {
		return 0, nil
	}

	totalInserted := 0
	for start := 0; start < len(valid); start += batchSize {
		end := start + batchSize
		if end > len(valid) {
			end = len(valid)
		}
		batch := valid[start:end]

		valueGroups := make([]string, 0, len(batch))
		args := make([]any, 0, len(batch)*colsPerRow)

		for i, rec := range batch {
			docket := domain.CleanDocket(rec.DocketNumber)
			normAddr := rec.NormalizedAddr
			if normAddr == "" {
				normAddr = domain.NormalizeAddress(rec.PropertyAddress)
			}
			scrapedAt := rec.ScrapedAt
			if scrapedAt.IsZero() {
				scrapedAt = time.Now().UTC()
			}

			base := i * colsPerRow
			placeholders := make([]string, colsPerRow)
			for c := 0; c < colsPerRow; c++ {
				placeholders[c] = fmt.Sprintf("$%d", base+c+1)
			}
			valueGroups = append(valueGroups, "("+strings.Join(placeholders, ",")+")")

			args = append(args,
				strings.TrimSpace(rec.Town),
				strings.TrimSpace(rec.SourceURL),
				docket,
				strings.TrimSpace(rec.SaleDate),
				strings.TrimSpace(rec.TypeOfSale),
				strings.TrimSpace(rec.PropertyAddress),
				normAddr,
				strings.TrimSpace(rec.SellerName),
				rec.FairMarketValue,
				rec.UpdatedDebt,
				rec.TotalDebt,
				rec.WorksheetEquity,
				rec.SubsequentEncumbrances,
				rec.TrueEquity,
				strings.TrimSpace(rec.WorksheetDate),
				strings.TrimSpace(rec.PDFURL),
				strings.TrimSpace(rec.JudicialDocketURL),
				strings.TrimSpace(rec.ExtractionMethod),
				rec.OCRUsed,
				domain.NormalizeStatus(rec.Status),
				strings.TrimSpace(rec.Notes),
				scrapedAt.UTC(),
				scrapedAt.UTC(),
			)
		}

		query := fmt.Sprintf(`
			INSERT INTO foreclosure_leads (
				town, source_url, docket_number, sale_date, type_of_sale,
				property_address, normalized_address, seller_name,
				fair_market_value, updated_debt, total_debt, worksheet_equity,
				subsequent_encumbrances, true_equity, worksheet_date, pdf_url,
				judicial_docket_url, extraction_method, ocr_used,
				status, notes, scraped_at, updated_at
			) VALUES %s
			ON CONFLICT (docket_number) DO NOTHING`, strings.Join(valueGroups, ","))

		res, err := r.db.ExecContext(ctx, query, args...)
		if err != nil {
			return 0, fmt.Errorf("batch insert leads: %w", err)
		}
		affected, err := res.RowsAffected()
		if err == nil {
			totalInserted += int(affected)
		}
	}

	return totalInserted, nil
}

// SaveEvaluatedDockets batch-upserts evaluated docket statuses into evaluated_dockets.
func (r *PostgresRepo) SaveEvaluatedDockets(ctx context.Context, evaluated []domain.EvaluatedDocket) error {
	const colsPerRow = 5
	const batchSize = 200

	// Deduplicate by docket number within the batch so ON CONFLICT never hits the same key twice in one statement.
	seen := make(map[string]domain.EvaluatedDocket, len(evaluated))
	order := make([]string, 0, len(evaluated))
	for _, item := range evaluated {
		docket := domain.CleanDocket(item.DocketNumber)
		if docket == "" {
			continue
		}
		item.DocketNumber = docket
		if _, ok := seen[docket]; !ok {
			order = append(order, docket)
		}
		seen[docket] = item
	}
	if len(order) == 0 {
		return nil
	}

	for start := 0; start < len(order); start += batchSize {
		end := start + batchSize
		if end > len(order) {
			end = len(order)
		}
		batchKeys := order[start:end]

		valueGroups := make([]string, 0, len(batchKeys))
		args := make([]any, 0, len(batchKeys)*colsPerRow)
		for i, k := range batchKeys {
			item := seen[k]
			evalAt := item.EvaluatedAt
			if evalAt.IsZero() {
				evalAt = time.Now().UTC()
			}
			base := i * colsPerRow
			valueGroups = append(valueGroups, fmt.Sprintf("($%d,$%d,$%d,$%d,$%d)", base+1, base+2, base+3, base+4, base+5))
			args = append(args, item.DocketNumber, item.NormalizedAddr, item.WorksheetStatus, item.TrueEquity, evalAt.UTC())
		}

		query := fmt.Sprintf(`
			INSERT INTO evaluated_dockets (
				docket_number, normalized_address, worksheet_status, true_equity, evaluated_at
			) VALUES %s
			ON CONFLICT (docket_number) DO UPDATE SET
				normalized_address = EXCLUDED.normalized_address,
				worksheet_status = EXCLUDED.worksheet_status,
				true_equity = EXCLUDED.true_equity,
				evaluated_at = EXCLUDED.evaluated_at`, strings.Join(valueGroups, ","))

		if _, err := r.db.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("batch upsert evaluated dockets: %w", err)
		}
	}
	return nil
}

// ListLeads returns paginated, filtered leads ordered newest-first along with the matching total count.
func (r *PostgresRepo) ListLeads(ctx context.Context, filter domain.LeadFilter) ([]domain.ForeclosureRecord, int, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	whereClause, args := buildPostgresWhereClause(filter)

	limitIdx := len(args) + 1
	offsetIdx := len(args) + 2
	// Single-query pagination with COUNT(*) OVER() avoids an extra WAN round-trip.
	selectQuery := fmt.Sprintf(`
		SELECT %s, COUNT(*) OVER() AS total_count
		FROM foreclosure_leads%s
		ORDER BY id DESC
		LIMIT $%d OFFSET $%d`, pgSelectCols, whereClause, limitIdx, offsetIdx)

	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := r.db.QueryContext(ctx, selectQuery, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list leads: %w", err)
	}
	defer rows.Close()

	leads := make([]domain.ForeclosureRecord, 0, limit)
	total := 0
	for rows.Next() {
		var rec domain.ForeclosureRecord
		var updatedAt sql.NullTime
		if err := rows.Scan(
			&rec.ID,
			&rec.Town,
			&rec.SourceURL,
			&rec.DocketNumber,
			&rec.SaleDate,
			&rec.TypeOfSale,
			&rec.PropertyAddress,
			&rec.NormalizedAddr,
			&rec.SellerName,
			&rec.FairMarketValue,
			&rec.UpdatedDebt,
			&rec.TotalDebt,
			&rec.WorksheetEquity,
			&rec.SubsequentEncumbrances,
			&rec.TrueEquity,
			&rec.WorksheetDate,
			&rec.PDFURL,
			&rec.JudicialDocketURL,
			&rec.ExtractionMethod,
			&rec.OCRUsed,
			&rec.Status,
			&rec.Notes,
			&rec.ScrapedAt,
			&updatedAt,
			&total,
		); err != nil {
			return nil, 0, fmt.Errorf("scan lead row: %w", err)
		}
		if updatedAt.Valid {
			rec.UpdatedAt = updatedAt.Time
		} else {
			rec.UpdatedAt = rec.ScrapedAt
		}
		leads = append(leads, rec)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate lead rows: %w", err)
	}

	// If offset exceeded total rows, COUNT(*) OVER() returned 0 rows; query exact count cleanly.
	if len(leads) == 0 && offset > 0 {
		countQuery := `SELECT COUNT(*) FROM foreclosure_leads` + whereClause
		if err := r.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
			return nil, 0, fmt.Errorf("count leads: %w", err)
		}
	}

	return leads, total, nil
}

// GetLeadByID fetches a single lead by primary key.
func (r *PostgresRepo) GetLeadByID(ctx context.Context, id int64) (domain.ForeclosureRecord, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+pgSelectCols+` FROM foreclosure_leads WHERE id = $1`, id)

	rec, err := scanLeadRow(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ForeclosureRecord{}, domain.ErrLeadNotFound
		}
		return domain.ForeclosureRecord{}, fmt.Errorf("get lead %d: %w", id, err)
	}
	return rec, nil
}

// CreateLead inserts a single manually added lead and returns the stored record in 1 round-trip.
func (r *PostgresRepo) CreateLead(ctx context.Context, record domain.ForeclosureRecord) (domain.ForeclosureRecord, error) {
	docket := domain.CleanDocket(record.DocketNumber)
	address := strings.TrimSpace(record.PropertyAddress)
	if docket == "" || address == "" {
		return domain.ForeclosureRecord{}, domain.ErrInvalidLead
	}

	now := time.Now().UTC()
	status := domain.NormalizeStatus(record.Status)
	normAddr := domain.NormalizeAddress(address)
	trueEquity := record.TrueEquity
	if trueEquity == 0 && (record.WorksheetEquity != 0 || record.SubsequentEncumbrances != 0) {
		trueEquity = record.WorksheetEquity - record.SubsequentEncumbrances
	}

	row := r.db.QueryRowContext(ctx, `
		INSERT INTO foreclosure_leads (
			town, source_url, docket_number, sale_date, type_of_sale,
			property_address, normalized_address, seller_name,
			fair_market_value, updated_debt, total_debt, worksheet_equity,
			subsequent_encumbrances, true_equity, worksheet_date, pdf_url,
			judicial_docket_url, extraction_method, ocr_used,
			status, notes, scraped_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23
		) RETURNING `+pgSelectCols,
		strings.TrimSpace(record.Town),
		strings.TrimSpace(record.SourceURL),
		docket,
		strings.TrimSpace(record.SaleDate),
		strings.TrimSpace(record.TypeOfSale),
		address,
		normAddr,
		strings.TrimSpace(record.SellerName),
		record.FairMarketValue,
		record.UpdatedDebt,
		record.TotalDebt,
		record.WorksheetEquity,
		record.SubsequentEncumbrances,
		trueEquity,
		strings.TrimSpace(record.WorksheetDate),
		strings.TrimSpace(record.PDFURL),
		strings.TrimSpace(record.JudicialDocketURL),
		strings.TrimSpace(record.ExtractionMethod),
		record.OCRUsed,
		status,
		strings.TrimSpace(record.Notes),
		now,
		now,
	)

	created, err := scanLeadRow(row)
	if err != nil {
		if isPostgresUniqueViolation(err) {
			return domain.ForeclosureRecord{}, domain.ErrDuplicateDocket
		}
		return domain.ForeclosureRecord{}, fmt.Errorf("create lead: %w", err)
	}
	return created, nil
}

// UpdateLead updates editable fields on an existing lead and returns the updated row in 1 round-trip.
func (r *PostgresRepo) UpdateLead(ctx context.Context, id int64, record domain.ForeclosureRecord) (domain.ForeclosureRecord, error) {
	docket := domain.CleanDocket(record.DocketNumber)
	address := strings.TrimSpace(record.PropertyAddress)
	if docket == "" || address == "" {
		return domain.ForeclosureRecord{}, domain.ErrInvalidLead
	}

	now := time.Now().UTC()
	status := domain.NormalizeStatus(record.Status)
	normAddr := domain.NormalizeAddress(address)
	trueEquity := record.TrueEquity
	if trueEquity == 0 && (record.WorksheetEquity != 0 || record.SubsequentEncumbrances != 0) {
		trueEquity = record.WorksheetEquity - record.SubsequentEncumbrances
	}

	row := r.db.QueryRowContext(ctx, `
		UPDATE foreclosure_leads
		SET town = $1,
		    source_url = $2,
		    docket_number = $3,
		    sale_date = $4,
		    type_of_sale = $5,
		    property_address = $6,
		    normalized_address = $7,
		    seller_name = $8,
		    fair_market_value = $9,
		    updated_debt = $10,
		    total_debt = $11,
		    worksheet_equity = $12,
		    subsequent_encumbrances = $13,
		    true_equity = $14,
		    worksheet_date = $15,
		    pdf_url = $16,
		    judicial_docket_url = $17,
		    status = $18,
		    notes = $19,
		    updated_at = $20
		WHERE id = $21
		RETURNING `+pgSelectCols,
		strings.TrimSpace(record.Town),
		strings.TrimSpace(record.SourceURL),
		docket,
		strings.TrimSpace(record.SaleDate),
		strings.TrimSpace(record.TypeOfSale),
		address,
		normAddr,
		strings.TrimSpace(record.SellerName),
		record.FairMarketValue,
		record.UpdatedDebt,
		record.TotalDebt,
		record.WorksheetEquity,
		record.SubsequentEncumbrances,
		trueEquity,
		strings.TrimSpace(record.WorksheetDate),
		strings.TrimSpace(record.PDFURL),
		strings.TrimSpace(record.JudicialDocketURL),
		status,
		strings.TrimSpace(record.Notes),
		now,
		id,
	)

	updated, err := scanLeadRow(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ForeclosureRecord{}, domain.ErrLeadNotFound
		}
		if isPostgresUniqueViolation(err) {
			return domain.ForeclosureRecord{}, domain.ErrDuplicateDocket
		}
		return domain.ForeclosureRecord{}, fmt.Errorf("update lead %d: %w", id, err)
	}
	return updated, nil
}

// DeleteLead removes a lead by ID.
func (r *PostgresRepo) DeleteLead(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM foreclosure_leads WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete lead %d: %w", id, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted rows: %w", err)
	}
	if affected == 0 {
		return domain.ErrLeadNotFound
	}
	return nil
}

// DeleteLeads removes multiple leads by ID using PostgreSQL ANY($1).
func (r *PostgresRepo) DeleteLeads(ctx context.Context, ids []int64) (int, error) {
	cleanIDs := cleanUniquePositiveIDs(ids)
	if len(cleanIDs) == 0 {
		return 0, nil
	}

	res, err := r.db.ExecContext(ctx, `DELETE FROM foreclosure_leads WHERE id = ANY($1)`, cleanIDs)
	if err != nil {
		return 0, fmt.Errorf("bulk delete leads: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count bulk deleted leads: %w", err)
	}
	return int(affected), nil
}

// DeleteAllLeads wipes foreclosure_leads and resets evaluated_dockets so the next sync re-evaluates fresh.
func (r *PostgresRepo) DeleteAllLeads(ctx context.Context) (int, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin delete all tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	res, err := tx.ExecContext(ctx, `DELETE FROM foreclosure_leads`)
	if err != nil {
		return 0, fmt.Errorf("delete all leads: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM evaluated_dockets`); err != nil {
		return 0, fmt.Errorf("clear evaluated dockets: %w", err)
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count deleted leads: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit delete all tx: %w", err)
	}
	return int(affected), nil
}

// GetMeta returns aggregate status and town counts for the Podio-style sidebar.
func (r *PostgresRepo) GetMeta(ctx context.Context) (domain.LeadMeta, error) {
	return queryLeadMeta(ctx, r.db)
}

func buildPostgresWhereClause(filter domain.LeadFilter) (string, []any) {
	var clauses []string
	var args []any
	idx := 1

	if town := strings.TrimSpace(filter.Town); town != "" {
		clauses = append(clauses, fmt.Sprintf("LOWER(town) = LOWER($%d)", idx))
		args = append(args, town)
		idx++
	}
	if status := strings.TrimSpace(filter.Status); status != "" {
		clauses = append(clauses, fmt.Sprintf("LOWER(status) = LOWER($%d)", idx))
		args = append(args, status)
		idx++
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		pattern := "%" + q + "%"
		clauses = append(clauses, fmt.Sprintf(
			"(docket_number ILIKE $%d OR property_address ILIKE $%d OR seller_name ILIKE $%d OR town ILIKE $%d OR notes ILIKE $%d OR sale_date ILIKE $%d)",
			idx, idx, idx, idx, idx, idx,
		))
		args = append(args, pattern)
	}

	if len(clauses) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

func isPostgresUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return isUniqueConstraintError(err)
}
