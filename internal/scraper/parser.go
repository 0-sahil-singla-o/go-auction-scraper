package scraper

import (
	"io"
	"net/url"
	"regexp"
	"strings"
	"time"

	"go-auction-scraper/internal/domain"

	"github.com/PuerkitoBio/goquery"
)

var docketRegex = regexp.MustCompile(`^[A-Z]{2,4}-?CV-?\d{2}-?\d+`)

// ParseTownLinksFromReader parses town links from an HTML reader (exposed for unit tests).
func ParseTownLinksFromReader(r io.Reader, baseURLStr string) ([]domain.TownLink, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return nil, err
	}
	baseURL, err := url.Parse(baseURLStr)
	if err != nil {
		return nil, err
	}
	return ParseTownLinksFromDoc(doc, baseURL), nil
}

// ParseTownLinksFromDoc extracts and deduplicates all PendPostbyTownDetails links.
func ParseTownLinksFromDoc(doc *goquery.Document, baseURL *url.URL) []domain.TownLink {
	seen := make(map[string]struct{})
	var links []domain.TownLink

	doc.Find(`a[href*="PendPostbyTownDetails"]`).Each(func(_ int, sel *goquery.Selection) {
		rawHref, exists := sel.Attr("href")
		if !exists {
			return
		}

		trimmedHref := strings.TrimSpace(rawHref)
		town := collapseWhitespace(sel.Text())
		if town == "" || trimmedHref == "" {
			return
		}

		// Encode internal spaces safely if town name contains spaces in query param
		safeHref := strings.ReplaceAll(trimmedHref, " ", "%20")
		parsedHref, err := url.Parse(safeHref)
		if err != nil {
			return
		}

		fullURL := parsedHref.String()
		if baseURL != nil {
			fullURL = baseURL.ResolveReference(parsedHref).String()
		}

		if _, dup := seen[fullURL]; dup {
			return
		}
		seen[fullURL] = struct{}{}

		links = append(links, domain.TownLink{
			Town: town,
			URL:  fullURL,
		})
	})

	return links
}

// ParseTownDetailFromReader parses foreclosure rows from an HTML reader (exposed for unit tests).
func ParseTownDetailFromReader(r io.Reader, town, sourceURL string, scrapedAt time.Time) ([]domain.ForeclosureRecord, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return nil, err
	}
	return ParseTownDetailDoc(doc, town, sourceURL, scrapedAt), nil
}

// ParseTownDetailDoc extracts foreclosure rows using primary docket-link detection + table header fallback.
func ParseTownDetailDoc(doc *goquery.Document, town, sourceURL string, scrapedAt time.Time) []domain.ForeclosureRecord {
	// Replace <br> tags with a space so dates/times and "SALE:<br>ADDRESS:" don't concatenate.
	doc.Find("br").ReplaceWithHtml(" ")

	if records := parseByDocketLinks(doc, town, sourceURL, scrapedAt); len(records) > 0 {
		return records
	}
	return parseByTableHeaders(doc, town, sourceURL, scrapedAt)
}

func parseByDocketLinks(doc *goquery.Document, town, sourceURL string, scrapedAt time.Time) []domain.ForeclosureRecord {
	var records []domain.ForeclosureRecord

	doc.Find("table tr").Each(func(_ int, row *goquery.Selection) {
		cells := row.Find("td")
		if cells.Length() < 3 {
			return
		}

		docketIdx := -1
		var docketNumber string

		cells.EachWithBreak(func(idx int, cell *goquery.Selection) bool {
			link := cell.Find("a").First()
			if link.Length() == 0 {
				return true
			}
			text := domain.CleanDocket(link.Text())
			href, _ := link.Attr("href")
			if len(text) > 4 && (docketRegex.MatchString(text) ||
				strings.Contains(href, "PendPostbyDocketNo") ||
				strings.Contains(href, "CaseDetail")) {
				docketIdx = idx
				docketNumber = text
				return false
			}
			return true
		})

		if docketIdx == -1 || docketNumber == "" {
			return
		}

		var saleDate string
		if docketIdx-1 >= 0 {
			saleDate = collapseWhitespace(cells.Eq(docketIdx - 1).Text())
		}

		var typeOfSale, propertyAddress string
		if docketIdx+1 < cells.Length() {
			combined := collapseWhitespace(cells.Eq(docketIdx + 1).Text())
			typeOfSale, propertyAddress = splitTypeAndAddress(combined)
		}

		records = append(records, domain.ForeclosureRecord{
			Town:            town,
			SourceURL:       sourceURL,
			DocketNumber:    docketNumber,
			SaleDate:        saleDate,
			TypeOfSale:      typeOfSale,
			PropertyAddress: propertyAddress,
			NormalizedAddr:  domain.NormalizeAddress(propertyAddress),
			ScrapedAt:       scrapedAt,
		})
	})

	return records
}

func parseByTableHeaders(doc *goquery.Document, town, sourceURL string, scrapedAt time.Time) []domain.ForeclosureRecord {
	var records []domain.ForeclosureRecord

	doc.Find("table").EachWithBreak(func(_ int, table *goquery.Selection) bool {
		rows := table.Find("tr")
		if rows.Length() < 2 {
			return true
		}

		headerIdx, docketCol, dateCol, typeAddrCol := -1, -1, -1, -1
		for ri := 0; ri < rows.Length() && ri < 5; ri++ {
			rows.Eq(ri).Find("th, td").Each(func(ci int, c *goquery.Selection) {
				txt := strings.ToLower(collapseWhitespace(c.Text()))
				switch {
				case strings.Contains(txt, "docket"):
					headerIdx = ri
					docketCol = ci
				case strings.Contains(txt, "sale date") || strings.Contains(txt, "date"):
					dateCol = ci
				case strings.Contains(txt, "type") || strings.Contains(txt, "address"):
					typeAddrCol = ci
				}
			})
			if headerIdx != -1 {
				break
			}
		}

		if headerIdx == -1 || docketCol == -1 {
			return true
		}

		for ri := headerIdx + 1; ri < rows.Length(); ri++ {
			cells := rows.Eq(ri).Find("td")
			if cells.Length() == 0 || docketCol >= cells.Length() {
				continue
			}

			docket := domain.CleanDocket(cells.Eq(docketCol).Text())
			if docket == "" {
				continue
			}

			var saleDate string
			if dateCol >= 0 && dateCol < cells.Length() {
				saleDate = collapseWhitespace(cells.Eq(dateCol).Text())
			}

			var typeOfSale, propertyAddress string
			if typeAddrCol >= 0 && typeAddrCol < cells.Length() {
				combined := collapseWhitespace(cells.Eq(typeAddrCol).Text())
				typeOfSale, propertyAddress = splitTypeAndAddress(combined)
			}

			records = append(records, domain.ForeclosureRecord{
				Town:            town,
				SourceURL:       sourceURL,
				DocketNumber:    docket,
				SaleDate:        saleDate,
				TypeOfSale:      typeOfSale,
				PropertyAddress: propertyAddress,
				NormalizedAddr:  domain.NormalizeAddress(propertyAddress),
				ScrapedAt:       scrapedAt,
			})
		}

		return len(records) == 0
	})

	return records
}

func splitTypeAndAddress(combined string) (typeOfSale, propertyAddress string) {
	if combined == "" {
		return "", ""
	}
	upper := strings.ToUpper(combined)
	idx := strings.Index(upper, "ADDRESS:")
	if idx == -1 {
		return combined, ""
	}
	typeOfSale = strings.TrimSpace(combined[:idx])
	propertyAddress = strings.TrimSpace(combined[idx+len("ADDRESS:"):])
	return typeOfSale, propertyAddress
}

func collapseWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
