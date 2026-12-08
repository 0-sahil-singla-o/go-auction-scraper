package scraper

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"go-auction-scraper/internal/domain"

	"github.com/PuerkitoBio/goquery"
)

var defendantCodeRegex = regexp.MustCompile(`(?i)^D-\d+$`)

// WorksheetCandidate represents one FORECLOSURE WORKSHEET link on PublicCaseDetail.aspx.
type WorksheetCandidate struct {
	Title string
	URL   string
	Date  string
}

// CaseDetailResult holds the parsed seller name and worksheet candidates from a case detail page.
type CaseDetailResult struct {
	SellerName string
	Worksheets []WorksheetCandidate
}

// CTCaseDetailScraper implements domain.CaseDetailScraper using plain HTTP + CookieJar.
type CTCaseDetailScraper struct {
	caseDetailBaseURL string
	transport         *http.Transport
	timeout           time.Duration
	logger            *slog.Logger
}

// NewCTCaseDetailScraper constructs a CaseDetailScraper sharing a pooled HTTP transport.
func NewCTCaseDetailScraper(
	caseDetailBaseURL string,
	workers int,
	timeout time.Duration,
	logger *slog.Logger,
) *CTCaseDetailScraper {
	return &CTCaseDetailScraper{
		caseDetailBaseURL: caseDetailBaseURL,
		transport:         newTransport(workers),
		timeout:           timeout,
		logger:            logger,
	}
}

// FetchWorksheet visits PublicCaseDetail.aspx for docketNumber, extracts SellerName and the
// most recent FORECLOSURE WORKSHEET link, and downloads the PDF bytes using session cookies.
func (s *CTCaseDetailScraper) FetchWorksheet(ctx context.Context, docketNumber string) (domain.WorksheetPayload, error) {
	cleanDocket := domain.CleanDocket(docketNumber)
	if cleanDocket == "" {
		return domain.WorksheetPayload{}, fmt.Errorf("empty docket number")
	}

	caseURL := domain.BuildJudicialDocketURL(s.caseDetailBaseURL, cleanDocket)

	// Per-docket cookie jar carries ASP.NET session cookies to DocumentInquiry.aspx
	// without leaking/mixing cookies across concurrent worker goroutines.
	jar, err := cookiejar.New(nil)
	if err != nil {
		return domain.WorksheetPayload{}, fmt.Errorf("create cookie jar: %w", err)
	}
	client := &http.Client{
		Timeout:   s.timeout,
		Transport: s.transport,
		Jar:       jar,
	}

	doc, resolvedBaseURL, err := fetchDocument(ctx, client, caseURL)
	if err != nil {
		return domain.WorksheetPayload{}, fmt.Errorf("fetch case detail %s: %w", cleanDocket, err)
	}

	if err := validateCaseDetailDocument(doc, resolvedBaseURL); err != nil {
		return domain.WorksheetPayload{}, fmt.Errorf("case detail unavailable for %s: %w", cleanDocket, err)
	}

	parsed := ParseCaseDetailDoc(doc, resolvedBaseURL)
	if len(parsed.Worksheets) == 0 {
		return domain.WorksheetPayload{}, fmt.Errorf("%w: docket %s", domain.ErrNoWorksheetFound, cleanDocket)
	}

	latest := PickLatestWorksheet(parsed.Worksheets)
	pdfBytes, err := s.downloadPDF(ctx, client, latest.URL, caseURL)
	if err != nil {
		return domain.WorksheetPayload{}, fmt.Errorf("download worksheet pdf for %s: %w", cleanDocket, err)
	}

	return domain.WorksheetPayload{
		DocketNumber:      cleanDocket,
		SellerName:        parsed.SellerName,
		WorksheetDate:     latest.Date,
		PDFURL:            latest.URL,
		JudicialDocketURL: caseURL,
		PDFBytes:          pdfBytes,
	}, nil
}

func (s *CTCaseDetailScraper) downloadPDF(ctx context.Context, client *http.Client, pdfURL, referer string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pdfURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build pdf request: %w", err)
	}
	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Referer", referer)
	req.Header.Set("Accept", "application/pdf,*/*")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http get pdf: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected pdf status %d from %s", resp.StatusCode, pdfURL)
	}

	// Limit single PDF download to 25 MB to protect memory on small containers.
	data, err := io.ReadAll(io.LimitReader(resp.Body, 25<<20))
	if err != nil {
		return nil, fmt.Errorf("read pdf body: %w", err)
	}

	if !bytes.HasPrefix(data, []byte("%PDF")) {
		previewLen := len(data)
		if previewLen > 32 {
			previewLen = 32
		}
		return nil, fmt.Errorf("response is not a valid PDF (starts with %q)", string(data[:previewLen]))
	}
	return data, nil
}

// ParseCaseDetailFromReader parses a PublicCaseDetail HTML stream (exposed for unit tests).
func ParseCaseDetailFromReader(r io.Reader, baseURLStr string) (CaseDetailResult, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return CaseDetailResult{}, err
	}
	baseURL, err := url.Parse(baseURLStr)
	if err != nil {
		return CaseDetailResult{}, err
	}
	return ParseCaseDetailDoc(doc, baseURL), nil
}

// ParseCaseDetailDoc extracts SellerName (first Defendant D-01/D-xx) and all FORECLOSURE WORKSHEET links.
func ParseCaseDetailDoc(doc *goquery.Document, baseURL *url.URL) CaseDetailResult {
	var res CaseDetailResult

	// 1. Extract Seller Name (first Defendant D-01 / D-xx in Party & Appearance table)
	doc.Find("table tr").EachWithBreak(func(_ int, row *goquery.Selection) bool {
		cells := row.Find("td")
		if cells.Length() < 2 {
			return true
		}

		partyCode := collapseWhitespace(cells.Eq(0).Text())
		if !defendantCodeRegex.MatchString(partyCode) {
			return true
		}

		detailCell := cells.Eq(1)
		if nameSpan := detailCell.Find(`[id*="lblPtyPartyName"]`).First(); nameSpan.Length() > 0 {
			res.SellerName = collapseWhitespace(nameSpan.Text())
			if res.SellerName != "" {
				return false
			}
		}

		if bold := detailCell.Find("b, strong").First(); bold.Length() > 0 {
			res.SellerName = collapseWhitespace(bold.Text())
			if res.SellerName != "" {
				return false
			}
		}

		for _, line := range strings.Split(detailCell.Text(), "\n") {
			if trimmed := collapseWhitespace(line); trimmed != "" {
				res.SellerName = trimmed
				return false
			}
		}
		return true
	})

	// 2. Locate all FORECLOSURE WORKSHEET PDF links
	doc.Find("a[href]").Each(func(_ int, link *goquery.Selection) {
		title := collapseWhitespace(link.Text())
		if !strings.Contains(strings.ToUpper(title), "FORECLOSURE WORKSHEET") {
			return
		}

		rawHref, exists := link.Attr("href")
		if !exists || strings.TrimSpace(rawHref) == "" {
			return
		}

		parsedHref, err := url.Parse(strings.TrimSpace(rawHref))
		if err != nil {
			return
		}
		fullURL := parsedHref.String()
		if baseURL != nil {
			fullURL = baseURL.ResolveReference(parsedHref).String()
		}

		var dateStr string
		if row := link.Closest("tr"); row.Length() > 0 {
			cells := row.Find("td")
			if cells.Length() > 1 {
				dateStr = collapseWhitespace(cells.Eq(1).Text())
			} else if cells.Length() > 0 {
				dateStr = collapseWhitespace(cells.Eq(0).Text())
			}
		}

		res.Worksheets = append(res.Worksheets, WorksheetCandidate{
			Title: title,
			URL:   fullURL,
			Date:  dateStr,
		})
	})

	return res
}

// ValidateCaseDetailReader checks whether an HTML stream is a genuine CT Case Detail page
// rather than an ErrorPage.aspx redirect or maintenance banner (exposed for tests).
func ValidateCaseDetailReader(r io.Reader, resolvedURLStr string) error {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return err
	}
	var resolvedURL *url.URL
	if resolvedURLStr != "" {
		resolvedURL, _ = url.Parse(resolvedURLStr)
	}
	return validateCaseDetailDocument(doc, resolvedURL)
}

func validateCaseDetailDocument(doc *goquery.Document, resolvedURL *url.URL) error {
	if resolvedURL != nil && strings.Contains(strings.ToLower(resolvedURL.Path), "errorpage") {
		return fmt.Errorf("redirected to %s", resolvedURL.Path)
	}

	title := strings.ToLower(collapseWhitespace(doc.Find("title").Text()))
	if strings.Contains(title, "error page") {
		return fmt.Errorf("returned Error Page HTML")
	}
	if doc.Find(`[id*="pnlError"]`).Length() > 0 {
		return fmt.Errorf("returned error panel")
	}

	bodyLower := strings.ToLower(doc.Text())
	if strings.Contains(bodyLower, "the page can not be displayed") {
		return fmt.Errorf("ct court returned 'The Page Can Not Be Displayed'")
	}

	// Ensure we actually landed on a Case Detail document before treating 0 links as ErrNoWorksheetFound.
	hasCaseMarkers := doc.Find(`[id*="CaseDetail"], [id*="lblPtyPartyName"], [id*="gvParties"], [id*="gvMotions"]`).Length() > 0 ||
		strings.Contains(bodyLower, "party & appearance") ||
		strings.Contains(bodyLower, "motions / pleadings")
	if !hasCaseMarkers {
		return fmt.Errorf("unrecognized non-case-detail HTML response")
	}

	return nil
}

// PickLatestWorksheet selects the worksheet with the newest filed date (preserving original order on ties).
func PickLatestWorksheet(candidates []WorksheetCandidate) WorksheetCandidate {
	if len(candidates) == 0 {
		return WorksheetCandidate{}
	}

	type dated struct {
		item  WorksheetCandidate
		date  time.Time
		valid bool
		idx   int
	}

	list := make([]dated, len(candidates))
	hasValidDate := false
	for i, c := range candidates {
		t, ok := parseCourtDate(c.Date)
		if ok {
			hasValidDate = true
		}
		list[i] = dated{item: c, date: t, valid: ok, idx: i}
	}

	if !hasValidDate {
		return candidates[len(candidates)-1]
	}

	sort.SliceStable(list, func(i, j int) bool {
		if list[i].valid != list[j].valid {
			return list[i].valid
		}
		if list[i].valid && !list[i].date.Equal(list[j].date) {
			return list[i].date.After(list[j].date)
		}
		return list[i].idx > list[j].idx
	})

	return list[0].item
}

func parseCourtDate(raw string) (time.Time, bool) {
	cleaned := strings.TrimSpace(raw)
	for _, layout := range []string{"01/02/2006", "1/2/2006", "2006-01-02"} {
		if t, err := time.Parse(layout, cleaned); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
