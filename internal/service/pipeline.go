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

// PipelineOptions tunes Step D/E/F concurrency, equity filtering, and cache retry behavior.
type PipelineOptions struct {
	MinEquity             float64
	WorksheetWorkers      int
	NoWorksheetRetryAfter time.Duration
}

// PipelineService orchestrates DB pre-fetch, Steps A-F, early dedup, PDF extraction, and saving qualified leads.
type PipelineService struct {
	repo         domain.LeadRepository
	courtScraper domain.CourtScraper
	caseScraper  domain.CaseDetailScraper
	pdfExtractor domain.PDFExtractor
	opts         PipelineOptions
	logger       *slog.Logger
	mu           sync.Mutex
}

// NewPipelineService creates a new PipelineService with its required domain ports.
func NewPipelineService(
	repo domain.LeadRepository,
	courtScraper domain.CourtScraper,
	caseScraper domain.CaseDetailScraper,
	pdfExtractor domain.PDFExtractor,
	opts PipelineOptions,
	logger *slog.Logger,
) *PipelineService {
	if opts.WorksheetWorkers < 1 {
		opts.WorksheetWorkers = 3
	}
	if opts.NoWorksheetRetryAfter <= 0 {
		opts.NoWorksheetRetryAfter = 24 * time.Hour
	}

	return &PipelineService{
		repo:         repo,
		courtScraper: courtScraper,
		caseScraper:  caseScraper,
		pdfExtractor: pdfExtractor,
		opts:         opts,
		logger:       logger,
	}
}

// RunCycle executes one full scrape + PDF extraction + equity filter cycle:
//  1. Pre-fetch existing leads & evaluated dockets into memory cache
//  2. Step A: Discover all town links
//  3. Step B: Scrape town foreclosure tables concurrently
//  4. Step C: Early duplicate skip against cache
//  5. Step D & E: Fetch Case Detail, download latest Worksheet PDF, extract financial fields (no AI)
//  6. Step F: Filter TrueEquity >= MinEquity, build Podio notes, and persist qualified leads + evaluated cache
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

	// 1. Pre-fetch existing leads + evaluated dockets
	report("Pre-fetching existing leads and evaluated dockets")
	cache, err := s.repo.LoadExistingCache(ctx, s.opts.NoWorksheetRetryAfter)
	if err != nil {
		return domain.CycleSummary{}, fmt.Errorf("load existing leads cache: %w", err)
	}
	s.logger.Info("pre-fetched existing leads into memory cache",
		slog.Int("cached_dockets", len(cache.Dockets)),
		slog.Int("cached_addresses", len(cache.Addresses)),
	)

	// 2. Step A: Discover town links
	report("Step A: Discovering CT town links")
	townLinks, err := s.courtScraper.DiscoverTownLinks(ctx)
	if err != nil {
		return domain.CycleSummary{}, fmt.Errorf("step A discover town links: %w", err)
	}
	s.logger.Info("step A completed", slog.Int("towns_discovered", len(townLinks)))

	// 3. Step B: Scrape town foreclosure tables in parallel worker pool
	report(fmt.Sprintf("Step B: Scraping %d town pages", len(townLinks)))
	scrapeResult, err := s.courtScraper.ScrapeAllTowns(ctx, townLinks, onProgress)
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
	pending := make([]domain.ForeclosureRecord, 0, len(scrapeResult.Records))
	duplicatesSkipped := 0

	for _, rec := range scrapeResult.Records {
		if cache.Contains(rec.DocketNumber, rec.PropertyAddress) {
			duplicatesSkipped++
			continue
		}
		cache.Add(rec.DocketNumber, rec.PropertyAddress)
		rec.DocketNumber = domain.CleanDocket(rec.DocketNumber)
		rec.NormalizedAddr = domain.NormalizeAddress(rec.PropertyAddress)
		pending = append(pending, rec)
	}

	s.logger.Info("step C early skip completed",
		slog.Int("duplicates_skipped", duplicatesSkipped),
		slog.Int("new_dockets_to_evaluate", len(pending)),
	)

	// 5. Step D & E & F: Fetch Case Details, extract PDF fields, filter by TrueEquity >= MinEquity,
	//    and flush qualified leads + evaluated dockets incrementally in small batches.
	evalStats, err := s.evaluateAndSavePending(ctx, pending, report)
	if err != nil {
		return domain.CycleSummary{}, err
	}

	summary := domain.CycleSummary{
		TownsDiscovered:     len(townLinks),
		TownsScraped:        scrapeResult.TownsScraped,
		TownsFailed:         scrapeResult.TownsFailed,
		TotalScraped:        len(scrapeResult.Records),
		DuplicatesSkipped:   duplicatesSkipped,
		WorksheetsAttempted: len(pending),
		WorksheetsSucceeded: evalStats.succeeded,
		WorksheetsFailed:    evalStats.failed,
		NoWorksheetSkipped:  evalStats.noWorksheet,
		LowEquitySkipped:    evalStats.lowEquity,
		NewSaved:            evalStats.newSaved,
		DurationMs:          time.Since(startedAt).Milliseconds(),
		CompletedAt:         time.Now().UTC(),
	}

	s.logger.Info("foreclosure pipeline completed",
		slog.Int("total_scraped", summary.TotalScraped),
		slog.Int("duplicates_skipped", summary.DuplicatesSkipped),
		slog.Int("worksheets_attempted", summary.WorksheetsAttempted),
		slog.Int("worksheets_succeeded", summary.WorksheetsSucceeded),
		slog.Int("no_worksheet_skipped", summary.NoWorksheetSkipped),
		slog.Int("low_equity_skipped", summary.LowEquitySkipped),
		slog.Int("worksheets_failed", summary.WorksheetsFailed),
		slog.Int("new_saved", summary.NewSaved),
		slog.Int64("duration_ms", summary.DurationMs),
	)

	return summary, nil
}

const evalFlushBatchSize = 10

type evalBatchResult struct {
	newSaved    int
	succeeded   int
	failed      int
	noWorksheet int
	lowEquity   int
}

func (s *PipelineService) evaluateAndSavePending(
	ctx context.Context,
	pending []domain.ForeclosureRecord,
	report func(string),
) (evalBatchResult, error) {
	var res evalBatchResult
	if len(pending) == 0 {
		return res, nil
	}

	type recordOutcome struct {
		lead      *domain.ForeclosureRecord
		evaluated *domain.EvaluatedDocket
		succeeded bool
		failed    bool
		noWS      bool
		lowEquity bool
	}

	workerCount := s.opts.WorksheetWorkers
	if len(pending) < workerCount {
		workerCount = len(pending)
	}

	jobs := make(chan domain.ForeclosureRecord, len(pending))
	outcomes := make(chan recordOutcome, len(pending))

	var wg sync.WaitGroup
	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for rec := range jobs {
				if ctx.Err() != nil {
					return
				}

				wsPayload, err := s.caseScraper.FetchWorksheet(ctx, rec.DocketNumber)
				if err != nil {
					if errors.Is(err, domain.ErrNoWorksheetFound) {
						s.logger.Info("no foreclosure worksheet posted yet",
							slog.Int("worker", workerID),
							slog.String("docket", rec.DocketNumber),
						)
						outcomes <- recordOutcome{
							noWS: true,
							evaluated: &domain.EvaluatedDocket{
								DocketNumber:    rec.DocketNumber,
								NormalizedAddr:  rec.NormalizedAddr,
								WorksheetStatus: domain.EvalStatusNoWorksheet,
								EvaluatedAt:     time.Now().UTC(),
							},
						}
						continue
					}

					s.logger.Warn("failed to fetch case detail or worksheet pdf",
						slog.Int("worker", workerID),
						slog.String("docket", rec.DocketNumber),
						slog.String("error", err.Error()),
					)
					outcomes <- recordOutcome{failed: true}
					continue
				}

				fields, err := s.pdfExtractor.Extract(ctx, wsPayload.PDFBytes, rec.DocketNumber)
				if err != nil {
					s.logger.Warn("failed to extract worksheet fields",
						slog.Int("worker", workerID),
						slog.String("docket", rec.DocketNumber),
						slog.String("error", err.Error()),
					)
					outcomes <- recordOutcome{failed: true}
					continue
				}

				rec.SellerName = wsPayload.SellerName
				rec.WorksheetDate = wsPayload.WorksheetDate
				rec.PDFURL = wsPayload.PDFURL
				rec.JudicialDocketURL = wsPayload.JudicialDocketURL
				rec.FairMarketValue = fields.FairMarketValue
				rec.UpdatedDebt = fields.UpdatedDebt
				rec.TotalDebt = fields.TotalDebt
				rec.WorksheetEquity = fields.WorksheetEquity
				rec.SubsequentEncumbrances = fields.SubsequentEncumbrances
				rec.TrueEquity = fields.TrueEquity
				rec.ExtractionMethod = fields.ExtractionMethod
				rec.OCRUsed = fields.OCRUsed
				rec.Status = domain.StatusNew
				rec.Notes = domain.FormatPodioNotes(rec)

				report(fmt.Sprintf("Evaluated docket %s (True Equity: $%.0f via %s)", rec.DocketNumber, rec.TrueEquity, rec.ExtractionMethod))

				if rec.TrueEquity >= s.opts.MinEquity {
					s.logger.Info("qualified lead found",
						slog.String("docket", rec.DocketNumber),
						slog.String("seller", rec.SellerName),
						slog.Float64("fmv", rec.FairMarketValue),
						slog.Float64("total_debt", rec.TotalDebt),
						slog.Float64("true_equity", rec.TrueEquity),
						slog.String("method", rec.ExtractionMethod),
					)
					recCopy := rec
					outcomes <- recordOutcome{
						succeeded: true,
						lead:      &recCopy,
						evaluated: &domain.EvaluatedDocket{
							DocketNumber:    rec.DocketNumber,
							NormalizedAddr:  rec.NormalizedAddr,
							WorksheetStatus: domain.EvalStatusQualified,
							TrueEquity:      rec.TrueEquity,
							EvaluatedAt:     time.Now().UTC(),
						},
					}
				} else {
					s.logger.Info("skipping lead below min equity",
						slog.String("docket", rec.DocketNumber),
						slog.Float64("true_equity", rec.TrueEquity),
						slog.Float64("min_equity", s.opts.MinEquity),
					)
					outcomes <- recordOutcome{
						succeeded: true,
						lowEquity: true,
						evaluated: &domain.EvaluatedDocket{
							DocketNumber:    rec.DocketNumber,
							NormalizedAddr:  rec.NormalizedAddr,
							WorksheetStatus: domain.EvalStatusLowEquity,
							TrueEquity:      rec.TrueEquity,
							EvaluatedAt:     time.Now().UTC(),
						},
					}
				}
			}
		}(i + 1)
	}

	for _, rec := range pending {
		jobs <- rec
	}
	close(jobs)

	go func() {
		wg.Wait()
		close(outcomes)
	}()

	leadBatch := make([]domain.ForeclosureRecord, 0, evalFlushBatchSize)
	evalBatch := make([]domain.EvaluatedDocket, 0, evalFlushBatchSize)

	flush := func() error {
		if len(leadBatch) > 0 {
			saved, err := s.repo.SaveNewLeads(ctx, leadBatch)
			if err != nil {
				return fmt.Errorf("save qualified leads: %w", err)
			}
			res.newSaved += saved
			leadBatch = leadBatch[:0]
		}
		if len(evalBatch) > 0 {
			if err := s.repo.SaveEvaluatedDockets(ctx, evalBatch); err != nil {
				return fmt.Errorf("save evaluated dockets: %w", err)
			}
			evalBatch = evalBatch[:0]
		}
		return nil
	}

	for out := range outcomes {
		if out.succeeded {
			res.succeeded++
		}
		if out.failed {
			res.failed++
		}
		if out.noWS {
			res.noWorksheet++
		}
		if out.lowEquity {
			res.lowEquity++
		}
		if out.lead != nil {
			leadBatch = append(leadBatch, *out.lead)
		}
		if out.evaluated != nil {
			evalBatch = append(evalBatch, *out.evaluated)
		}

		if len(leadBatch) >= evalFlushBatchSize || len(evalBatch) >= evalFlushBatchSize {
			if err := flush(); err != nil {
				return res, err
			}
		}
	}

	if err := flush(); err != nil {
		return res, err
	}

	return res, nil
}
