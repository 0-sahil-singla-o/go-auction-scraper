package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"go-auction-scraper/internal/domain"
)

const sqliteSelectCols = `
	id, town, source_url, docket_number, sale_date, type_of_sale,
	property_address, normalized_address, seller_name,
	fair_market_value, updated_debt, total_debt, worksheet_equity,
	subsequent_encumbrances, true_equity, worksheet_date, pdf_url,
	judicial_docket_url, extraction_method, ocr_used,
	status, notes, scraped_at, updated_at
`

// LoadExistingCache pre-fetches saved leads and non-expired evaluated dockets into O(1) memory sets.
func (r *SQLiteRepo) LoadExistingCache(ctx context.Context, noWorksheetRetryAfter time.Duration) (*domain.ExistingLeadCache, error) {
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

// SaveNewLeads inserts a batch of qualified leads inside a single transaction.
func (r *SQLiteRepo) SaveNewLeads(ctx context.Context, records []domain.ForeclosureRecord) (int, error) {
	if len(records) == 0 {
		return 0, nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT OR IGNORE INTO foreclosure_leads (
			town, source_url, docket_number, sale_date, type_of_sale,
			property_address, normalized_address, seller_name,
			fair_market_value, updated_debt, total_debt, worksheet_equity,
			subsequent_encumbrances, true_equity, worksheet_date, pdf_url,
			judicial_docket_url, extraction_method, ocr_used,
			status, notes, scraped_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return 0, fmt.Errorf("prepare insert lead: %w", err)
	}
	defer stmt.Close()

	inserted := 0
	for _, rec := range records {
		docket := domain.CleanDocket(rec.DocketNumber)
		if docket == "" {
			continue
		}

		normAddr := rec.NormalizedAddr
		if normAddr == "" {
			normAddr = domain.NormalizeAddress(rec.PropertyAddress)
		}

		scrapedAt := rec.ScrapedAt
		if scrapedAt.IsZero() {
			scrapedAt = time.Now().UTC()
		}

		res, err := stmt.ExecContext(
			ctx,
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
		if err != nil {
			return 0, fmt.Errorf("insert docket %q: %w", docket, err)
		}

		affected, err := res.RowsAffected()
		if err == nil {
			inserted += int(affected)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit leads tx: %w", err)
	}
	return inserted, nil
}

// SaveEvaluatedDockets upserts evaluated docket outcomes so low-equity or already-processed cases are skipped in 0ms.
func (r *SQLiteRepo) SaveEvaluatedDockets(ctx context.Context, evaluated []domain.EvaluatedDocket) error {
	if len(evaluated) == 0 {
		return nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin evaluated dockets tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO evaluated_dockets (
			docket_number, normalized_address, worksheet_status, true_equity, evaluated_at
		) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(docket_number) DO UPDATE SET
			normalized_address = excluded.normalized_address,
			worksheet_status = excluded.worksheet_status,
			true_equity = excluded.true_equity,
			evaluated_at = excluded.evaluated_at
	`)
	if err != nil {
		return fmt.Errorf("prepare upsert evaluated docket: %w", err)
	}
	defer stmt.Close()

	for _, item := range evaluated {
		docket := domain.CleanDocket(item.DocketNumber)
		if docket == "" {
			continue
		}
		evalAt := item.EvaluatedAt
		if evalAt.IsZero() {
			evalAt = time.Now().UTC()
		}
		if _, err := stmt.ExecContext(
			ctx,
			docket,
			item.NormalizedAddr,
			item.WorksheetStatus,
			item.TrueEquity,
			evalAt.UTC(),
		); err != nil {
			return fmt.Errorf("upsert evaluated docket %q: %w", docket, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit evaluated dockets tx: %w", err)
	}
	return nil
}

// ListLeads returns paginated, filtered leads ordered newest-first along with the matching total count.
func (r *SQLiteRepo) ListLeads(ctx context.Context, filter domain.LeadFilter) ([]domain.ForeclosureRecord, int, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	whereClause, args := buildWhereClause(filter)

	var total int
	countQuery := `SELECT COUNT(*) FROM foreclosure_leads` + whereClause
	if err := r.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count leads: %w", err)
	}

	selectQuery := `SELECT ` + sqliteSelectCols + ` FROM foreclosure_leads` + whereClause + ` ORDER BY id DESC LIMIT ? OFFSET ?`
	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := r.db.QueryContext(ctx, selectQuery, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list leads: %w", err)
	}
	defer rows.Close()

	leads := make([]domain.ForeclosureRecord, 0, limit)
	for rows.Next() {
		rec, err := scanLeadRow(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan lead row: %w", err)
		}
		leads = append(leads, rec)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate lead rows: %w", err)
	}
	return leads, total, nil
}

// GetLeadByID fetches a single lead by primary key.
func (r *SQLiteRepo) GetLeadByID(ctx context.Context, id int64) (domain.ForeclosureRecord, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+sqliteSelectCols+` FROM foreclosure_leads WHERE id = ?`, id)

	rec, err := scanLeadRow(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ForeclosureRecord{}, domain.ErrLeadNotFound
		}
		return domain.ForeclosureRecord{}, fmt.Errorf("get lead %d: %w", id, err)
	}
	return rec, nil
}

// CreateLead inserts a single manually added lead and returns the stored record.
func (r *SQLiteRepo) CreateLead(ctx context.Context, record domain.ForeclosureRecord) (domain.ForeclosureRecord, error) {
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

	res, err := r.db.ExecContext(ctx, `
		INSERT INTO foreclosure_leads (
			town, source_url, docket_number, sale_date, type_of_sale,
			property_address, normalized_address, seller_name,
			fair_market_value, updated_debt, total_debt, worksheet_equity,
			subsequent_encumbrances, true_equity, worksheet_date, pdf_url,
			judicial_docket_url, extraction_method, ocr_used,
			status, notes, scraped_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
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
	if err != nil {
		if isUniqueConstraintError(err) {
			return domain.ForeclosureRecord{}, domain.ErrDuplicateDocket
		}
		return domain.ForeclosureRecord{}, fmt.Errorf("create lead: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return domain.ForeclosureRecord{}, fmt.Errorf("get last insert id: %w", err)
	}
	return r.GetLeadByID(ctx, id)
}

// UpdateLead updates editable fields on an existing lead and returns the updated record.
func (r *SQLiteRepo) UpdateLead(ctx context.Context, id int64, record domain.ForeclosureRecord) (domain.ForeclosureRecord, error) {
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

	res, err := r.db.ExecContext(ctx, `
		UPDATE foreclosure_leads
		SET town = ?,
		    source_url = ?,
		    docket_number = ?,
		    sale_date = ?,
		    type_of_sale = ?,
		    property_address = ?,
		    normalized_address = ?,
		    seller_name = ?,
		    fair_market_value = ?,
		    updated_debt = ?,
		    total_debt = ?,
		    worksheet_equity = ?,
		    subsequent_encumbrances = ?,
		    true_equity = ?,
		    worksheet_date = ?,
		    pdf_url = ?,
		    judicial_docket_url = ?,
		    status = ?,
		    notes = ?,
		    updated_at = ?
		WHERE id = ?
	`,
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
	if err != nil {
		if isUniqueConstraintError(err) {
			return domain.ForeclosureRecord{}, domain.ErrDuplicateDocket
		}
		return domain.ForeclosureRecord{}, fmt.Errorf("update lead %d: %w", id, err)
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return domain.ForeclosureRecord{}, fmt.Errorf("check updated rows: %w", err)
	}
	if affected == 0 {
		return domain.ForeclosureRecord{}, domain.ErrLeadNotFound
	}

	return r.GetLeadByID(ctx, id)
}

// DeleteLead removes a lead by ID.
func (r *SQLiteRepo) DeleteLead(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM foreclosure_leads WHERE id = ?`, id)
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

// DeleteLeads removes multiple leads by ID inside a single transaction and returns the deleted count.
func (r *SQLiteRepo) DeleteLeads(ctx context.Context, ids []int64) (int, error) {
	cleanIDs := cleanUniquePositiveIDs(ids)
	if len(cleanIDs) == 0 {
		return 0, nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin bulk delete tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	const chunkSize = 500
	totalDeleted := 0

	for start := 0; start < len(cleanIDs); start += chunkSize {
		end := start + chunkSize
		if end > len(cleanIDs) {
			end = len(cleanIDs)
		}
		batch := cleanIDs[start:end]

		placeholders := make([]string, len(batch))
		args := make([]any, len(batch))
		for i, id := range batch {
			placeholders[i] = "?"
			args[i] = id
		}

		query := fmt.Sprintf("DELETE FROM foreclosure_leads WHERE id IN (%s)", strings.Join(placeholders, ","))
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return 0, fmt.Errorf("bulk delete leads: %w", err)
		}
		affected, err := res.RowsAffected()
		if err == nil {
			totalDeleted += int(affected)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit bulk delete tx: %w", err)
	}
	return totalDeleted, nil
}

// DeleteAllLeads wipes foreclosure_leads and resets evaluated_dockets so the next sync re-evaluates fresh.
func (r *SQLiteRepo) DeleteAllLeads(ctx context.Context) (int, error) {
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
func (r *SQLiteRepo) GetMeta(ctx context.Context) (domain.LeadMeta, error) {
	return queryLeadMeta(ctx, r.db)
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanLeadRow(scanner rowScanner) (domain.ForeclosureRecord, error) {
	var rec domain.ForeclosureRecord
	var updatedAt sql.NullTime
	err := scanner.Scan(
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
	)
	if updatedAt.Valid {
		rec.UpdatedAt = updatedAt.Time
	} else {
		rec.UpdatedAt = rec.ScrapedAt
	}
	return rec, err
}

func buildWhereClause(filter domain.LeadFilter) (string, []any) {
	var clauses []string
	var args []any

	if town := strings.TrimSpace(filter.Town); town != "" {
		clauses = append(clauses, "LOWER(town) = LOWER(?)")
		args = append(args, town)
	}
	if status := strings.TrimSpace(filter.Status); status != "" {
		clauses = append(clauses, "LOWER(status) = LOWER(?)")
		args = append(args, status)
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		pattern := "%" + q + "%"
		clauses = append(clauses, "(docket_number LIKE ? OR property_address LIKE ? OR seller_name LIKE ? OR town LIKE ? OR notes LIKE ? OR sale_date LIKE ?)")
		args = append(args, pattern, pattern, pattern, pattern, pattern, pattern)
	}

	if len(clauses) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

func addCacheEntry(cache *domain.ExistingLeadCache, docket, normAddr string) {
	cleanDocket := domain.CleanDocket(docket)
	if cleanDocket != "" && cleanDocket != "N/A" {
		cache.Dockets[cleanDocket] = struct{}{}
	}
	if normAddr != "" {
		cache.Addresses[normAddr] = struct{}{}
	}
}

func cleanUniquePositiveIDs(ids []int64) []int64 {
	seen := make(map[int64]struct{}, len(ids))
	cleanIDs := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		cleanIDs = append(cleanIDs, id)
	}
	return cleanIDs
}

func queryLeadMeta(ctx context.Context, db *sql.DB) (domain.LeadMeta, error) {
	meta := domain.LeadMeta{
		StatusCounts: map[string]int{
			domain.StatusNew:       0,
			domain.StatusContacted: 0,
			domain.StatusQualified: 0,
			domain.StatusArchived:  0,
		},
		Towns: []domain.TownCount{},
	}

	statusRows, err := db.QueryContext(ctx, `SELECT status, COUNT(*) FROM foreclosure_leads GROUP BY status`)
	if err != nil {
		return meta, fmt.Errorf("query status counts: %w", err)
	}
	defer statusRows.Close()

	for statusRows.Next() {
		var status string
		var count int
		if err := statusRows.Scan(&status, &count); err != nil {
			return meta, fmt.Errorf("scan status count: %w", err)
		}
		meta.StatusCounts[status] += count
		meta.Total += count
	}
	if err := statusRows.Err(); err != nil {
		return meta, fmt.Errorf("iterate status counts: %w", err)
	}

	townRows, err := db.QueryContext(ctx, `
		SELECT town, COUNT(*)
		FROM foreclosure_leads
		WHERE TRIM(town) != ''
		GROUP BY town
		ORDER BY town ASC
	`)
	if err != nil {
		return meta, fmt.Errorf("query town counts: %w", err)
	}
	defer townRows.Close()

	for townRows.Next() {
		var tc domain.TownCount
		if err := townRows.Scan(&tc.Town, &tc.Count); err != nil {
			return meta, fmt.Errorf("scan town count: %w", err)
		}
		meta.Towns = append(meta.Towns, tc)
	}
	if err := townRows.Err(); err != nil {
		return meta, fmt.Errorf("iterate town counts: %w", err)
	}

	return meta, nil
}

func isUniqueConstraintError(err error) bool {
	return err != nil && strings.Contains(strings.ToUpper(err.Error()), "UNIQUE")
}
