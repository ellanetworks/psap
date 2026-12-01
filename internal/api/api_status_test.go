package api_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/psap/version"
)

func TestGetStatus(t *testing.T) {
	t.Parallel()

	rec := serve(api.NewHandler(testConfig(t, openStore(t))), request(http.MethodGet, "/api/v1/status", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var resp struct {
		Result api.Status `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}

	if want := (api.Status{Version: version.Get().Version, Revision: version.Get().Revision}); resp.Result != want {
		t.Fatalf("status = %+v, want %+v", resp.Result, want)
	}
}

func TestSecurityHeaders(t *testing.T) {
	t.Parallel()

	rec := serve(api.NewHandler(testConfig(t, openStore(t))), request(http.MethodGet, "/api/v1/status", ""))

	for k, want := range map[string]string{
		"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Referrer-Policy": "no-referrer",
		"Cache-Control": "no-store", "Strict-Transport-Security": "",
	} {
		if got := rec.Header().Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
}
