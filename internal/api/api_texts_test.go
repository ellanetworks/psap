package api_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/ellanetworks/psap/internal/api"
)

func retention(t *testing.T, h http.Handler) api.Retention {
	t.Helper()

	rec := serve(h, request(http.MethodGet, "/api/v1/incidents/retention", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET retention: code = %d, body = %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Result api.Retention `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}

	return resp.Result
}

func TestRetention(t *testing.T) {
	t.Parallel()

	h := newHandler(t, testConfig(t, openStore(t)))

	if got, want := retention(t, h), (api.Retention{MaxAgeDays: 31}); got != want {
		t.Fatalf("default retention = %+v, want %+v", got, want)
	}

	rec := serve(h, request(http.MethodPut, "/api/v1/incidents/retention", `{"max_age_days": 30}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT retention: code = %d, body = %s", rec.Code, rec.Body.String())
	}

	if got, want := retention(t, h), (api.Retention{MaxAgeDays: 30}); got != want {
		t.Fatalf("retention = %+v, want %+v", got, want)
	}
}

func TestUpdateRetentionRejects(t *testing.T) {
	t.Parallel()

	h := newHandler(t, testConfig(t, openStore(t)))

	for name, body := range map[string]string{
		"zero age":      `{"max_age_days": 0}`,
		"age too large": `{"max_age_days": 3651}`,
		"unknown field": `{"max_age_days": 1, "max_calls": 1}`,
		"not json":      `max_age_days=1`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			rec := serve(h, request(http.MethodPut, "/api/v1/incidents/retention", body))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("code = %d, want 400", rec.Code)
			}

			var resp api.ErrorResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.Error == "" {
				t.Fatalf("body = %s, want an error", rec.Body.String())
			}
		})
	}

	if got, want := retention(t, h), (api.Retention{MaxAgeDays: 31}); got != want {
		t.Fatalf("retention = %+v after rejected updates, want %+v", got, want)
	}
}
