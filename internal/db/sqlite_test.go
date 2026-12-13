package db

import (
	"context"
	"path/filepath"
	"testing"
)

func TestOpenEnablesWALForeignKeysAndIdempotentSchema(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	databasePath := filepath.Join(dataDir, "renewa.db")

	handle, err := Open(ctx, databasePath, dataDir)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() {
		if handle != nil {
			_ = handle.Close()
		}
	}()
	assertSQLiteSettings(t, handle)
	firstTableCount := countApplicationTables(t, handle)
	if firstTableCount < 18 {
		t.Fatalf("application table count = %d; want at least 18", firstTableCount)
	}
	if err := handle.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	handle = nil

	handle, err = Open(ctx, databasePath, dataDir)
	if err != nil {
		t.Fatalf("Open() second call error = %v", err)
	}

	assertSQLiteSettings(t, handle)
	if got := countApplicationTables(t, handle); got != firstTableCount {
		t.Fatalf("table count after re-running migrations = %d; want %d", got, firstTableCount)
	}
}

func assertSQLiteSettings(t *testing.T, handle *Handle) {
	t.Helper()

	var journalMode string
	if err := handle.SQL.QueryRow("PRAGMA journal_mode").Scan(&journalMode); err != nil {
		t.Fatalf("read journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("journal_mode = %q; want wal", journalMode)
	}

	var foreignKeys int
	if err := handle.SQL.QueryRow("PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
		t.Fatalf("read foreign_keys: %v", err)
	}
	if foreignKeys != 1 {
		t.Fatalf("foreign_keys = %d; want 1", foreignKeys)
	}
}

func countApplicationTables(t *testing.T, handle *Handle) int {
	t.Helper()
	var count int
	if err := handle.SQL.QueryRow(
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'",
	).Scan(&count); err != nil {
		t.Fatalf("count application tables: %v", err)
	}
	return count
}
