package domain

import (
	"fmt"
	"strings"
	"time"
	"unicode"
)

// Valid Podio-style workflow statuses for leads.
const (
	StatusNew       = "New"
	StatusContacted = "Contacted"
	StatusQualified = "Qualified"
	StatusArchived  = "Archived"
)

// Evaluation status constants recorded in evaluated_dockets for 0ms early skip on future cycles.
const (
	EvalStatusQualified   = "qualified"
	EvalStatusLowEquity   = "low_equity"
	EvalStatusNoWorksheet = "no_worksheet"
)

// ForeclosureRecord represents one foreclosure lead stored in the local/cloud database.
type ForeclosureRecord struct {
	ID                     int64     `json:"id,omitempty"`
	Town                   string    `json:"town"`
	SourceURL              string    `json:"source_url"`
	DocketNumber           string    `json:"docket_number"`
	SaleDate               string    `json:"sale_date"`
	TypeOfSale             string    `json:"type_of_sale"`
	PropertyAddress        string    `json:"property_address"`
	NormalizedAddr         string    `json:"normalized_address"`
	SellerName             string    `json:"seller_name"`
	FairMarketValue        float64   `json:"fair_market_value"`
	UpdatedDebt            float64   `json:"updated_debt"`
	TotalDebt              float64   `json:"total_debt"`
	WorksheetEquity        float64   `json:"worksheet_equity"`
	SubsequentEncumbrances float64   `json:"subsequent_encumbrances"`
	TrueEquity             float64   `json:"true_equity"`
	WorksheetDate          string    `json:"worksheet_date"`
	PDFURL                 string    `json:"pdf_url"`
	JudicialDocketURL      string    `json:"judicial_docket_url"`
	ExtractionMethod       string    `json:"extraction_method"`
	OCRUsed                bool      `json:"ocr_used"`
	Status                 string    `json:"status"`
	Notes                  string    `json:"notes"`
	ScrapedAt              time.Time `json:"scraped_at"`
	UpdatedAt              time.Time `json:"updated_at"`
}

// EvaluatedDocket records dockets already processed so rejected or imported cases are skipped on subsequent runs.
type EvaluatedDocket struct {
	DocketNumber    string
	NormalizedAddr  string
	WorksheetStatus string
	TrueEquity      float64
	EvaluatedAt     time.Time
}

// LeadFilter defines query parameters for searching, filtering, and paginating leads.
type LeadFilter struct {
	Query  string
	Town   string
	Status string
	Limit  int
	Offset int
}

// TownCount pairs a town name with its lead count for sidebar filtering.
type TownCount struct {
	Town  string `json:"town"`
	Count int    `json:"count"`
}

// LeadMeta summarizes counts by status and town for the Podio-style sidebar.
type LeadMeta struct {
	Total        int            `json:"total"`
	StatusCounts map[string]int `json:"status_counts"`
	Towns        []TownCount    `json:"towns"`
}

// NormalizeStatus validates a status string and falls back to StatusNew if unrecognized.
func NormalizeStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "contacted":
		return StatusContacted
	case "qualified":
		return StatusQualified
	case "archived":
		return StatusArchived
	default:
		return StatusNew
	}
}

// CleanDocket normalizes docket numbers (trimmed, uppercase, no dashes/spaces) for CT Judicial lookups.
func CleanDocket(docket string) string {
	cleaned := strings.ToUpper(strings.TrimSpace(docket))
	cleaned = strings.ReplaceAll(cleaned, "-", "")
	cleaned = strings.ReplaceAll(cleaned, " ", "")
	return cleaned
}

// BuildJudicialDocketURL builds the canonical CT Civil Inquiry CaseDetail link for a docket.
func BuildJudicialDocketURL(baseURL, docket string) string {
	clean := CleanDocket(docket)
	if clean == "" {
		return ""
	}
	return baseURL + clean
}

// FormatPodioNotes builds the standardized notes block matching the auction-data Podio format.
func FormatPodioNotes(rec ForeclosureRecord) string {
	seller := strings.TrimSpace(rec.SellerName)
	if seller == "" {
		seller = "N/A"
	}
	saleDate := strings.TrimSpace(rec.SaleDate)
	if saleDate == "" {
		saleDate = "N/A"
	}
	docketURL := strings.TrimSpace(rec.JudicialDocketURL)
	if docketURL == "" {
		docketURL = rec.SourceURL
	}
	if docketURL == "" {
		docketURL = "N/A"
	}

	return strings.Join([]string{
		fmt.Sprintf("Seller Name: %s", seller),
		fmt.Sprintf("Docket Number: %s", rec.DocketNumber),
		fmt.Sprintf("Equity (Line 6 - Line 7): %.2f", rec.TrueEquity),
		fmt.Sprintf("Worksheet Equity (Line 6): %.2f", rec.WorksheetEquity),
		fmt.Sprintf("Subsequent Encumbrances (Line 7): %.2f", rec.SubsequentEncumbrances),
		fmt.Sprintf("Auction Date: %s", saleDate),
		fmt.Sprintf("Judicial Docket Link: %s", docketURL),
	}, "\n")
}

// NormalizeAddress lowercases, strips punctuation, and collapses whitespace (matching auction-data logic).
func NormalizeAddress(address string) string {
	if strings.TrimSpace(address) == "" {
		return ""
	}

	var b strings.Builder
	b.Grow(len(address))

	for _, r := range strings.ToLower(address) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || unicode.IsSpace(r) {
			b.WriteRune(r)
		}
	}

	return strings.Join(strings.Fields(b.String()), " ")
}
