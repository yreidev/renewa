package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/sqlitedialect"
	_ "modernc.org/sqlite"
)

// Handle wraps the Bun ORM and underlying *sql.DB connection for SQLite WAL.
type Handle struct {
	Bun          *bun.DB
	SQL          *sql.DB
	DatabasePath string
	DataDir      string
}

// Close cleanly shuts down the SQLite database handles.
func (h *Handle) Close() error {
	if h.Bun != nil {
		return h.Bun.Close()
	}
	if h.SQL != nil {
		return h.SQL.Close()
	}
	return nil
}

// Open initializes a pure-Go SQLite database in WAL mode with foreign keys enabled and runs idempotent migrations.
func Open(ctx context.Context, databasePath, dataDir string) (*Handle, error) {
	dbPath := strings.TrimSpace(databasePath)
	if dbPath == "" {
		if dataDir != "" {
			dbPath = filepath.Join(dataDir, "renewa.db")
		} else {
			dbPath = ":memory:"
		}
	}

	resolvedDataDir := strings.TrimSpace(dataDir)
	if dbPath != ":memory:" && !strings.HasPrefix(dbPath, "file::memory:") {
		dir := filepath.Dir(dbPath)
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, fmt.Errorf("create sqlite parent dir %s: %w", dir, err)
		}
		if resolvedDataDir == "" {
			resolvedDataDir = dir
		}
	}
	if resolvedDataDir != "" {
		_ = os.MkdirAll(filepath.Join(resolvedDataDir, "uploads", "icons"), 0o750)
	}

	dsn := dbPath
	if dbPath == ":memory:" {
		dsn = "file::memory:?cache=shared&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	} else if !strings.Contains(dsn, "?") {
		dsn = fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", dbPath)
	}

	sqldb, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", dbPath, err)
	}
	// Single connection pool avoids SQLITE_BUSY write contention in embedded single-container deployment
	sqldb.SetMaxOpenConns(1)
	sqldb.SetMaxIdleConns(1)

	if _, err := sqldb.ExecContext(ctx, "PRAGMA foreign_keys = ON;"); err != nil {
		_ = sqldb.Close()
		return nil, fmt.Errorf("enable foreign_keys: %w", err)
	}

	bundb := bun.NewDB(sqldb, sqlitedialect.New())
	if err := runMigrations(ctx, sqldb); err != nil {
		_ = bundb.Close()
		return nil, err
	}

	return &Handle{
		Bun:          bundb,
		SQL:          sqldb,
		DatabasePath: dbPath,
		DataDir:      resolvedDataDir,
	}, nil
}

const schemaSQL = `
CREATE TABLE IF NOT EXISTS users (
	id TEXT PRIMARY KEY,
	email TEXT NOT NULL UNIQUE,
	username TEXT NOT NULL UNIQUE,
	password_hash TEXT NOT NULL,
	role TEXT NOT NULL DEFAULT 'member',
	primary_currency TEXT NOT NULL DEFAULT 'CNY',
	timezone TEXT NOT NULL DEFAULT 'Asia/Taipei',
	locale TEXT NOT NULL DEFAULT 'zh-CN',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	token_hash TEXT NOT NULL UNIQUE,
	device_summary TEXT,
	expires_at TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id);

CREATE TABLE IF NOT EXISTS system_settings (
	key TEXT PRIMARY KEY,
	value_json TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS exchange_rates (
	id TEXT PRIMARY KEY,
	user_id TEXT REFERENCES users(id) ON DELETE CASCADE,
	base_currency TEXT NOT NULL,
	quote_currency TEXT NOT NULL,
	rate REAL NOT NULL,
	is_manual_override INTEGER NOT NULL DEFAULT 0,
	fetched_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_exchange_rates_global ON exchange_rates(base_currency, quote_currency) WHERE user_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_exchange_rates_user ON exchange_rates(user_id, base_currency, quote_currency) WHERE user_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS assets (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	kind TEXT NOT NULL,
	provider_name TEXT,
	category TEXT,
	tags_json TEXT NOT NULL DEFAULT '[]',
	icon_url TEXT,
	brand_color TEXT,
	renewal_url TEXT,
	notes TEXT,
	amount_minor INTEGER NOT NULL DEFAULT 0,
	currency TEXT NOT NULL DEFAULT 'USD',
	billing_mode TEXT NOT NULL DEFAULT 'recurring',
	cycle_unit TEXT,
	cycle_count INTEGER,
	started_at TEXT,
	next_renewal_at TEXT,
	auto_renew INTEGER NOT NULL DEFAULT 1,
	cancel_by_at TEXT,
	status TEXT NOT NULL DEFAULT 'active',
	disposed_at TEXT,
	disposed_amount_minor INTEGER,
	disposed_currency TEXT,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_assets_user_kind_status ON assets(user_id, kind, status);
CREATE INDEX IF NOT EXISTS idx_assets_user_renewal ON assets(user_id, next_renewal_at);

CREATE TABLE IF NOT EXISTS asset_vps_profiles (
	asset_id TEXT PRIMARY KEY REFERENCES assets(id) ON DELETE CASCADE,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	ip_address TEXT,
	ipv6_address TEXT,
	region_code TEXT,
	datacenter TEXT,
	route_tags_json TEXT NOT NULL DEFAULT '[]',
	cpu_cores REAL,
	memory_mb INTEGER,
	disk_gb INTEGER,
	disk_type TEXT,
	bandwidth_mbps INTEGER,
	traffic_limit_gb INTEGER,
	traffic_reset_day INTEGER,
	panel_url TEXT,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_vps_profiles_user_id ON asset_vps_profiles(user_id);

CREATE TABLE IF NOT EXISTS asset_domain_profiles (
	asset_id TEXT PRIMARY KEY REFERENCES assets(id) ON DELETE CASCADE,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	domain_name TEXT NOT NULL,
	registrar TEXT,
	nameservers_json TEXT NOT NULL DEFAULT '[]',
	auto_sync_rdap INTEGER NOT NULL DEFAULT 1,
	ssl_host TEXT,
	ssl_port INTEGER NOT NULL DEFAULT 443,
	auto_sync_ssl INTEGER NOT NULL DEFAULT 1,
	last_synced_at TEXT,
	last_sync_error TEXT,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_domain_profiles_user_id ON asset_domain_profiles(user_id);

CREATE TABLE IF NOT EXISTS asset_cost_shares (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	asset_id TEXT NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
	member_name TEXT NOT NULL,
	contact TEXT,
	share_amount_minor INTEGER NOT NULL DEFAULT 0,
	currency TEXT NOT NULL,
	next_collect_at TEXT,
	paid_status TEXT NOT NULL DEFAULT 'pending',
	notes TEXT,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_cost_shares_user_asset ON asset_cost_shares(user_id, asset_id);

CREATE TABLE IF NOT EXISTS monitors (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	asset_id TEXT REFERENCES assets(id) ON DELETE SET NULL,
	name TEXT NOT NULL,
	type TEXT NOT NULL,
	target TEXT NOT NULL,
	interval_seconds INTEGER NOT NULL DEFAULT 300,
	timeout_ms INTEGER NOT NULL DEFAULT 5000,
	expected_status INTEGER DEFAULT 200,
	enabled INTEGER NOT NULL DEFAULT 1,
	current_state TEXT NOT NULL DEFAULT 'unknown',
	consecutive_failures INTEGER NOT NULL DEFAULT 0,
	last_checked_at TEXT,
	last_state_changed_at TEXT,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_monitors_user_asset ON monitors(user_id, asset_id);

CREATE TABLE IF NOT EXISTS monitor_heartbeats (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	monitor_id TEXT NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
	status TEXT NOT NULL,
	latency_ms INTEGER,
	error_message TEXT,
	checked_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_heartbeats_monitor_checked ON monitor_heartbeats(monitor_id, checked_at DESC);

CREATE TABLE IF NOT EXISTS notification_channels (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	type TEXT NOT NULL,
	name TEXT NOT NULL,
	encrypted_config TEXT NOT NULL,
	enabled INTEGER NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_notif_channels_user_id ON notification_channels(user_id);

CREATE TABLE IF NOT EXISTS notification_rules (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	asset_id TEXT REFERENCES assets(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	renewal_days_before_json TEXT NOT NULL DEFAULT '[7,3,1,0]',
	cancel_by_days_before_json TEXT NOT NULL DEFAULT '[3,2,1,0]',
	monitor_failure_threshold INTEGER NOT NULL DEFAULT 3,
	notify_on_monitor_recover INTEGER NOT NULL DEFAULT 1,
	allowed_window_start TEXT DEFAULT '08:00',
	allowed_window_end TEXT DEFAULT '22:00',
	channel_ids_json TEXT NOT NULL DEFAULT '[]',
	enabled INTEGER NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_notif_rules_user_asset ON notification_rules(user_id, asset_id);

CREATE TABLE IF NOT EXISTS notification_logs (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	channel_id TEXT REFERENCES notification_channels(id) ON DELETE SET NULL,
	asset_id TEXT REFERENCES assets(id) ON DELETE SET NULL,
	monitor_id TEXT REFERENCES monitors(id) ON DELETE SET NULL,
	event_type TEXT NOT NULL,
	dedupe_key TEXT NOT NULL,
	status TEXT NOT NULL,
	response_summary TEXT,
	sent_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_notif_logs_user_dedupe ON notification_logs(user_id, dedupe_key);

CREATE TABLE IF NOT EXISTS share_links (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	type TEXT NOT NULL,
	token TEXT NOT NULL UNIQUE,
	asset_id TEXT REFERENCES assets(id) ON DELETE CASCADE,
	config_json TEXT NOT NULL DEFAULT '{}',
	enabled INTEGER NOT NULL DEFAULT 1,
	expires_at TEXT,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_share_links_user_id ON share_links(user_id);

CREATE TABLE IF NOT EXISTS ai_configs (
	user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	provider_type TEXT NOT NULL,
	base_url TEXT,
	encrypted_api_key TEXT NOT NULL,
	chat_model TEXT NOT NULL,
	vision_model TEXT,
	enabled INTEGER NOT NULL DEFAULT 1,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS mail_sources (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	type TEXT NOT NULL,
	name TEXT NOT NULL,
	encrypted_config TEXT NOT NULL,
	last_uid INTEGER,
	last_polled_at TEXT,
	last_error TEXT,
	enabled INTEGER NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_mail_sources_user_id ON mail_sources(user_id);

CREATE TABLE IF NOT EXISTS telegram_bindings (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	chat_id TEXT NOT NULL UNIQUE,
	telegram_user_id TEXT,
	telegram_username TEXT,
	session_context_json TEXT NOT NULL DEFAULT '{}',
	enabled INTEGER NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_tg_bindings_user_id ON telegram_bindings(user_id);

CREATE TABLE IF NOT EXISTS agent_proposals (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	source TEXT NOT NULL,
	action_type TEXT NOT NULL,
	target_asset_id TEXT REFERENCES assets(id) ON DELETE SET NULL,
	before_snapshot_json TEXT,
	proposed_payload_json TEXT NOT NULL,
	confidence REAL NOT NULL DEFAULT 0.8,
	reasoning_summary TEXT NOT NULL,
	raw_excerpt TEXT,
	attachment_path TEXT,
	status TEXT NOT NULL DEFAULT 'pending',
	created_at TEXT NOT NULL,
	resolved_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_proposals_user_status ON agent_proposals(user_id, status, created_at DESC);
`

func runMigrations(ctx context.Context, sqldb *sql.DB) error {
	if _, err := sqldb.ExecContext(ctx, schemaSQL); err != nil {
		return fmt.Errorf("run sqlite schema migrations: %w", err)
	}
	return nil
}
