package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"go-auction-scraper/internal/config"
	"go-auction-scraper/internal/handler"
	"go-auction-scraper/internal/scheduler"
	"go-auction-scraper/internal/scraper"
	"go-auction-scraper/internal/service"
	"go-auction-scraper/internal/storage"
	"go-auction-scraper/pkg/logger"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load configuration", slog.String("error", err.Error()))
		os.Exit(1)
	}

	log := logger.New(cfg.LogLevel)
	dbMode := "sqlite"
	if cfg.DatabaseURL != "" {
		dbMode = "postgres"
	}
	log.Info("configuration loaded",
		slog.String("port", cfg.AppPort),
		slog.String("db_mode", dbMode),
		slog.Int("town_workers", cfg.TownWorkers),
	)

	// Root context canceled automatically on SIGINT (Ctrl+C) or SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	repo, driver, err := storage.NewRepository(ctx, cfg.DatabaseURL, cfg.DBPath)
	if err != nil {
		log.Error("failed to initialize repository", slog.String("error", err.Error()))
		os.Exit(1)
	}
	log.Info("database repository connected", slog.String("driver", driver))
	defer func() {
		if closeErr := repo.Close(); closeErr != nil {
			log.Error("failed to close database", slog.String("error", closeErr.Error()))
		}
	}()

	courtScraper := scraper.NewCTCourtScraper(
		cfg.TownListURL,
		cfg.TownWorkers,
		cfg.RequestTimeout,
		log,
	)
	caseScraper := scraper.NewCTCaseDetailScraper(
		cfg.CaseDetailBaseURL,
		cfg.WorksheetWorkers,
		cfg.RequestTimeout,
		log,
	)
	pdfExtractor := scraper.NewMultiStagePDFExtractor(45*time.Second, log)

	pipeline := service.NewPipelineService(
		repo,
		courtScraper,
		caseScraper,
		pdfExtractor,
		service.PipelineOptions{
			MinEquity:             cfg.MinEquity,
			WorksheetWorkers:      cfg.WorksheetWorkers,
			NoWorksheetRetryAfter: time.Duration(cfg.NoWorksheetRetryHours) * time.Hour,
		},
		log,
	)
	worker := scheduler.NewWorker(pipeline, cfg.CycleCooldown, cfg.WatchdogTimeout, log)

	router := handler.NewRouter(handler.RouterDeps{
		Health:      handler.NewHealthHandler(worker, driver),
		Leads:       handler.NewLeadHandler(repo, log),
		Scrape:      handler.NewScrapeHandler(pipeline, log),
		CORSOrigins: cfg.CORSOrigins,
		Logger:      log,
	})

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		worker.Start(ctx)
	}()

	srv := &http.Server{
		Addr:              ":" + cfg.AppPort,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      15 * time.Minute,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Info("http server listening", slog.String("addr", "http://localhost:"+cfg.AppPort))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server error", slog.String("error", err.Error()))
			stop()
		}
	}()

	// Block until shutdown signal arrives.
	<-ctx.Done()
	log.Info("shutdown signal received; draining server and worker")

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("http server graceful shutdown failed", slog.String("error", err.Error()))
	}

	wg.Wait()
	log.Info("application stopped cleanly")
}
