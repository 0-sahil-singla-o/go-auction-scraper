package storage_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"go-auction-scraper/internal/domain"
	"go-auction-scraper/internal/storage"
)

func TestSQLiteRepo_CRUDAndFilters(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "test_leads.db")

	repo, err := storage.NewSQLiteRepo(ctx, dbPath)
	if err != nil {
		t.Fatalf("NewSQLiteRepo error: %v", err)
	}
	defer repo.Close()

	// 1. Batch save with duplicate ignored (including Podio financial fields)
	inserted, err := repo.SaveNewLeads(ctx, []domain.ForeclosureRecord{
		{
			Town:                   "Branford",
			SourceURL:              "https://example.com/branford",
			DocketNumber:           "NNHCV266173171S",
			SaleDate:               "01/16/2027 12:00PM",
			TypeOfSale:             "PUBLIC AUCTION FORECLOSURE SALE:",
			PropertyAddress:        "4 Pineview Drive Unit 4 Branford, 06405",
			SellerName:             "JANE DOE",
			FairMarketValue:        425000,
			UpdatedDebt:            210000,
			TotalDebt:              215000,
			WorksheetEquity:        210000,
			SubsequentEncumbrances: 10000,
			TrueEquity:             200000,
			WorksheetDate:          "08/13/2026",
			PDFURL:                 "https://civilinquiry.jud.ct.gov/DocumentInquiry/DocumentInquiry.aspx?DocumentNo=123",
			JudicialDocketURL:      "https://civilinquiry.jud.ct.gov/CaseDetail/PublicCaseDetail.aspx?DocketNo=NNHCV266173171S",
			ExtractionMethod:       "pdftotext",
			ScrapedAt:              time.Now().UTC(),
		},
		{
			Town:            "Branford",
			SourceURL:       "https://example.com/branford",
			DocketNumber:    "nnhcv266173171s",
			SaleDate:        "01/16/2027 12:00PM",
			TypeOfSale:      "PUBLIC AUCTION FORECLOSURE SALE:",
			PropertyAddress: "4 Pineview Drive Unit 4 Branford, 06405",
			ScrapedAt:       time.Now().UTC(),
		},
	})
	if err != nil {
		t.Fatalf("SaveNewLeads error: %v", err)
	}
	if inserted != 1 {
		t.Fatalf("expected 1 inserted row, got %d", inserted)
	}

	// 2. Manual CreateLead
	created, err := repo.CreateLead(ctx, domain.ForeclosureRecord{
		Town:            "Hartford",
		DocketNumber:    "hhd-cv26-5000001-s",
		PropertyAddress: "100 Main St, Hartford 06103",
		Status:          domain.StatusQualified,
		Notes:           "Owner motivated",
	})
	if err != nil {
		t.Fatalf("CreateLead error: %v", err)
	}
	if created.DocketNumber != "HHDCV265000001S" || created.Status != domain.StatusQualified {
		t.Fatalf("unexpected created lead: %+v", created)
	}

	// 3. Duplicate CreateLead rejected
	_, err = repo.CreateLead(ctx, domain.ForeclosureRecord{
		DocketNumber:    "HHD-CV26-5000001-S",
		PropertyAddress: "100 Main St, Hartford 06103",
	})
	if !errors.Is(err, domain.ErrDuplicateDocket) {
		t.Fatalf("expected ErrDuplicateDocket, got %v", err)
	}

	// 4. Filter by status & query
	leads, total, err := repo.ListLeads(ctx, domain.LeadFilter{
		Status: domain.StatusQualified,
		Query:  "Main St",
		Limit:  10,
	})
	if err != nil || total != 1 || len(leads) != 1 {
		t.Fatalf("filtered ListLeads failed: total=%d len=%d err=%v", total, len(leads), err)
	}

	// 5. UpdateLead
	updated, err := repo.UpdateLead(ctx, created.ID, domain.ForeclosureRecord{
		Town:            "Hartford",
		DocketNumber:    created.DocketNumber,
		PropertyAddress: "102 Main St, Hartford 06103",
		Status:          domain.StatusContacted,
		Notes:           "Scheduled call",
	})
	if err != nil {
		t.Fatalf("UpdateLead error: %v", err)
	}
	if updated.Status != domain.StatusContacted || updated.Notes != "Scheduled call" {
		t.Fatalf("unexpected updated lead: %+v", updated)
	}

	// 6. GetMeta
	meta, err := repo.GetMeta(ctx)
	if err != nil {
		t.Fatalf("GetMeta error: %v", err)
	}
	if meta.Total != 2 || meta.StatusCounts[domain.StatusContacted] != 1 {
		t.Fatalf("unexpected meta: %+v", meta)
	}

	// 7. DeleteLead + verify ErrLeadNotFound
	if err := repo.DeleteLead(ctx, created.ID); err != nil {
		t.Fatalf("DeleteLead error: %v", err)
	}
	if err := repo.DeleteLead(ctx, created.ID); !errors.Is(err, domain.ErrLeadNotFound) {
		t.Fatalf("expected ErrLeadNotFound after delete, got %v", err)
	}

	// 8. SaveEvaluatedDockets + Cache check (respects no_worksheet retry TTL)
	if err := repo.SaveEvaluatedDockets(ctx, []domain.EvaluatedDocket{
		{
			DocketNumber:    "LOWEQ-1",
			NormalizedAddr:  "50 low equity rd",
			WorksheetStatus: domain.EvalStatusLowEquity,
			TrueEquity:      25000,
			EvaluatedAt:     time.Now().UTC(),
		},
		{
			DocketNumber:    "NOWS-OLD",
			NormalizedAddr:  "60 old no worksheet rd",
			WorksheetStatus: domain.EvalStatusNoWorksheet,
			EvaluatedAt:     time.Now().UTC().Add(-48 * time.Hour),
		},
	}); err != nil {
		t.Fatalf("SaveEvaluatedDockets error: %v", err)
	}

	cache, err := repo.LoadExistingCache(ctx, 24*time.Hour)
	if err != nil {
		t.Fatalf("LoadExistingCache error: %v", err)
	}
	if !cache.Contains("NNHCV266173171S", "") {
		t.Fatal("expected cache to contain saved docket")
	}
	if !cache.Contains("LOWEQ-1", "") {
		t.Fatal("expected cache to contain evaluated low_equity docket")
	}
	if cache.Contains("NOWS-OLD", "") {
		t.Fatal("expected expired no_worksheet docket to be eligible for retry")
	}

	// 9. Bulk delete & delete all
	l2, err := repo.CreateLead(ctx, domain.ForeclosureRecord{DocketNumber: "BULK-1", PropertyAddress: "1 Oak St"})
	if err != nil {
		t.Fatalf("CreateLead BULK-1 error: %v", err)
	}
	l3, err := repo.CreateLead(ctx, domain.ForeclosureRecord{DocketNumber: "BULK-2", PropertyAddress: "2 Oak St"})
	if err != nil {
		t.Fatalf("CreateLead BULK-2 error: %v", err)
	}

	bulkDeleted, err := repo.DeleteLeads(ctx, []int64{l2.ID, l3.ID, l2.ID})
	if err != nil || bulkDeleted != 2 {
		t.Fatalf("DeleteLeads = (%d, %v), want (2, nil)", bulkDeleted, err)
	}

	allDeleted, err := repo.DeleteAllLeads(ctx)
	if err != nil || allDeleted != 1 {
		t.Fatalf("DeleteAllLeads = (%d, %v), want (1, nil)", allDeleted, err)
	}
}
