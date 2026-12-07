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

// LoadExistingCache pre-fetches all saved docket numbers and normalized addresses into O(1) memory sets.
func (r *PostgresRepo) LoadExistingCache(ctx context.Context) (*domain.ExistingLeadCache, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT docket_number, normalized_address FROM foreclosure_leads`)
	if err != nil {
		return nil, fmt.Errorf("query existing leads: %w", err)
	}
	defer rows.Close()

	cache := domain.NewExistingLeadCache()
	for rows.Next() {
		var docket, normAddr string
		if err := rows.Scan(&docket, &normAddr); err != nil {
			return nil, fmt.Errorf("scan existing lead: %w", err)
		}

		cleanDocket := domain.CleanDocket(docket)
		if cleanDocket != "" && cleanDocket != "N/A" {
			cache.Dockets[cleanDocket] = struct{}{}
		}
		if normAddr != "" {
			cache.Addresses[normAddr] = struct{}{}
		}
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate existing leads: %w", err)
	}
	return cache, nil
}

// SaveNewLeads inserts a batch of new foreclosure records inside a single transaction.
func (r *PostgresRepo) SaveNewLeads(ctx context.Context, records []domain.ForeclosureRecord) (int, error) {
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
		INSERT INTO foreclosure_leads (
			town, source_url, docket_number, sale_date, type_of_sale,
			property_address, normalized_address, status, notes, scraped_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (docket_number) DO NOTHING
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

		status := domain.NormalizeStatus(rec.Status)

		res, err := stmt.ExecContext(
			ctx,
			strings.TrimSpace(rec.Town),
			strings.TrimSpace(rec.SourceURL),
			docket,
			strings.TrimSpace(rec.SaleDate),
			strings.TrimSpace(rec.TypeOfSale),
			strings.TrimSpace(rec.PropertyAddress),
			normAddr,
			status,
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

	var total int
	countQuery := `SELECT COUNT(*) FROM foreclosure_leads` + whereClause
	if err := r.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count leads: %w", err)
	}

	limitIdx := len(args) + 1
	offsetIdx := len(args) + 2
	selectQuery := fmt.Sprintf(`
		SELECT id, town, source_url, docket_number, sale_date, type_of_sale,
		       property_address, normalized_address, status, notes, scraped_at, updated_at
		FROM foreclosure_leads%s
		ORDER BY id DESC
		LIMIT $%d OFFSET $%d`, whereClause, limitIdx, offsetIdx)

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
func (r *PostgresRepo) GetLeadByID(ctx context.Context, id int64) (domain.ForeclosureRecord, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, town, source_url, docket_number, sale_date, type_of_sale,
		       property_address, normalized_address, status, notes, scraped_at, updated_at
		FROM foreclosure_leads
		WHERE id = $1
	`, id)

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
func (r *PostgresRepo) CreateLead(ctx context.Context, record domain.ForeclosureRecord) (domain.ForeclosureRecord, error) {
	docket := domain.CleanDocket(record.DocketNumber)
	address := strings.TrimSpace(record.PropertyAddress)
	if docket == "" || address == "" {
		return domain.ForeclosureRecord{}, domain.ErrInvalidLead
	}

	now := time.Now().UTC()
	status := domain.NormalizeStatus(record.Status)
	normAddr := domain.NormalizeAddress(address)

	var id int64
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO foreclosure_leads (
			town, source_url, docket_number, sale_date, type_of_sale,
			property_address, normalized_address, status, notes, scraped_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id
	`,
		strings.TrimSpace(record.Town),
		strings.TrimSpace(record.SourceURL),
		docket,
		strings.TrimSpace(record.SaleDate),
		strings.TrimSpace(record.TypeOfSale),
		address,
		normAddr,
		status,
		strings.TrimSpace(record.Notes),
		now,
		now,
	).Scan(&id)
	if err != nil {
		if isPostgresUniqueViolation(err) {
			return domain.ForeclosureRecord{}, domain.ErrDuplicateDocket
		}
		return domain.ForeclosureRecord{}, fmt.Errorf("create lead: %w", err)
	}

	return r.GetLeadByID(ctx, id)
}

// UpdateLead updates editable fields on an existing lead and returns the updated record.
func (r *PostgresRepo) UpdateLead(ctx context.Context, id int64, record domain.ForeclosureRecord) (domain.ForeclosureRecord, error) {
	docket := domain.CleanDocket(record.DocketNumber)
	address := strings.TrimSpace(record.PropertyAddress)
	if docket == "" || address == "" {
		return domain.ForeclosureRecord{}, domain.ErrInvalidLead
	}

	now := time.Now().UTC()
	status := domain.NormalizeStatus(record.Status)
	normAddr := domain.NormalizeAddress(address)

	res, err := r.db.ExecContext(ctx, `
		UPDATE foreclosure_leads
		SET town = $1,
		    source_url = $2,
		    docket_number = $3,
		    sale_date = $4,
		    type_of_sale = $5,
		    property_address = $6,
		    normalized_address = $7,
		    status = $8,
		    notes = $9,
		    updated_at = $10
		WHERE id = $11
	`,
		strings.TrimSpace(record.Town),
		strings.TrimSpace(record.SourceURL),
		docket,
		strings.TrimSpace(record.SaleDate),
		strings.TrimSpace(record.TypeOfSale),
		address,
		normAddr,
		status,
		strings.TrimSpace(record.Notes),
		now,
		id,
	)
	if err != nil {
		if isPostgresUniqueViolation(err) {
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

// DeleteLeads removes multiple leads by ID inside a single transaction using PostgreSQL ANY($1).
func (r *PostgresRepo) DeleteLeads(ctx context.Context, ids []int64) (int, error) {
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

// DeleteAllLeads deletes every row from foreclosure_leads and returns the number removed.
func (r *PostgresRepo) DeleteAllLeads(ctx context.Context) (int, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM foreclosure_leads`)
	if err != nil {
		return 0, fmt.Errorf("delete all leads: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count deleted leads: %w", err)
	}
	return int(affected), nil
}

// GetMeta returns aggregate status and town counts for the Podio-style sidebar.
func (r *PostgresRepo) GetMeta(ctx context.Context) (domain.LeadMeta, error) {
	meta := domain.LeadMeta{
		StatusCounts: map[string]int{
			domain.StatusNew:       0,
			domain.StatusContacted: 0,
			domain.StatusQualified: 0,
			domain.StatusArchived:  0,
		},
		Towns: []domain.TownCount{},
	}

	statusRows, err := r.db.QueryContext(ctx, `SELECT status, COUNT(*) FROM foreclosure_leads GROUP BY status`)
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

	townRows, err := r.db.QueryContext(ctx, `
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
			"(docket_number ILIKE $%d OR property_address ILIKE $%d OR town ILIKE $%d OR notes ILIKE $%d OR sale_date ILIKE $%d)",
			idx, idx, idx, idx, idx,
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
