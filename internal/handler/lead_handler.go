package handler

import (
	"log/slog"
	"net/http"
	"strings"

	"go-auction-scraper/internal/domain"
)

// LeadHandler handles HTTP CRUD, filtering, and metadata endpoints for foreclosure leads.
type LeadHandler struct {
	repo   domain.LeadRepository
	logger *slog.Logger
}

// NewLeadHandler constructs a LeadHandler depending only on LeadRepository (ISP).
func NewLeadHandler(repo domain.LeadRepository, logger *slog.Logger) *LeadHandler {
	return &LeadHandler{
		repo:   repo,
		logger: logger,
	}
}

// List handles GET /api/v1/leads.
func (h *LeadHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := domain.LeadFilter{
		Query:  strings.TrimSpace(q.Get("q")),
		Town:   strings.TrimSpace(q.Get("town")),
		Status: strings.TrimSpace(q.Get("status")),
		Limit:  parseIntQuery(r, "limit", 50),
		Offset: parseIntQuery(r, "offset", 0),
	}

	leads, total, err := h.repo.ListLeads(r.Context(), filter)
	if err != nil {
		writeDomainError(w, h.logger, "fetch leads", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"total":   total,
		"count":   len(leads),
		"limit":   filter.Limit,
		"offset":  filter.Offset,
		"leads":   leads,
	})
}

// Meta handles GET /api/v1/leads/meta.
func (h *LeadHandler) Meta(w http.ResponseWriter, r *http.Request) {
	meta, err := h.repo.GetMeta(r.Context())
	if err != nil {
		writeDomainError(w, h.logger, "load lead metadata", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"meta":    meta,
	})
}

// GetByID handles GET /api/v1/leads/{id}.
func (h *LeadHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid lead id")
		return
	}

	lead, err := h.repo.GetLeadByID(r.Context(), id)
	if err != nil {
		writeDomainError(w, h.logger, "fetch lead", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"lead":    lead,
	})
}

// Create handles POST /api/v1/leads.
func (h *LeadHandler) Create(w http.ResponseWriter, r *http.Request) {
	var payload domain.ForeclosureRecord
	if err := decodeJSONBody(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	created, err := h.repo.CreateLead(r.Context(), payload)
	if err != nil {
		writeDomainError(w, h.logger, "create lead", err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"success": true,
		"lead":    created,
	})
}

// Update handles PUT /api/v1/leads/{id}.
func (h *LeadHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid lead id")
		return
	}

	var payload domain.ForeclosureRecord
	if err := decodeJSONBody(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	updated, err := h.repo.UpdateLead(r.Context(), id, payload)
	if err != nil {
		writeDomainError(w, h.logger, "update lead", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"lead":    updated,
	})
}

// Delete handles DELETE /api/v1/leads/{id}.
func (h *LeadHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid lead id")
		return
	}

	if err := h.repo.DeleteLead(r.Context(), id); err != nil {
		writeDomainError(w, h.logger, "delete lead", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"deleted": id,
	})
}

// DeleteBulk handles POST /api/v1/leads/bulk-delete.
func (h *LeadHandler) DeleteBulk(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if len(body.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "ids array must contain at least one lead id")
		return
	}

	deletedCount, err := h.repo.DeleteLeads(r.Context(), body.IDs)
	if err != nil {
		writeDomainError(w, h.logger, "delete selected leads", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success":       true,
		"deleted_count": deletedCount,
	})
}

// DeleteAll handles DELETE /api/v1/leads.
func (h *LeadHandler) DeleteAll(w http.ResponseWriter, r *http.Request) {
	deletedCount, err := h.repo.DeleteAllLeads(r.Context())
	if err != nil {
		writeDomainError(w, h.logger, "delete all leads", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success":       true,
		"deleted_count": deletedCount,
	})
}
