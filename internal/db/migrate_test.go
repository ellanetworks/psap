package db

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestMigrationKeepsTheTextRetention(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "psap.db")

	old, err := sql.Open("sqlite3", dsn(path)+"?"+dsnParams)
	if err != nil {
		t.Fatal(err)
	}

	for _, stmt := range []string{migrations[0], "UPDATE retention SET max_age_days = 3", "PRAGMA user_version = 1"} {
		if _, err := old.ExecContext(t.Context(), stmt); err != nil {
			t.Fatal(err)
		}
	}

	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	d, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = d.Close() })

	if r, err := d.GetTextRetention(t.Context()); err != nil || r.MaxAgeDays != 3 {
		t.Fatalf("retention = %+v, %v, want 3 days", r, err)
	}
}

func TestMigrationRaisesTheDefaultTextRetention(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "psap.db")

	old, err := sql.Open("sqlite3", dsn(path)+"?"+dsnParams)
	if err != nil {
		t.Fatal(err)
	}

	for _, stmt := range []string{migrations[0], "PRAGMA user_version = 1"} {
		if _, err := old.ExecContext(t.Context(), stmt); err != nil {
			t.Fatal(err)
		}
	}

	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	d, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = d.Close() })

	if r, err := d.GetTextRetention(t.Context()); err != nil || r.MaxAgeDays != 31 {
		t.Fatalf("retention = %+v, %v, want 31 days", r, err)
	}
}
