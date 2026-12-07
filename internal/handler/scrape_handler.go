package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"go-auction-scraper/internal/domain"
	"go-auction-scraper/internal/service"
)

// ScrapeHandler handles on-demand scrape execution requests.
type ScrapeHandler struct {
	runner domain.ScrapeRunner
	logger *slog.Logger
}

// NewScrapeHandler constructs a ScrapeHandler depending only on ScrapeRunner (ISP).
func NewScrapeHandler(runner domain.ScrapeRunner, logger *slog.Logger) *ScrapeHandler {
	return &ScrapeHandler{
		runner: runner,
		logger: logger,
	}
}

// TriggerRun handles POST /api/v1/scrape/run.
func (h *ScrapeHandler) TriggerRun(w http.ResponseWriter, r *http.Request) {
	if h.runner == nil {
		writeError(w, http.StatusServiceUnavailable, "scraper pipeline unavailable")
		return
	}

	summary, err := h.runner.RunCycle(r.Context(), nil)
	if err != nil {
		if errors.Is(err, service.ErrCycleAlreadyRunning) {
			writeError(w, http.StatusConflict, "a scrape cycle is already in progress")
			return
		}
		h.logger.Error("manual scrape failed", slog.String("error", err.Error()))
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"summary": summary,
	})
}
