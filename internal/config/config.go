package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all runtime settings for the application.
type Config struct {
	AppPort               string
	LogLevel              string
	DBPath                string
	DatabaseURL           string
	CORSOrigins           []string
	TownListURL           string
	CaseDetailBaseURL     string
	TownWorkers           int
	WorksheetWorkers      int
	MinEquity             float64
	NoWorksheetRetryHours int
	RequestTimeout        time.Duration
	CycleCooldown         time.Duration
	WatchdogTimeout       time.Duration
}

// Load reads optional .env.local and .env values, builds Config from environment variables, and validates it.
// Precedence: OS environment > .env.local > .env > defaults.
func Load() (Config, error) {
	for _, envFile := range []string{".env.local", ".env"} {
		if err := loadDotEnv(envFile); err != nil {
			return Config{}, fmt.Errorf("load %s: %w", envFile, err)
		}
	}

	port := getEnv("APP_PORT", "")
	if port == "" {
		port = getEnv("PORT", "8080")
	}

	cfg := Config{
		AppPort:               port,
		LogLevel:              getEnv("LOG_LEVEL", "info"),
		DBPath:                getEnv("DB_PATH", "data/leads.db"),
		DatabaseURL:           getEnv("DATABASE_URL", ""),
		CORSOrigins:           getEnvSlice("CORS_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173"),
		TownListURL:           getEnv("TOWN_LIST_URL", "https://sso.eservices.jud.ct.gov/foreclosures/Public/PendPostbyTownList.aspx"),
		CaseDetailBaseURL:     getEnv("CASE_DETAIL_BASE_URL", "https://civilinquiry.jud.ct.gov/CaseDetail/PublicCaseDetail.aspx?DocketNo="),
		TownWorkers:           getEnvInt("TOWN_WORKERS", 4),
		WorksheetWorkers:      getEnvInt("WORKSHEET_WORKERS", 3),
		MinEquity:             getEnvFloat("MIN_EQUITY", 100000),
		NoWorksheetRetryHours: getEnvInt("NO_WORKSHEET_RETRY_HOURS", 24),
		RequestTimeout:        time.Duration(getEnvInt("REQUEST_TIMEOUT_SEC", 30)) * time.Second,
		CycleCooldown:         time.Duration(getEnvInt("CYCLE_COOLDOWN_SEC", 300)) * time.Second,
		WatchdogTimeout:       time.Duration(getEnvInt("WATCHDOG_TIMEOUT_SEC", 900)) * time.Second,
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate checks that required configuration values make sense before starting the app.
func (c Config) Validate() error {
	if strings.TrimSpace(c.DatabaseURL) == "" && strings.TrimSpace(c.DBPath) == "" {
		return fmt.Errorf("either DATABASE_URL or DB_PATH must be set")
	}
	if strings.TrimSpace(c.TownListURL) == "" {
		return fmt.Errorf("TOWN_LIST_URL cannot be empty")
	}
	if strings.TrimSpace(c.CaseDetailBaseURL) == "" {
		return fmt.Errorf("CASE_DETAIL_BASE_URL cannot be empty")
	}
	if c.TownWorkers < 1 {
		return fmt.Errorf("TOWN_WORKERS must be >= 1, got %d", c.TownWorkers)
	}
	if c.WorksheetWorkers < 1 {
		return fmt.Errorf("WORKSHEET_WORKERS must be >= 1, got %d", c.WorksheetWorkers)
	}
	if c.RequestTimeout <= 0 {
		return fmt.Errorf("REQUEST_TIMEOUT_SEC must be > 0")
	}
	if c.CycleCooldown < 0 {
		return fmt.Errorf("CYCLE_COOLDOWN_SEC must be >= 0")
	}
	if c.WatchdogTimeout <= 0 {
		return fmt.Errorf("WATCHDOG_TIMEOUT_SEC must be > 0")
	}
	return nil
}

// loadDotEnv reads KEY=VALUE pairs from filename if it exists, without overwriting existing OS env vars.
func loadDotEnv(filename string) error {
	f, err := os.Open(filename)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}

		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		val = strings.Trim(val, `"'`)

		if _, exists := os.LookupEnv(key); !exists && key != "" && val != "" {
			if err := os.Setenv(key, val); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}

func getEnv(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok && strings.TrimSpace(val) != "" {
		return strings.TrimSpace(val)
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	valStr, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(valStr) == "" {
		return fallback
	}
	val, err := strconv.Atoi(strings.TrimSpace(valStr))
	if err != nil {
		return fallback
	}
	return val
}

func getEnvFloat(key string, fallback float64) float64 {
	valStr, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(valStr) == "" {
		return fallback
	}
	val, err := strconv.ParseFloat(strings.TrimSpace(valStr), 64)
	if err != nil {
		return fallback
	}
	return val
}

func getEnvSlice(key, fallback string) []string {
	raw := getEnv(key, fallback)
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
