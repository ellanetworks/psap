package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/psap/internal/config"
	"github.com/ellanetworks/psap/internal/logging/logtest"
	"github.com/ellanetworks/psap/internal/server"
	"golang.org/x/crypto/bcrypt"
)

type running struct {
	base  string
	rec   *logtest.Recorder
	stop  func() error
	token string
}

func start(t *testing.T, frontend fstest.MapFS) *running {
	t.Helper()

	return startAt(t, frontend, filepath.Join(t.TempDir(), "psap.db"))
}

func startAt(t *testing.T, frontend fstest.MapFS, dbPath string) *running {
	t.Helper()

	return startWith(t, frontend, dbPath, nil)
}

func startWith(t *testing.T, frontend fstest.MapFS, dbPath string, sip *config.SIP) *running {
	t.Helper()

	var lc net.ListenConfig

	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	rec := &logtest.Recorder{}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() {
		done <- server.Run(ctx, server.Config{
			ElementID:  "psap.test",
			Listener:   ln,
			DBPath:     dbPath,
			Frontend:   frontend,
			BcryptCost: bcrypt.MinCost,
			SIP:        sip,
			Logger:     rec.Logger(),
		})
	}()

	stopped := false
	r := &running{base: "http://" + ln.Addr().String(), rec: rec}
	r.stop = func() error {
		if stopped {
			return nil
		}

		stopped = true

		cancel()

		select {
		case err := <-done:
			return err
		case <-time.After(10 * time.Second):
			t.Fatal("Run did not return after cancel")
			return nil
		}
	}

	t.Cleanup(func() { _ = r.stop() })

	return r
}

func (r *running) call(t *testing.T, client *http.Client, method, path string, body any) (int, []byte) {
	t.Helper()

	var reader io.Reader

	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}

		reader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(t.Context(), method, r.base+path, reader)
	if err != nil {
		t.Fatal(err)
	}

	if !public[path] {
		req.Header.Set("Authorization", "Bearer "+r.login(t, client))
	}

	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = res.Body.Close() }()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}

	return res.StatusCode, raw
}

var public = map[string]bool{
	"/api/v1/init": true, "/api/v1/auth/login": true, "/api/v1/status": true, "/api/v1/livez": true,
	"/api/v1/readyz": true, "/api/v1/metrics": true, "/api/v1/openapi.yaml": true,
}

func (r *running) login(t *testing.T, client *http.Client) string {
	t.Helper()

	if r.token != "" {
		return r.token
	}

	creds := map[string]string{"email": "admin@example.com", "password": "correct horse"}

	code, raw := r.call(t, client, http.MethodPost, "/api/v1/init", creds)
	if code == http.StatusForbidden {
		code, raw = r.call(t, client, http.MethodPost, "/api/v1/auth/login", creds)
	}

	if code != http.StatusOK && code != http.StatusCreated {
		t.Fatalf("log in = %d %s", code, raw)
	}

	r.token = decode[struct {
		Token string `json:"token"`
	}](t, raw).Token

	return r.token
}

func decode[T any](t *testing.T, raw []byte) T {
	t.Helper()

	var resp struct {
		Result T `json:"result"`
	}

	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}

	return resp.Result
}

func TestAPIOverHTTP(t *testing.T) {
	r := start(t, fstest.MapFS{"index.html": {Data: []byte("<html></html>")}})

	if code, _ := r.call(t, http.DefaultClient, http.MethodGet, "/api/v1/readyz", nil); code != http.StatusOK {
		t.Fatalf("readyz = %d, want 200", code)
	}

	code, raw := r.call(t, http.DefaultClient, http.MethodPut, "/api/v1/incidents/retention", api.Retention{MaxAgeDays: 2})
	if code != http.StatusOK {
		t.Fatalf("PUT retention = %d %s", code, raw)
	}

	code, raw = r.call(t, http.DefaultClient, http.MethodGet, "/api/v1/incidents/retention", nil)
	if got := decode[api.Retention](t, raw); code != http.StatusOK || got != (api.Retention{MaxAgeDays: 2}) {
		t.Fatalf("GET retention = %d %+v", code, got)
	}

	code, raw = r.call(t, http.DefaultClient, http.MethodGet, "/api/v1/metrics", nil)
	if code != http.StatusOK || !strings.Contains(string(raw), "ellapsap_build_info") {
		t.Fatalf("metrics = %d, want ellapsap_build_info", code)
	}
}

func TestRunServesFrontendAndStops(t *testing.T) {
	r := start(t, fstest.MapFS{"index.html": {Data: []byte("<html></html>")}})

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, r.base+"/", nil)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}

	if resp.StatusCode != http.StatusOK || string(body) != "<html></html>" {
		t.Fatalf("GET / = %d %q, want 200 <html></html>", resp.StatusCode, body)
	}

	if err := r.stop(); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if got := r.rec.Messages(t, "psap started"); len(got) != 1 {
		t.Errorf("started logs = %d, want 1", len(got))
	}

	if got := r.rec.Messages(t, "psap stopped"); len(got) != 1 {
		t.Errorf("stopped logs = %d, want 1", len(got))
	}
}

func TestRunFailsWhenListenerCloses(t *testing.T) {
	var rec logtest.Recorder

	var lc net.ListenConfig

	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}

	if err := server.Run(t.Context(), server.Config{
		ElementID: "psap.test",
		Listener:  ln, DBPath: filepath.Join(t.TempDir(), "psap.db"), Frontend: fstest.MapFS{}, Logger: rec.Logger(),
	}); err == nil {
		t.Fatal("Run returned nil, want a serve error")
	}
}

func TestRunFailsWithoutDatabase(t *testing.T) {
	var rec logtest.Recorder

	var lc net.ListenConfig

	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	if err := server.Run(t.Context(), server.Config{
		ElementID: "psap.test",
		Listener:  ln, DBPath: filepath.Join(t.TempDir(), "missing", "psap.db"), Frontend: fstest.MapFS{},
		Logger: rec.Logger(),
	}); err == nil {
		t.Fatal("Run returned nil, want a database error")
	}
}
