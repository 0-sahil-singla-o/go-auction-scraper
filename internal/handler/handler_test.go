package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"go-auction-scraper/internal/domain"
	"go-auction-scraper/internal/handler"
	"go-auction-scraper/internal/storage"
)

func newTestServer(t *testing.T) (*httptest.Server, *storage.SQLiteRepo) {
	t.Helper()
	ctx := context.Background()
	repo, err := storage.NewSQLiteRepo(ctx, filepath.Join(t.TempDir(), "handler_test.db"))
	if err != nil {
		t.Fatalf("NewSQLiteRepo error: %v", err)
	}
	t.Cleanup(func() { _ = repo.Close() })

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := handler.NewRouter(handler.RouterDeps{
		Health:      handler.NewHealthHandler(nil, "sqlite"),
		Leads:       handler.NewLeadHandler(repo, log),
		Scrape:      handler.NewScrapeHandler(nil, log),
		CORSOrigins: []string{"http://localhost:5173"},
		Logger:      log,
	})
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv, repo
}

func TestHandler_CRUDAndCORS(t *testing.T) {
	srv, _ := newTestServer(t)

	// 1. CORS preflight for separate React frontend
	optReq, _ := http.NewRequest(http.MethodOptions, srv.URL+"/api/v1/leads", nil)
	optReq.Header.Set("Origin", "http://localhost:5173")
	optResp, err := http.DefaultClient.Do(optReq)
	if err != nil {
		t.Fatalf("OPTIONS error: %v", err)
	}
	defer optResp.Body.Close()
	if optResp.StatusCode != http.StatusNoContent {
		t.Fatalf("OPTIONS status = %d, want 204", optResp.StatusCode)
	}
	if got := optResp.Header.Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("CORS Allow-Origin = %q, want http://localhost:5173", got)
	}

	// 2. Create lead via POST /api/v1/leads
	createPayload := `{"docket_number":"NNHCV260001","property_address":"10 Elm St, New Haven 06511","town":"New Haven","status":"Qualified","notes":"Test note"}`
	resp, err := http.Post(srv.URL+"/api/v1/leads", "application/json", strings.NewReader(createPayload))
	if err != nil {
		t.Fatalf("POST /api/v1/leads error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/v1/leads status = %d, want 201", resp.StatusCode)
	}

	var created struct {
		Success bool                     `json:"success"`
		Lead    domain.ForeclosureRecord `json:"lead"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	if created.Lead.ID == 0 || created.Lead.Status != "Qualified" {
		t.Fatalf("unexpected created lead: %+v", created.Lead)
	}

	// 3. Update lead via PUT /api/v1/leads/{id}
	updatePayload := `{"docket_number":"NNHCV260001","property_address":"12 Elm St, New Haven 06511","town":"New Haven","status":"Contacted","notes":"Updated note"}`
	req, _ := http.NewRequest(http.MethodPut, fmt.Sprintf("%s/api/v1/leads/%d", srv.URL, created.Lead.ID), bytes.NewBufferString(updatePayload))
	req.Header.Set("Content-Type", "application/json")
	putResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PUT error: %v", err)
	}
	defer putResp.Body.Close()
	if putResp.StatusCode != http.StatusOK {
		t.Fatalf("PUT status = %d, want 200", putResp.StatusCode)
	}

	// 4. Delete lead via DELETE /api/v1/leads/{id}
	delReq, _ := http.NewRequest(http.MethodDelete, fmt.Sprintf("%s/api/v1/leads/%d", srv.URL, created.Lead.ID), nil)
	delResp, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatalf("DELETE error: %v", err)
	}
	defer delResp.Body.Close()
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE status = %d, want 200", delResp.StatusCode)
	}

	// 5. Confirm GET returns 404 after delete
	getResp, err := http.Get(fmt.Sprintf("%s/api/v1/leads/%d", srv.URL, created.Lead.ID))
	if err != nil {
		t.Fatalf("GET deleted lead error: %v", err)
	}
	defer getResp.Body.Close()
	if getResp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET deleted lead status = %d, want 404", getResp.StatusCode)
	}

	// 6. Bulk delete & Delete All endpoints
	for i := 1; i <= 3; i++ {
		body := fmt.Sprintf(`{"docket_number":"BULK-%d","property_address":"%d Pine St"}`, i, i)
		r, err := http.Post(srv.URL+"/api/v1/leads", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("seed bulk lead %d: %v", i, err)
		}
		_ = r.Body.Close()
	}

	bulkResp, err := http.Post(srv.URL+"/api/v1/leads/bulk-delete", "application/json", strings.NewReader(`{"ids":[2,3]}`))
	if err != nil {
		t.Fatalf("POST bulk-delete error: %v", err)
	}
	defer bulkResp.Body.Close()
	if bulkResp.StatusCode != http.StatusOK {
		t.Fatalf("POST bulk-delete status = %d, want 200", bulkResp.StatusCode)
	}

	delAllReq, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/leads", nil)
	delAllResp, err := http.DefaultClient.Do(delAllReq)
	if err != nil {
		t.Fatalf("DELETE /api/v1/leads error: %v", err)
	}
	defer delAllResp.Body.Close()
	if delAllResp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /api/v1/leads status = %d, want 200", delAllResp.StatusCode)
	}
}
