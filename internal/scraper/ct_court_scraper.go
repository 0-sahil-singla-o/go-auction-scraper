package scraper

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"go-auction-scraper/internal/domain"
)

// CTCourtScraper fetches CT Judicial Branch town lists and pending foreclosure tables over HTTP.
type CTCourtScraper struct {
	client      *http.Client
	townListURL string
	workers     int
	logger      *slog.Logger
}

// NewCTCourtScraper constructs a scraper with connection pooling and request timeouts.
func NewCTCourtScraper(townListURL string, workers int, timeout time.Duration, logger *slog.Logger) *CTCourtScraper {
	if workers < 1 {
		workers = 1
	}

	return &CTCourtScraper{
		client:      newHTTPClient(workers, timeout),
		townListURL: townListURL,
		workers:     workers,
		logger:      logger,
	}
}

// DiscoverTownLinks implements Step A: opens the town list page and collects all PendPostbyTownDetails URLs.
func (s *CTCourtScraper) DiscoverTownLinks(ctx context.Context) ([]domain.TownLink, error) {
	doc, baseURL, err := fetchDocument(ctx, s.client, s.townListURL)
	if err != nil {
		return nil, fmt.Errorf("fetch town list: %w", err)
	}

	links := ParseTownLinksFromDoc(doc, baseURL)
	if len(links) == 0 {
		return nil, fmt.Errorf("no town links found on %s", s.townListURL)
	}
	return links, nil
}

// ScrapeAllTowns implements Step B: uses a bounded worker pool to scrape all town detail pages concurrently.
func (s *CTCourtScraper) ScrapeAllTowns(
	ctx context.Context,
	links []domain.TownLink,
	onProgress func(action string),
) (domain.ScrapeResult, error) {
	if len(links) == 0 {
		return domain.ScrapeResult{}, nil
	}

	type townOutcome struct {
		town    string
		records []domain.ForeclosureRecord
		err     error
	}

	workerCount := s.workers
	if len(links) < workerCount {
		workerCount = len(links)
	}

	jobs := make(chan domain.TownLink, len(links))
	results := make(chan townOutcome, len(links))

	var wg sync.WaitGroup
	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for link := range jobs {
				if ctx.Err() != nil {
					results <- townOutcome{town: link.Town, err: ctx.Err()}
					continue
				}

				records, err := s.ScrapeTown(ctx, link)
				if err != nil {
					s.logger.Warn("failed to scrape town",
						slog.Int("worker", workerID),
						slog.String("town", link.Town),
						slog.String("url", link.URL),
						slog.String("error", err.Error()),
					)
				} else if onProgress != nil {
					onProgress(fmt.Sprintf("Scraped town %s (%d records)", link.Town, len(records)))
				}

				results <- townOutcome{
					town:    link.Town,
					records: records,
					err:     err,
				}
			}
		}(i + 1)
	}

	for _, link := range links {
		jobs <- link
	}
	close(jobs)

	go func() {
		wg.Wait()
		close(results)
	}()

	var agg domain.ScrapeResult
	for out := range results {
		if out.err != nil {
			agg.TownsFailed++
			continue
		}
		agg.TownsScraped++
		agg.Records = append(agg.Records, out.records...)
	}

	if ctx.Err() != nil {
		return agg, ctx.Err()
	}
	return agg, nil
}

// ScrapeTown fetches and parses a single town's pending foreclosure table.
func (s *CTCourtScraper) ScrapeTown(ctx context.Context, link domain.TownLink) ([]domain.ForeclosureRecord, error) {
	doc, _, err := fetchDocument(ctx, s.client, link.URL)
	if err != nil {
		return nil, fmt.Errorf("fetch town %q: %w", link.Town, err)
	}

	return ParseTownDetailDoc(doc, link.Town, link.URL, time.Now().UTC()), nil
}
