package api

import (
	"path/filepath"
	"testing"

	"github.com/ellanetworks/psap/internal/db"
)

func openAuthStore(t *testing.T) *db.DB {
	t.Helper()

	d, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "psap.db"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = d.Close() })

	return d
}
