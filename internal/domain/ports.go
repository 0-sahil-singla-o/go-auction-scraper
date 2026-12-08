package domain

import (
	"context"
	"time"
)

// TownLink represents a single town URL discovered on the CT Pending Foreclosure Sales page.
type TownLink struct {
	Town string `json:"town"`
	URL  string `json:"url"`
}

// ScrapeResult aggregates records and per-town metrics from Step B.
type ScrapeResult struct {
	Records      []ForeclosureRecord
	TownsScraped int
	TownsFailed  int
}

// WorksheetPayload holds the Step D artifacts fetched from PublicCaseDetail.aspx.
type WorksheetPayload struct {
	DocketNumber      string
	SellerName        string
	WorksheetDate     string
	PDFURL            string
	JudicialDocketURL string
	PDFBytes          []byte
}

// ExtractedWorksheetFields holds the financial values parsed from JD-CV-77 in Step E.
type ExtractedWorksheetFields struct {
	FairMarketValue        float64
	UpdatedDebt            float64
	TotalDebt              float64
	WorksheetEquity        float64
	SubsequentEncumbrances float64
	TrueEquity             float64
	ExtractionMethod       string
	OCRUsed                bool
	Warnings               []string
}

// CycleSummary holds metrics for one complete scrape + PDF extraction + equity filter cycle.
type CycleSummary struct {
	TownsDiscovered     int       `json:"towns_discovered"`
	TownsScraped        int       `json:"towns_scraped"`
	TownsFailed         int       `json:"towns_failed"`
	TotalScraped        int       `json:"total_scraped"`
	DuplicatesSkipped   int       `json:"duplicates_skipped"`
	WorksheetsAttempted int       `json:"worksheets_attempted"`
	WorksheetsSucceeded int       `json:"worksheets_succeeded"`
	WorksheetsFailed    int       `json:"worksheets_failed"`
	NoWorksheetSkipped  int       `json:"no_worksheet_skipped"`
	LowEquitySkipped    int       `json:"low_equity_skipped"`
	NewSaved            int       `json:"new_saved"`
	DurationMs          int64     `json:"duration_ms"`
	CompletedAt         time.Time `json:"completed_at"`
}

// CourtScraper defines the outbound port for discovering town links and scraping foreclosure tables.
type CourtScraper interface {
	DiscoverTownLinks(ctx context.Context) ([]TownLink, error)
	ScrapeAllTowns(ctx context.Context, links []TownLink, onProgress func(action string)) (ScrapeResult, error)
}

// CaseDetailScraper defines the Step D port for fetching seller info and latest Foreclosure Worksheet PDFs.
type CaseDetailScraper interface {
	FetchWorksheet(ctx context.Context, docketNumber string) (WorksheetPayload, error)
}

// PDFExtractor defines the Step E port for extracting financial fields from a worksheet PDF buffer.
type PDFExtractor interface {
	Extract(ctx context.Context, pdfBytes []byte, docketNumber string) (ExtractedWorksheetFields, error)
}

// ScrapeRunner defines the use-case port for executing one scrape-and-dedup cycle.
type ScrapeRunner interface {
	RunCycle(ctx context.Context, onProgress func(action string)) (CycleSummary, error)
}

// HeartbeatReader exposes background worker progress for health checks.
type HeartbeatReader interface {
	HeartbeatStatus() (idle time.Duration, lastAction string, lastActivity time.Time)
}

// LeadRepository defines persistence operations required by the pipeline and HTTP handlers.
type LeadRepository interface {
	LoadExistingCache(ctx context.Context, noWorksheetRetryAfter time.Duration) (*ExistingLeadCache, error)
	SaveNewLeads(ctx context.Context, records []ForeclosureRecord) (int, error)
	SaveEvaluatedDockets(ctx context.Context, evaluated []EvaluatedDocket) error
	ListLeads(ctx context.Context, filter LeadFilter) ([]ForeclosureRecord, int, error)
	GetLeadByID(ctx context.Context, id int64) (ForeclosureRecord, error)
	CreateLead(ctx context.Context, record ForeclosureRecord) (ForeclosureRecord, error)
	UpdateLead(ctx context.Context, id int64, record ForeclosureRecord) (ForeclosureRecord, error)
	DeleteLead(ctx context.Context, id int64) error
	DeleteLeads(ctx context.Context, ids []int64) (int, error)
	DeleteAllLeads(ctx context.Context) (int, error)
	GetMeta(ctx context.Context) (LeadMeta, error)
	Close() error
}
