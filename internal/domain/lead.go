package domain

import (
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

// ForeclosureRecord represents one foreclosure lead stored in the local database.
type ForeclosureRecord struct {
	ID              int64     `json:"id,omitempty"`
	Town            string    `json:"town"`
	SourceURL       string    `json:"source_url"`
	DocketNumber    string    `json:"docket_number"`
	SaleDate        string    `json:"sale_date"`
	TypeOfSale      string    `json:"type_of_sale"`
	PropertyAddress string    `json:"property_address"`
	NormalizedAddr  string    `json:"normalized_address"`
	Status          string    `json:"status"`
	Notes           string    `json:"notes"`
	ScrapedAt       time.Time `json:"scraped_at"`
	UpdatedAt       time.Time `json:"updated_at"`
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

// CleanDocket normalizes docket numbers (trimmed & uppercase) for consistent duplicate detection.
func CleanDocket(docket string) string {
	return strings.ToUpper(strings.TrimSpace(docket))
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
