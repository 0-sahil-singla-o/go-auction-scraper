package handler

import (
	"log/slog"
	"net/http"
)

// RouterDeps bundles focused HTTP handlers and transport configuration for route registration.
type RouterDeps struct {
	Health      *HealthHandler
	Leads       *LeadHandler
	Scrape      *ScrapeHandler
	CORSOrigins []string
	Logger      *slog.Logger
}

// NewRouter registers all REST endpoints on a Go 1.22+ ServeMux and wraps them with middleware.
func NewRouter(deps RouterDeps) http.Handler {
	mux := http.NewServeMux()

	if deps.Health != nil {
		mux.HandleFunc("GET /health", deps.Health.Get)
	}

	if deps.Leads != nil {
		mux.HandleFunc("GET /api/v1/leads", deps.Leads.List)
		mux.HandleFunc("POST /api/v1/leads", deps.Leads.Create)
		mux.HandleFunc("DELETE /api/v1/leads", deps.Leads.DeleteAll)
		mux.HandleFunc("POST /api/v1/leads/bulk-delete", deps.Leads.DeleteBulk)
		mux.HandleFunc("GET /api/v1/leads/meta", deps.Leads.Meta)
		mux.HandleFunc("GET /api/v1/leads/{id}", deps.Leads.GetByID)
		mux.HandleFunc("PUT /api/v1/leads/{id}", deps.Leads.Update)
		mux.HandleFunc("DELETE /api/v1/leads/{id}", deps.Leads.Delete)
	}

	if deps.Scrape != nil {
		mux.HandleFunc("POST /api/v1/scrape/run", deps.Scrape.TriggerRun)
	}

	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "endpoint not found")
	})

	var h http.Handler = mux
	h = loggingMiddleware(deps.Logger, h)
	h = corsMiddleware(deps.CORSOrigins, h)
	h = recoverPanicMiddleware(deps.Logger, h)
	return h
}
