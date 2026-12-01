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

	rec := serve(newHandler(t, testConfig(t, openStore(t))), request(http.MethodGet, "/api/v1/status", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var resp struct {
		Result api.Status `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}

	if want := (api.Status{Version: version.Get().Version, Revision: version.Get().Revision, Initialized: true}); resp.Result != want {
		t.Fatalf("status = %+v, want %+v", resp.Result, want)
	}
}
