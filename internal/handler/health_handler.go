package handler

import (
	"net/http"
	"time"

	"go-auction-scraper/internal/domain"
)

// HealthHandler reports server liveness, database driver, and background worker heartbeat status.
type HealthHandler struct {
	heartbeat domain.HeartbeatReader
	dbDriver  string
}

// NewHealthHandler constructs a HealthHandler using only HeartbeatReader (ISP).
func NewHealthHandler(heartbeat domain.HeartbeatReader, dbDriver string) *HealthHandler {
	return &HealthHandler{heartbeat: heartbeat, dbDriver: dbDriver}
}

// Get handles GET /health.
func (h *HealthHandler) Get(w http.ResponseWriter, _ *http.Request) {
	payload := map[string]any{
		"status": "ok",
	}
	if h.dbDriver != "" {
		payload["db_driver"] = h.dbDriver
	}
	if h.heartbeat != nil {
		idle, lastAction, lastActivity := h.heartbeat.HeartbeatStatus()
		payload["worker_idle_seconds"] = int(idle.Seconds())
		payload["worker_last_action"] = lastAction
		payload["worker_last_activity"] = lastActivity.UTC().Format(time.RFC3339)
	}
	writeJSON(w, http.StatusOK, payload)
}
