package api_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/psap/internal/db"
)

func openStore(t *testing.T) *db.DB {
	t.Helper()

	d, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "psap.db"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = d.Close() })

	return d
}

func testConfig(t *testing.T, store *db.DB) api.Config {
	t.Helper()

	return api.Config{Texts: store, SMSCs: store, AML: store, Requests: api.NewRequestMetrics(), Logger: slog.New(slog.DiscardHandler)}
}

func request(method, path, body string) *http.Request {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}

	req := httptest.NewRequestWithContext(context.Background(), method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}

	return req
}

func serve(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec
}
