package handler

import (
	"net/http"
	"time"

	"go-auction-scraper/internal/domain"
)

// HealthHandler reports server liveness and background worker heartbeat status.
type HealthHandler struct {
	heartbeat domain.HeartbeatReader
}

// NewHealthHandler constructs a HealthHandler using only HeartbeatReader (ISP).
func NewHealthHandler(heartbeat domain.HeartbeatReader) *HealthHandler {
	return &HealthHandler{heartbeat: heartbeat}
}

// Get handles GET /health.
func (h *HealthHandler) Get(w http.ResponseWriter, _ *http.Request) {
	payload := map[string]any{
		"status": "ok",
	}
	if h.heartbeat != nil {
		idle, lastAction, lastActivity := h.heartbeat.HeartbeatStatus()
		payload["worker_idle_seconds"] = int(idle.Seconds())
		payload["worker_last_action"] = lastAction
		payload["worker_last_activity"] = lastActivity.UTC().Format(time.RFC3339)
	}
	writeJSON(w, http.StatusOK, payload)
}
