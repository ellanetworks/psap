package api_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/emergency"
	"golang.org/x/crypto/bcrypt"
)

func testURN() string {
	return emergency.NewIncidentURN("psap.test", time.Now())
}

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

	return api.Config{
		Incidents: store, Audit: store, Queue: store, Texts: store, SMSCs: store, SIPTrunks: store, Calls: store, AML: store, Auth: store, Requests: api.NewRequestMetrics(),
		Logger: slog.New(slog.DiscardHandler), ElementID: "psap.test",
	}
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

const testPassword = "correct horse"

func newHandler(t *testing.T, cfg api.Config) http.Handler {
	t.Helper()

	if cfg.Auth == nil {
		cfg.Auth = openStore(t)
	}

	cfg.JWTSecret = func() []byte { return []byte("0123456789abcdef0123456789abcdef") }
	cfg.BcryptCost = bcrypt.MinCost
	h := api.NewHandler(cfg)

	token := loginToken(t, h, "/api/v1/init", "admin@example.com", testPassword, http.StatusCreated)

	return withToken(h, token)
}

func loginToken(t *testing.T, h http.Handler, path, email, password string, want int) string {
	t.Helper()

	rec := serve(h, request(http.MethodPost, path, `{"email": "`+email+`", "password": "`+password+`"}`))
	if rec.Code != want {
		t.Fatalf("POST %s = %d %s", path, rec.Code, rec.Body)
	}

	var resp struct {
		Result api.LoginResponse `json:"result"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}

	return resp.Result.Token
}

func withToken(h http.Handler, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}

		h.ServeHTTP(w, r)
	})
}
