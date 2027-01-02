// Package db provides SQLite persistence for request statistics.
package db

import (
	"database/sql"
	"fmt"
	"log"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"ollama-proxy/internal/platform"
)

var db *sql.DB

// RequestStats holds metrics for a single completed request
type RequestStats struct {
	Model             string    `json:"model"`
	Provider          string    `json:"provider"`
	Client            string    `json:"client"`
	InputTokens       int       `json:"input_tokens"`
	OutputTokens      int       `json:"output_tokens"`
	CachedInputTokens int       `json:"cached_input_tokens"`
	DurationMs        int64     `json:"duration_ms"`
	TokensPerSec      float64   `json:"tokens_per_sec"`
	Timestamp         time.Time `json:"timestamp"`
}

func getDBPath() string {
	return filepath.Join(platform.ConfigDir(), "stats.db")
}

// Init opens the stats database and applies the schema and migrations.
func Init() error {
	var err error
	db, err = sql.Open("sqlite", getDBPath())
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}

	if _, err := db.Exec("PRAGMA journal_mode = WAL"); err != nil {
		return fmt.Errorf("set wal: %w", err)
	}
	if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		return fmt.Errorf("set busy_timeout: %w", err)
	}

	schema := `
CREATE TABLE IF NOT EXISTS requests (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	timestamp INTEGER NOT NULL,
	model TEXT NOT NULL,
	provider TEXT NOT NULL,
	client TEXT,
	input_tokens INTEGER NOT NULL,
	output_tokens INTEGER NOT NULL,
	cached_input_tokens INTEGER NOT NULL DEFAULT 0,
	duration_ms INTEGER NOT NULL,
	tokens_per_sec REAL NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_requests_time ON requests(timestamp);
CREATE INDEX IF NOT EXISTS idx_requests_model ON requests(model);
CREATE INDEX IF NOT EXISTS idx_requests_provider ON requests(provider);
CREATE INDEX IF NOT EXISTS idx_requests_client ON requests(client);

CREATE TABLE IF NOT EXISTS tps_snapshots (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	timestamp INTEGER NOT NULL,
	model TEXT,
	provider TEXT,
	client TEXT,
	tps REAL NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_tps_time ON tps_snapshots(timestamp);

CREATE TABLE IF NOT EXISTS mcp_catalog (
	source_id TEXT NOT NULL,
	name TEXT NOT NULL,
	version TEXT NOT NULL,
	title TEXT NOT NULL DEFAULT '',
	description TEXT NOT NULL DEFAULT '',
	repository TEXT NOT NULL DEFAULT '',
	transport TEXT NOT NULL DEFAULT '',
	publisher TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT '',
	namespace_match INTEGER NOT NULL DEFAULT 0,
	trusted INTEGER NOT NULL DEFAULT 0,
	is_deleted INTEGER NOT NULL DEFAULT 0,
	is_latest INTEGER NOT NULL DEFAULT 0,
	payload TEXT NOT NULL,
	synced_at INTEGER NOT NULL,
	PRIMARY KEY (source_id, name, version)
);
CREATE INDEX IF NOT EXISTS idx_mcp_catalog_source ON mcp_catalog(source_id);
CREATE INDEX IF NOT EXISTS idx_mcp_catalog_name ON mcp_catalog(name);
CREATE INDEX IF NOT EXISTS idx_mcp_catalog_latest ON mcp_catalog(is_latest);

CREATE TABLE IF NOT EXISTS mcp_catalog_sync (
	source_id TEXT PRIMARY KEY,
	last_synced_at INTEGER NOT NULL DEFAULT 0,
	server_count INTEGER NOT NULL DEFAULT 0,
	last_error TEXT NOT NULL DEFAULT ''
);
`
	if _, err := db.Exec(schema); err != nil {
		return fmt.Errorf("create schema: %w", err)
	}
	// Migration: add client column if it doesn't exist
	var clientColExists bool
	row := db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('requests') WHERE name = 'client'")
	if err := row.Scan(&clientColExists); err != nil {
		log.Printf("[DB] warning: could not check schema: %v", err)
	} else if !clientColExists {
		if _, err := db.Exec("ALTER TABLE requests ADD COLUMN client TEXT"); err != nil {
			return fmt.Errorf("migrate add client column: %w", err)
		}
		log.Printf("[DB] migrated: added client column to requests table")
	}
	// Ensure client index exists (safe to run even if it already exists)
	db.Exec("CREATE INDEX IF NOT EXISTS idx_requests_client ON requests(client)")
	// Migration: add cached_input_tokens column if it doesn't exist
	var cachedColExists bool
	row3 := db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('requests') WHERE name = 'cached_input_tokens'")
	if err := row3.Scan(&cachedColExists); err != nil {
		log.Printf("[DB] warning: could not check schema: %v", err)
	} else if !cachedColExists {
		if _, err := db.Exec("ALTER TABLE requests ADD COLUMN cached_input_tokens INTEGER NOT NULL DEFAULT 0"); err != nil {
			return fmt.Errorf("migrate add cached_input_tokens column: %w", err)
		}
		log.Printf("[DB] migrated: added cached_input_tokens column to requests table")
	}
	// Migration: add client column to tps_snapshots if it doesn't exist
	var tpsClientColExists bool
	row2 := db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('tps_snapshots') WHERE name = 'client'")
	if err := row2.Scan(&tpsClientColExists); err != nil {
		log.Printf("[DB] warning: could not check tps_snapshots schema: %v", err)
	} else if !tpsClientColExists {
		if _, err := db.Exec("ALTER TABLE tps_snapshots ADD COLUMN client TEXT"); err != nil {
			return fmt.Errorf("migrate add client column to tps_snapshots: %w", err)
		}
		log.Printf("[DB] migrated: added client column to tps_snapshots table")
	}
	return nil
}

// Close closes the stats database.
func Close() {
	if db != nil {
		db.Close()
		db = nil
	}
}

// RecordRequest inserts a completed request into the requests table.
func RecordRequest(req RequestStats) error {
	if db == nil {
		return nil
	}
	_, err := db.Exec(
		`INSERT INTO requests (timestamp, model, provider, client, input_tokens, output_tokens, cached_input_tokens, duration_ms, tokens_per_sec)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		req.Timestamp.Unix(), req.Model, req.Provider, req.Client, req.InputTokens, req.OutputTokens, req.CachedInputTokens, req.DurationMs, req.TokensPerSec,
	)
	if err != nil {
		log.Printf("[DB] failed to record request: %v", err)
	}
	return err
}

// RecordTPS inserts a TPS snapshot into the tps_snapshots table.
func RecordTPS(model, provider, client string, tps float64) error {
	if db == nil {
		return nil
	}
	_, err := db.Exec(
		`INSERT INTO tps_snapshots (timestamp, model, provider, client, tps) VALUES (?, ?, ?, ?, ?)`,
		time.Now().Unix(), model, provider, client, tps,
	)
	if err != nil {
		log.Printf("[DB] failed to record TPS snapshot: %v", err)
	}
	return err
}

// RequestCountSince returns how many proxied requests were recorded at or after
// sinceUnix. ok is false when the stats database is unavailable, so callers can
// tell "no traffic" apart from "could not tell".
func RequestCountSince(sinceUnix int64) (count int, ok bool) {
	if db == nil {
		return 0, false
	}
	row := db.QueryRow("SELECT COUNT(*) FROM requests WHERE timestamp >= ?", sinceUnix)
	if err := row.Scan(&count); err != nil {
		log.Printf("[DB] failed to count requests since %d: %v", sinceUnix, err)
		return 0, false
	}
	return count, true
}

type DailyTokens struct {
	Date   string `json:"date"`
	Input  int64  `json:"input"`
	Output int64  `json:"output"`
	Cached int64  `json:"cached"`
	Total  int64  `json:"total"`
}

// GetDailyTokens returns per-day token totals, optionally filtered.
func GetDailyTokens(from, to int64, provider, model, client string) ([]DailyTokens, error) {
	if db == nil {
		return nil, nil
	}
	q := `SELECT date(timestamp, 'unixepoch', 'localtime') as day, SUM(input_tokens), SUM(output_tokens), SUM(cached_input_tokens)
		  FROM requests
		  WHERE timestamp >= ? AND timestamp <= ?`
	args := []interface{}{from, to}
	if provider != "" {
		q += " AND provider = ?"
		args = append(args, provider)
	}
	if model != "" {
		q += " AND model = ?"
		args = append(args, model)
	}
	if client != "" {
		q += " AND COALESCE(NULLIF(client, ''), 'Unknown') = ?"
		args = append(args, client)
	}
	q += " GROUP BY day ORDER BY day"

	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []DailyTokens
	for rows.Next() {
		var d DailyTokens
		if err := rows.Scan(&d.Date, &d.Input, &d.Output, &d.Cached); err != nil {
			continue
		}
		d.Total = d.Input + d.Output
		result = append(result, d)
	}
	return result, rows.Err()
}

type HourlyTokens struct {
	Bucket int64 `json:"bucket"` // unix seconds of bucket start
	Input  int64 `json:"input"`
	Output int64 `json:"output"`
	Cached int64 `json:"cached"`
	Total  int64 `json:"total"`
}

// GetHourlyTokens returns token totals bucketed into bucketMinutes-sized windows.
func GetHourlyTokens(from, to int64, bucketMinutes int, provider, model, client string) ([]HourlyTokens, error) {
	if db == nil {
		return nil, nil
	}
	bucketSec := int64(bucketMinutes) * 60
	q := fmt.Sprintf(`SELECT (timestamp / %d) * %d as bucket, SUM(input_tokens), SUM(output_tokens), SUM(cached_input_tokens)
		  FROM requests
		  WHERE timestamp >= ? AND timestamp <= ?`, bucketSec, bucketSec)
	args := []interface{}{from, to}
	if provider != "" {
		q += " AND provider = ?"
		args = append(args, provider)
	}
	if model != "" {
		q += " AND model = ?"
		args = append(args, model)
	}
	if client != "" {
		q += " AND COALESCE(NULLIF(client, ''), 'Unknown') = ?"
		args = append(args, client)
	}
	q += " GROUP BY bucket ORDER BY bucket"

	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []HourlyTokens
	for rows.Next() {
		var h HourlyTokens
		if err := rows.Scan(&h.Bucket, &h.Input, &h.Output, &h.Cached); err != nil {
			continue
		}
		h.Total = h.Input + h.Output
		result = append(result, h)
	}
	return result, rows.Err()
}

type MonthlyTokens struct {
	Month  string `json:"month"`
	Input  int64  `json:"input"`
	Output int64  `json:"output"`
	Cached int64  `json:"cached"`
	Total  int64  `json:"total"`
}

// GetMonthlyTokens returns per-month token totals, optionally filtered.
func GetMonthlyTokens(from, to int64, provider, model, client string) ([]MonthlyTokens, error) {
	if db == nil {
		return nil, nil
	}
	q := `SELECT strftime('%Y-%m', timestamp, 'unixepoch', 'localtime') as month,
		       SUM(input_tokens), SUM(output_tokens), SUM(cached_input_tokens)
		FROM requests
		WHERE timestamp >= ? AND timestamp <= ?`
	args := []interface{}{from, to}
	if provider != "" {
		q += " AND provider = ?"
		args = append(args, provider)
	}
	if model != "" {
		q += " AND model = ?"
		args = append(args, model)
	}
	if client != "" {
		q += " AND COALESCE(NULLIF(client, ''), 'Unknown') = ?"
		args = append(args, client)
	}
	q += " GROUP BY month ORDER BY month"
	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []MonthlyTokens
	for rows.Next() {
		var m MonthlyTokens
		if err := rows.Scan(&m.Month, &m.Input, &m.Output, &m.Cached); err != nil {
			continue
		}
		m.Total = m.Input + m.Output
		result = append(result, m)
	}
	return result, rows.Err()
}

type TPSHistory struct {
	Timestamp int64   `json:"timestamp"`
	Model     string  `json:"model"`
	AvgTPS    float64 `json:"avg_tps"`
}

// GetTPSHistory returns TPS bucketed into 5-minute windows, optionally filtered.
func GetTPSHistory(from, to int64, provider, model, client string) ([]TPSHistory, error) {
	if db == nil {
		return nil, nil
	}
	q := `SELECT (timestamp / 300) * 300 as bucket, model, AVG(tps)
		  FROM tps_snapshots
		  WHERE timestamp >= ? AND timestamp <= ?`
	args := []interface{}{from, to}
	if provider != "" {
		q += " AND provider = ?"
		args = append(args, provider)
	}
	if model != "" {
		q += " AND model = ?"
		args = append(args, model)
	}
	if client != "" {
		q += " AND COALESCE(NULLIF(client, ''), 'Unknown') = ?"
		args = append(args, client)
	}
	q += " GROUP BY bucket, model ORDER BY bucket"

	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []TPSHistory
	for rows.Next() {
		var h TPSHistory
		if err := rows.Scan(&h.Timestamp, &h.Model, &h.AvgTPS); err != nil {
			continue
		}
		result = append(result, h)
	}
	return result, rows.Err()
}

type ModelHistory struct {
	Model       string  `json:"model"`
	Provider    string  `json:"provider"`
	Requests    int     `json:"requests"`
	AvgTPS      float64 `json:"avg_tps"`
	MaxTPS      float64 `json:"max_tps"`
	TotalInput  int64   `json:"total_input"`
	TotalOutput int64   `json:"total_output"`
	TotalCached int64   `json:"total_cached"`
}

// GetModelHistory returns per-model aggregation, optionally filtered.
func GetModelHistory(from, to int64, provider, model, client string) ([]ModelHistory, error) {
	if db == nil {
		return nil, nil
	}
	q := `SELECT model, provider, COUNT(*), AVG(tokens_per_sec), MAX(tokens_per_sec),
		       SUM(input_tokens), SUM(output_tokens), SUM(cached_input_tokens)
		  FROM requests
		  WHERE timestamp >= ? AND timestamp <= ?`
	args := []interface{}{from, to}
	if provider != "" {
		q += " AND provider = ?"
		args = append(args, provider)
	}
	if model != "" {
		q += " AND model = ?"
		args = append(args, model)
	}
	if client != "" {
		q += " AND COALESCE(NULLIF(client, ''), 'Unknown') = ?"
		args = append(args, client)
	}
	q += " GROUP BY model, provider ORDER BY COUNT(*) DESC"

	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []ModelHistory
	for rows.Next() {
		var m ModelHistory
		if err := rows.Scan(&m.Model, &m.Provider, &m.Requests, &m.AvgTPS, &m.MaxTPS, &m.TotalInput, &m.TotalOutput, &m.TotalCached); err != nil {
			continue
		}
		result = append(result, m)
	}
	return result, rows.Err()
}

// ClearAllStats deletes all rows from both tables.
func ClearAllStats() error {
	if db == nil {
		return nil
	}
	if _, err := db.Exec("DELETE FROM requests"); err != nil {
		return err
	}
	if _, err := db.Exec("DELETE FROM tps_snapshots"); err != nil {
		return err
	}
	if _, err := db.Exec("VACUUM"); err != nil {
		return err
	}
	return nil
}

type ModelFilterOption struct {
	Model    string `json:"model"`
	Provider string `json:"provider"`
}

// GetDistinctModels returns all distinct model/provider pairs seen in requests.
func GetDistinctModels() ([]ModelFilterOption, error) {
	if db == nil {
		return nil, nil
	}
	rows, err := db.Query(`SELECT DISTINCT model, provider FROM requests ORDER BY provider, model`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []ModelFilterOption
	for rows.Next() {
		var m ModelFilterOption
		if err := rows.Scan(&m.Model, &m.Provider); err != nil {
			continue
		}
		result = append(result, m)
	}
	return result, rows.Err()
}

// GetDistinctProviders returns all distinct provider IDs seen in requests.
func GetDistinctProviders() ([]string, error) {
	if db == nil {
		return nil, nil
	}
	rows, err := db.Query(`SELECT DISTINCT provider FROM requests ORDER BY provider`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			continue
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

// UsageRecord is one persisted request's raw token usage, used to compute cost
// from models.dev rates (including context-size tiers and cache-read pricing).
type UsageRecord struct {
	Timestamp         int64
	Model             string
	Provider          string
	Client            string
	InputTokens       int64
	OutputTokens      int64
	CachedInputTokens int64
}

// GetUsageRecords returns raw request rows in [from, to], optionally filtered
// by provider, model and client using the same semantics as the stats queries.
func GetUsageRecords(from, to int64, provider, model, client string) ([]UsageRecord, error) {
	if db == nil {
		return nil, nil
	}
	q := `SELECT timestamp, model, provider, COALESCE(NULLIF(client, ''), 'Unknown'),
	             input_tokens, output_tokens, cached_input_tokens
	      FROM requests
	      WHERE timestamp >= ? AND timestamp <= ?`
	args := []interface{}{from, to}
	if provider != "" {
		q += " AND provider = ?"
		args = append(args, provider)
	}
	if model != "" {
		q += " AND model = ?"
		args = append(args, model)
	}
	if client != "" {
		q += " AND COALESCE(NULLIF(client, ''), 'Unknown') = ?"
		args = append(args, client)
	}
	q += " ORDER BY timestamp"

	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []UsageRecord
	for rows.Next() {
		var r UsageRecord
		if err := rows.Scan(&r.Timestamp, &r.Model, &r.Provider, &r.Client, &r.InputTokens, &r.OutputTokens, &r.CachedInputTokens); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

type ClientHistory struct {
	Client      string `json:"client"`
	Requests    int    `json:"requests"`
	TotalInput  int64  `json:"total_input"`
	TotalOutput int64  `json:"total_output"`
	TotalCached int64  `json:"total_cached"`
	TotalTokens int64  `json:"total_tokens"`
}

// GetClientHistory returns per-client aggregation, optionally filtered.
func GetClientHistory(from, to int64, provider, model, client string) ([]ClientHistory, error) {
	if db == nil {
		return nil, nil
	}
	q := `SELECT COALESCE(NULLIF(client, ''), 'Unknown'), COUNT(*), SUM(input_tokens), SUM(output_tokens), SUM(cached_input_tokens)
		  FROM requests
		  WHERE timestamp >= ? AND timestamp <= ?`
	args := []interface{}{from, to}
	if provider != "" {
		q += " AND provider = ?"
		args = append(args, provider)
	}
	if model != "" {
		q += " AND model = ?"
		args = append(args, model)
	}
	if client != "" {
		q += " AND COALESCE(NULLIF(client, ''), 'Unknown') = ?"
		args = append(args, client)
	}
	q += " GROUP BY COALESCE(NULLIF(client, ''), 'Unknown') ORDER BY SUM(input_tokens + output_tokens) DESC"

	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []ClientHistory
	for rows.Next() {
		var c ClientHistory
		if err := rows.Scan(&c.Client, &c.Requests, &c.TotalInput, &c.TotalOutput, &c.TotalCached); err != nil {
			continue
		}
		c.TotalTokens = c.TotalInput + c.TotalOutput
		result = append(result, c)
	}
	return result, rows.Err()
}

// GetDistinctClients returns all distinct client names seen in requests.
func GetDistinctClients() ([]string, error) {
	if db == nil {
		return nil, nil
	}
	rows, err := db.Query(`SELECT DISTINCT COALESCE(NULLIF(client, ''), 'Unknown') FROM requests ORDER BY client`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			continue
		}
		result = append(result, c)
	}
	return result, rows.Err()
}
