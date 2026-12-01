package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/psap/internal/db"
	"golang.org/x/crypto/bcrypt"
)

var testNow = time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC)

type testAPI struct {
	handler http.Handler
	store   *db.DB
	token   string
	now     time.Time
	logs    bytes.Buffer
}

const testAdmin = "admin@example.com"

var testJWTSecret = []byte("0123456789abcdef0123456789abcdef")

func authConfig(t *testing.T, store *db.DB) api.Config {
	t.Helper()

	cfg := testConfig(t, store)
	cfg.OIDC = testOIDC(t, store)
	cfg.OIDCCookieKey = func() []byte { return []byte("fedcba9876543210fedcba9876543210") }
	cfg.JWTSecret = func() []byte { return testJWTSecret }
	cfg.BcryptCost = bcrypt.MinCost
	cfg.Now = func() time.Time { return testNow }

	return cfg
}

func newTestAPI(t *testing.T) *testAPI {
	t.Helper()

	a := newUninitializedAPI(t)
	a.token = initialize(t, a.handler)

	return a
}

func newUninitializedAPI(t *testing.T, opts ...func(*api.Config)) *testAPI {
	t.Helper()

	store := openStore(t)
	a := &testAPI{store: store, now: testNow}
	cfg := authConfig(t, store)
	cfg.Now = func() time.Time { return a.now }
	cfg.Logger = slog.New(slog.NewJSONHandler(&a.logs, nil))

	for _, o := range opts {
		o(&cfg)
	}

	a.handler = api.NewHandler(cfg)

	return a
}

func initialize(t *testing.T, h http.Handler) string {
	t.Helper()

	rec := serve(h, authRequest(http.MethodPost, "/api/v1/init",
		`{"email": "`+testAdmin+`", "password": "`+testPassword+`"}`, ""))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/init = %d %s", rec.Code, rec.Body)
	}

	var resp struct {
		Result api.LoginResponse `json:"result"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}

	return resp.Result.Token
}

func authRequest(method, path, body, token string) *http.Request {
	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	return req
}

func (a *testAPI) do(t *testing.T, method, path, body string) (int, json.RawMessage, string) {
	t.Helper()

	return a.doAs(t, a.token, method, path, body)
}

func (a *testAPI) doAs(t *testing.T, token, method, path, body string) (int, json.RawMessage, string) {
	t.Helper()

	rec := serve(a.handler, authRequest(method, path, body, token))

	var resp struct {
		Result json.RawMessage `json:"result"`
		Error  string          `json:"error"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("%s %s: invalid JSON %q", method, path, rec.Body.String())
	}

	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q", ct)
	}

	return rec.Code, resp.Result, resp.Error
}

func decode[T any](t *testing.T, raw json.RawMessage) T {
	t.Helper()

	var v T

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()

	if err := dec.Decode(&v); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}

	return v
}

func (a *testAPI) auditEvents(t *testing.T, action string) []string {
	t.Helper()

	var details []string

	for line := range strings.Lines(a.logs.String()) {
		var e struct{ Msg, Action, Actor, Details string }
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}

		if e.Msg == "audit event" && e.Action == action {
			details = append(details, e.Actor+": "+e.Details)
		}
	}

	return details
}
