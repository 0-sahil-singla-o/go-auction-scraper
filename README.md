# Go Auction Scraper & Podio-Style Lead Workspace

A cleanly decoupled full-stack learning project:
- **Backend (Go):** Complete CT Judicial foreclosure pipeline (`Steps A–F`: town discovery, parallel table scraping, early dedup, plain-HTTP case detail & worksheet PDF downloads, 3-stage Poppler/Go-PDF/Tesseract OCR extraction without AI, and `$100k+` true equity filtering), dual **SQLite / Neon PostgreSQL** repository, watchdog worker, and pure REST API designed with **SOLID / Clean Architecture** principles.
- **Frontend (React + TypeScript + Vite):** Podio-style Seller Leads Workspace built with **OOP, SOLID, and LLD patterns** supporting full CRUD, bulk multi-select delete, delete-all, financial breakdown (FMV, Owes, Line 6/7, True Equity), search, and town/status filters.

---

## Backend Architecture & Folder Layout

```text
├── cmd/api/main.go                      -> Composition root: wiring, worker lifecycle, HTTP server, graceful shutdown
├── internal/
│   ├── config/config.go                 -> Typed env config (.env.local / .env / PORT fallback) + validation
│   ├── domain/                          -> Core entities & Ports (Dependency Inversion + ISP)
│   │   ├── errors.go                    -> Domain sentinel errors
│   │   ├── lead.go                      -> ForeclosureRecord, LeadFilter, LeadMeta, normalization helpers
│   │   ├── cache.go                     -> O(1) ExistingLeadCache lookup sets
│   │   └── ports.go                     -> Interfaces: LeadRepository, CourtScraper, ScrapeRunner, HeartbeatReader
│   ├── storage/                         -> Persistence Adapters (Factory + SQLite + PostgreSQL)
│   │   ├── factory.go                   -> Selects Postgres when DATABASE_URL is set, else local SQLite
│   │   ├── sqlite_repo.go               -> SQLite connection, WAL/PRAGMAs, Close
│   │   ├── migrations.go                -> SQLite DDL & non-destructive column migrations
│   │   ├── lead_queries.go              -> SQLite pre-fetch cache, CRUD, bulk delete, delete-all, meta
│   │   ├── postgres_repo.go             -> PostgreSQL (Neon/Supabase) connection pool via pgx/v5/stdlib
│   │   ├── postgres_migrations.go       -> PostgreSQL DDL & indexes
│   │   └── postgres_queries.go          -> PostgreSQL pre-fetch cache, CRUD, bulk delete, delete-all, meta
│   ├── scraper/                         -> CT Judicial Scraper Adapter (SRP split)
│   │   ├── http_client.go               -> Connection pooling, TLS 1.2 RSA cipher config, HTTP fetch
│   │   ├── ct_court_scraper.go          -> Step A discovery + Step B bounded goroutine worker pool
│   │   ├── parser.go                    -> Pure goquery HTML parsers for auction listings
│   │   ├── case_detail_scraper.go       -> Step D case detail parser + Foreclosure Worksheet PDF fetch
│   │   ├── worksheet_parser.go          -> Step E JD-CV-77 section-bounded parser + accounting self-heal
│   │   └── pdf_extractor.go             -> Step E 3-stage waterfall (pdftotext -> ledongthuc/pdf -> OCR)
│   ├── service/
│   │   └── pipeline.go                  -> Use-case orchestrator (Steps A-F: Dedup -> Worksheet -> Filter -> Save)
│   ├── scheduler/                       -> Background Worker & Watchdog (SRP split)
│   │   ├── heartbeat.go                 -> Thread-safe progress tracker
│   │   └── worker.go                    -> Continuous loop, interruptible cooldown, inactivity watchdog
│   └── handler/                         -> HTTP Transport Layer (SRP + ISP split)
│       ├── router.go                    -> Route registration & middleware chain
│       ├── middleware.go                -> Panic recovery, CORS, structured request logging
│       ├── respond.go                   -> JSON encode/decode, param parsing, domain-error-to-HTTP mapping
│       ├── health_handler.go            -> GET /health (uses HeartbeatReader)
│       ├── lead_handler.go              -> Lead CRUD, bulk-delete, delete-all, meta (uses LeadRepository)
│       └── scrape_handler.go            -> POST /api/v1/scrape/run (uses ScrapeRunner)
├── pkg/logger/logger.go                 -> Structured logging via Go stdlib log/slog
├── Dockerfile                           -> Multi-stage Go build (Alpine + ca-certificates + tzdata)
├── .dockerignore
└── render.yaml                          -> Render Blueprint (Docker free tier + Virginia US-East region)
```

## Frontend Architecture (`frontend/src/`)

```text
├── domain/                              -> LeadEntity, LeadValidator, ILeadRepository interface
├── infrastructure/                      -> HttpClient, ApiError, LeadMapper, ApiLeadRepository
├── application/                         -> LeadService, StatusThemeRegistry, LeadViewStrategyRegistry, DI container
└── presentation/                        -> useLeadsWorkspace hook (Presenter) + Podio React components
```

---

## Environment Configuration

Copy the templates before running locally:

```powershell
Copy-Item .env.example .env
Copy-Item frontend\.env.example frontend\.env
```

- **Local SQLite mode:** Leave `DATABASE_URL` empty in `.env` — the backend uses `DB_PATH` (`data/leads.db`).
- **Neon PostgreSQL mode:** Set `DATABASE_URL` in `.env` or `.env.local` (or run `neon deploy`). Precedence: `OS env > .env.local > .env > defaults`.

---

## Running Locally (2 Terminals)

```powershell
# Terminal 1: Go Backend API & Scraper (http://localhost:8080)
go run ./cmd/api

# Terminal 2: React + TypeScript Frontend (http://localhost:5173)
cd frontend
npm run dev
```

---

## Verification Commands

```powershell
# Backend
go vet ./...
go test -v ./...
go build ./...

# Frontend
cd frontend
npx tsc -b
npm run build
```

---

## API Endpoints

| Method & Path | Description |
| :--- | :--- |
| `GET /health` | Server liveness + background worker heartbeat |
| `GET /api/v1/leads?limit=50&offset=0&q=&town=&status=` | Search, filter, and paginate leads |
| `GET /api/v1/leads/meta` | Total, status counts, and town counts for sidebar |
| `GET /api/v1/leads/{id}` | Get single lead by ID |
| `POST /api/v1/leads` | Create a lead manually |
| `PUT /api/v1/leads/{id}` | Edit lead fields, status, and notes |
| `DELETE /api/v1/leads/{id}` | Delete a single lead |
| `POST /api/v1/leads/bulk-delete` | Delete multiple selected leads (`{"ids": [1,2,3]}`) |
| `DELETE /api/v1/leads` | Delete all leads from the database |
| `POST /api/v1/scrape/run` | Trigger one scrape cycle manually (`409` if running) |

---

## Free Cloud Deployment (Neon + Render + Vercel)

1. **Database (Neon):** Create a free PostgreSQL database in `us-east-1` and copy the pooled `DATABASE_URL`.
2. **Backend (Render Free Web Service):** Deploy from GitHub using `Dockerfile` (or `render.yaml` Blueprint in `virginia` region so it sits right next to Neon `us-east-1`). Set `DATABASE_URL` and `CORS_ORIGINS`.
3. **Frontend (Vercel Free):** Import the repo with Root Directory = `frontend`, Build Command = `npm run build`, Output Directory = `dist`, and set `VITE_API_BASE_URL` to your Render URL.
4. **Keep Render Awake:** Add a free monitor on UptimeRobot or cron-job.org to ping `GET https://<your-render-service>.onrender.com/health` every 10 minutes.
