package main

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"cups-web/internal/store"
)

// 扫描历史应与打印历史一样受 retention_days 与「立即清理」管辖。
func TestCleanupIncludesScanRecords(t *testing.T) {
	ctx := context.Background()
	s, err := store.Open(ctx, filepath.Join(t.TempDir(), "cleanup.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	dir := t.TempDir()
	prev := scanDir
	scanDir = dir
	t.Cleanup(func() { scanDir = prev })
	uploads := t.TempDir()

	if _, err := s.DB.Exec(`INSERT INTO users
		(id, username, password_hash, role, created_at, updated_at)
		VALUES (1, 'u', 'x', 'user', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	old := time.Now().AddDate(0, 0, -10).UTC().Format(time.RFC3339)
	now := time.Now().UTC().Format(time.RFC3339)
	insert := func(name, created string) {
		t.Helper()
		if _, err := s.DB.Exec(`INSERT INTO scan_records
			(user_id, device, mode, resolution, source, format, filename, stored_path, status, created_at)
			VALUES (1, 'dev', 'Color', 300, '', 'pdf', ?, ?, 'succeeded', ?)`, name, name, created); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte("scan"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	insert("old.pdf", old)
	insert("new.pdf", now)

	if err := s.WithTx(ctx, false, func(tx *sql.Tx) error {
		return store.SetSettingInt(ctx, tx, store.SettingRetentionDays, 1)
	}); err != nil {
		t.Fatal(err)
	}
	if err := cleanupOldPrints(ctx, s, uploads, time.Now()); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM scan_records").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("过期扫描记录没清掉, 剩 %d 条", n)
	}
	if _, err := os.Stat(filepath.Join(dir, "old.pdf")); !os.IsNotExist(err) {
		t.Fatal("过期扫描文件仍在")
	}
	if _, err := os.Stat(filepath.Join(dir, "new.pdf")); err != nil {
		t.Fatal("未过期的扫描文件被删了", err)
	}

	count, err := cleanupAllPrints(ctx, s, uploads)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("立即清理计数=%d, 应为 1", count)
	}
	if _, err := os.Stat(filepath.Join(dir, "new.pdf")); !os.IsNotExist(err) {
		t.Fatal("立即清理后扫描文件仍在")
	}
}
