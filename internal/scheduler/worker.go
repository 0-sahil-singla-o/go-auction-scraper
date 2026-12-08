package scheduler

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"go-auction-scraper/internal/domain"
	"go-auction-scraper/internal/service"
)

// Worker runs the continuous scraping loop with cooldowns and an inactivity watchdog.
type Worker struct {
	pipeline        domain.ScrapeRunner
	cooldown        time.Duration
	watchdogTimeout time.Duration
	heartbeat       *Heartbeat
	logger          *slog.Logger
}

// NewWorker constructs a continuous background scraping worker.
func NewWorker(
	pipeline domain.ScrapeRunner,
	cooldown time.Duration,
	watchdogTimeout time.Duration,
	logger *slog.Logger,
) *Worker {
	return &Worker{
		pipeline:        pipeline,
		cooldown:        cooldown,
		watchdogTimeout: watchdogTimeout,
		heartbeat:       NewHeartbeat(),
		logger:          logger,
	}
}

// HeartbeatStatus exposes the current heartbeat snapshot (implements domain.HeartbeatReader).
func (w *Worker) HeartbeatStatus() (idle time.Duration, lastAction string, lastActivity time.Time) {
	return w.heartbeat.Status()
}

// Start runs the continuous foreclosure scrape loop until ctx is canceled.
func (w *Worker) Start(ctx context.Context) {
	w.logger.Info("starting continuous foreclosure worker",
		slog.Duration("cooldown", w.cooldown),
		slog.Duration("watchdog_timeout", w.watchdogTimeout),
	)

	for {
		if ctx.Err() != nil {
			w.logger.Info("worker stopping due to shutdown signal")
			return
		}

		w.runSingleCycle(ctx)

		if ctx.Err() != nil {
			w.logger.Info("worker stopping after cycle")
			return
		}

		w.logger.Info("cooling down before next cycle", slog.Duration("cooldown", w.cooldown))
		select {
		case <-ctx.Done():
			w.logger.Info("worker cooldown interrupted by shutdown signal")
			return
		case <-time.After(w.cooldown):
		}
	}
}

func (w *Worker) runSingleCycle(parentCtx context.Context) {
	w.heartbeat.Record("starting new foreclosure cycle")

	cycleCtx, cancelCycle := context.WithCancel(parentCtx)
	defer cancelCycle()

	done := make(chan struct{})
	defer close(done)

	checkInterval := w.watchdogCheckInterval()
	go w.watchInactivity(parentCtx, cycleCtx, cancelCycle, done, checkInterval)

	summary, err := w.pipeline.RunCycle(cycleCtx, w.heartbeat.Record)
	if err != nil {
		if errors.Is(err, service.ErrCycleAlreadyRunning) {
			w.logger.Warn("skipping scheduled cycle because a manual cycle is already running")
			return
		}
		if errors.Is(err, context.Canceled) && parentCtx.Err() != nil {
			w.logger.Info("cycle canceled due to application shutdown")
			return
		}
		w.logger.Error("foreclosure cycle failed", slog.String("error", err.Error()))
		return
	}

	w.heartbeat.Record("cycle completed")
	w.logger.Info("foreclosure cycle summary",
		slog.Int("towns_discovered", summary.TownsDiscovered),
		slog.Int("towns_scraped", summary.TownsScraped),
		slog.Int("towns_failed", summary.TownsFailed),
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
}

func (w *Worker) watchdogCheckInterval() time.Duration {
	interval := w.watchdogTimeout / 10
	if interval < 5*time.Second {
		return 5 * time.Second
	}
	if interval > 30*time.Second {
		return 30 * time.Second
	}
	return interval
}

func (w *Worker) watchInactivity(
	parentCtx context.Context,
	_ context.Context,
	cancelCycle context.CancelFunc,
	done <-chan struct{},
	checkInterval time.Duration,
) {
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()

	for {
		select {
		case <-done:
			return
		case <-parentCtx.Done():
			return
		case <-ticker.C:
			idle, action, _ := w.heartbeat.Status()
			if idle > w.watchdogTimeout {
				w.logger.Error("watchdog inactivity timeout exceeded; aborting stuck cycle",
					slog.Duration("idle", idle),
					slog.String("last_action", action),
				)
				cancelCycle()
				return
			}
		}
	}
}
