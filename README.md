# Go Auction Scraper & Podio-Style Lead Workspace

A cleanly decoupled full-stack learning project:
- **Backend (Go):** Concurrent CT Judicial foreclosure scraper (`Phase 1: Steps A–C`), SQLite repository, watchdog worker, and pure REST API designed with **SOLID / Clean Architecture** principles.
- **Frontend (React + TypeScript + Vite):** Podio-style Seller Leads Workspace built with **OOP, SOLID, and LLD patterns**.

## Backend Architecture & Folder Layout

```text
├── cmd/api/main.go                  -> Composition root: wiring, worker lifecycle, HTTP server, graceful shutdown
├── internal/
│   ├── config/config.go             -> Typed env config + .env loader + fail-fast validation
│   ├── domain/                      -> Core entities & Ports (Dependency Inversion + ISP)
│   │   ├── errors.go                -> Domain sentinel errors
│   │   ├── lead.go                  -> ForeclosureRecord, LeadFilter, LeadMeta, normalization helpers
│   │   ├── cache.go                 -> O(1) ExistingLeadCache lookup sets
│   │   └── ports.go                 -> Interfaces: LeadRepository, CourtScraper, ScrapeRunner, HeartbeatReader
│   ├── storage/                     -> SQLite Adapter (SRP split)
│   │   ├── sqlite_repo.go           -> DB connection, WAL/PRAGMAs, Close
│   │   ├── migrations.go            -> Schema DDL & non-destructive column migrations
│   │   └── lead_queries.go          -> Pre-fetch cache, CRUD, bulk delete, delete-all, metadata queries
│   ├── scraper/                     -> CT Judicial Scraper Adapter (SRP split)
│   │   ├── http_client.go           -> Connection pooling, TLS 1.2 RSA cipher config, HTTP fetch
│   │   ├── ct_court_scraper.go      -> Step A discovery + Step B bounded goroutine worker pool
│   │   └── parser.go                -> Pure goquery HTML parsers (no network coupling)
│   ├── service/
│   │   └── pipeline.go              -> Use-case orchestrator (Pre-fetch -> Step A -> Step B -> Step C -> Save)
│   ├── scheduler/                   -> Background Worker & Watchdog (SRP split)
│   │   ├── heartbeat.go             -> Thread-safe progress tracker
│   │   └── worker.go                -> Continuous loop, interruptible cooldown, inactivity watchdog
│   └── handler/                     -> HTTP Transport Layer (SRP + ISP split)
│       ├── router.go                -> Route registration & middleware chain
│       ├── middleware.go            -> Panic recovery, CORS, structured request logging
│       ├── respond.go               -> JSON encode/decode, param parsing, domain-error-to-HTTP mapping
│       ├── health_handler.go        -> GET /health (uses HeartbeatReader)
│       ├── lead_handler.go          -> Lead CRUD, bulk-delete, delete-all, meta (uses LeadRepository)
│       └── scrape_handler.go        -> POST /api/v1/scrape/run (uses ScrapeRunner)
└── pkg/logger/logger.go             -> Structured logging via Go stdlib log/slog
```

## Frontend Architecture (`frontend/src/`)

```text
├── domain/                          -> LeadEntity, LeadValidator, ILeadRepository interface
├── infrastructure/                  -> HttpClient, ApiError, LeadMapper, ApiLeadRepository
├── application/                     -> LeadService, StatusThemeRegistry, LeadViewStrategyRegistry, DI container
└── presentation/                    -> useLeadsWorkspace hook (Presenter) + Podio React components
```

## Running Locally (2 Terminals)

```powershell
# Terminal 1: Go Backend API & Scraper (http://localhost:8080)
go run ./cmd/api

# Terminal 2: React + TypeScript Frontend (http://localhost:5173)
cd frontend
npm run dev
```

## Verification

```powershell
go vet ./...
go test -v ./...
go build ./...
```
