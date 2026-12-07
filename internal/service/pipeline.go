package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"go-auction-scraper/internal/domain"
)

// ErrCycleAlreadyRunning is returned when a scrape cycle is triggered while another is in progress.
var ErrCycleAlreadyRunning = errors.New("scrape cycle already running")

// PipelineService orchestrates DB pre-fetch, Step A, Step B, Step C early dedup, and saving new leads.
type PipelineService struct {
	repo    domain.LeadRepository
	scraper domain.CourtScraper
	logger  *slog.Logger
	mu      sync.Mutex
}

// NewPipelineService creates a new PipelineService with its required dependencies.
func NewPipelineService(
	repo domain.LeadRepository,
	courtScraper domain.CourtScraper,
	logger *slog.Logger,
) *PipelineService {
	return &PipelineService{
		repo:    repo,
		scraper: courtScraper,
		logger:  logger,
	}
}

// RunCycle executes one full Phase 1 cycle:
// 1. Pre-fetch existing leads from local DB into memory cache
// 2. Step A: Discover all town links
// 3. Step B: Scrape town foreclosure tables concurrently
// 4. Step C: Early duplicate skip against cache + save new leads to local DB
func (s *PipelineService) RunCycle(ctx context.Context, onProgress func(action string)) (domain.CycleSummary, error) {
	if !s.mu.TryLock() {
		return domain.CycleSummary{}, ErrCycleAlreadyRunning
	}
	defer s.mu.Unlock()

	startedAt := time.Now()
	report := func(msg string) {
		if onProgress != nil {
			onProgress(msg)
		}
	}

	// 1. Pre-fetch existing leads from local SQLite DB
	report("Pre-fetching existing leads from local database")
	cache, err := s.repo.LoadExistingCache(ctx)
	if err != nil {
		return domain.CycleSummary{}, fmt.Errorf("load existing leads cache: %w", err)
	}
	s.logger.Info("pre-fetched existing leads into memory cache",
		slog.Int("cached_dockets", len(cache.Dockets)),
		slog.Int("cached_addresses", len(cache.Addresses)),
	)

	// 2. Step A: Discover town links
	report("Step A: Discovering CT town links")
	townLinks, err := s.scraper.DiscoverTownLinks(ctx)
	if err != nil {
		return domain.CycleSummary{}, fmt.Errorf("step A discover town links: %w", err)
	}
	s.logger.Info("step A completed", slog.Int("towns_discovered", len(townLinks)))

	// 3. Step B: Scrape town foreclosure tables in parallel worker pool
	report(fmt.Sprintf("Step B: Scraping %d town pages", len(townLinks)))
	scrapeResult, err := s.scraper.ScrapeAllTowns(ctx, townLinks, onProgress)
	if err != nil {
		return domain.CycleSummary{}, fmt.Errorf("step B scrape towns: %w", err)
	}
	s.logger.Info("step B completed",
		slog.Int("towns_scraped", scrapeResult.TownsScraped),
		slog.Int("towns_failed", scrapeResult.TownsFailed),
		slog.Int("total_records", len(scrapeResult.Records)),
	)

	// 4. Step C: Early duplicate skip against pre-fetched cache + intra-batch dedup
	report("Step C: Filtering duplicates against local cache")
	newLeads := make([]domain.ForeclosureRecord, 0, len(scrapeResult.Records))
	duplicatesSkipped := 0

	for _, rec := range scrapeResult.Records {
		if cache.Contains(rec.DocketNumber, rec.PropertyAddress) {
			duplicatesSkipped++
			continue
		}

		// Update cache immediately so duplicates within the same scrape batch are also caught.
		cache.Add(rec.DocketNumber, rec.PropertyAddress)
		rec.DocketNumber = domain.CleanDocket(rec.DocketNumber)
		rec.NormalizedAddr = domain.NormalizeAddress(rec.PropertyAddress)
		newLeads = append(newLeads, rec)
	}

	// 5. Persist newly discovered non-duplicate leads
	report(fmt.Sprintf("Saving %d new leads to local database", len(newLeads)))
	savedCount, err := s.repo.SaveNewLeads(ctx, newLeads)
	if err != nil {
		return domain.CycleSummary{}, fmt.Errorf("save new leads: %w", err)
	}

	summary := domain.CycleSummary{
		TownsDiscovered:   len(townLinks),
		TownsScraped:      scrapeResult.TownsScraped,
		TownsFailed:       scrapeResult.TownsFailed,
		TotalScraped:      len(scrapeResult.Records),
		DuplicatesSkipped: duplicatesSkipped,
		NewSaved:          savedCount,
		DurationMs:        time.Since(startedAt).Milliseconds(),
		CompletedAt:       time.Now().UTC(),
	}

	s.logger.Info("step C completed",
		slog.Int("total_scraped", summary.TotalScraped),
		slog.Int("duplicates_skipped", summary.DuplicatesSkipped),
		slog.Int("new_saved", summary.NewSaved),
		slog.Int64("duration_ms", summary.DurationMs),
	)

	return summary, nil
}
