package api_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/ellanetworks/psap/internal/api"
)

func TestAuditLogs(t *testing.T) {
	t.Parallel()

	a := newTestAPI(t)

	if code, _, msg := a.do(t, http.MethodPost, "/api/v1/incidents", `{"number": "+15555550100"}`); code != http.StatusCreated {
		t.Fatalf("create incident = %d %q", code, msg)
	}

	code, raw, msg := a.do(t, http.MethodGet, "/api/v1/logs/audit?action=create_incident", "")
	if code != http.StatusOK {
		t.Fatalf("list audit logs = %d %q", code, msg)
	}

	logs := decode[api.ListAuditLogsResponse](t, raw)
	if logs.TotalCount != 1 || len(logs.Items) != 1 || logs.Items[0].User != testAdmin || logs.Items[0].IP == "" ||
		logs.Items[0].Timestamp.IsZero() {
		t.Fatalf("audit logs = %+v", logs)
	}

	code, raw, _ = a.do(t, http.MethodGet, "/api/v1/logs/audit?user=nobody@example.com", "")
	if logs := decode[api.ListAuditLogsResponse](t, raw); code != http.StatusOK || logs.TotalCount != 0 {
		t.Fatalf("audit logs of nobody = %d %+v", code, logs)
	}

	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodGet, "/api/v1/logs/audit?start=yesterday", "", http.StatusBadRequest},
		{http.MethodGet, "/api/v1/logs/audit?start=2026-12-02T00:00:00Z&end=2026-12-01T00:00:00Z", "", http.StatusBadRequest},
		{http.MethodGet, "/api/v1/logs/audit?per_page=101", "", http.StatusBadRequest},
		{http.MethodPut, "/api/v1/logs/audit/retention", `{"days": 0}`, http.StatusBadRequest},
		{http.MethodPut, "/api/v1/logs/audit/retention", `{"days": 400}`, http.StatusOK},
	} {
		if code, _, msg := a.do(t, tc.method, tc.path, tc.body); code != tc.want {
			t.Errorf("%s %s %s = %d %q, want %d", tc.method, tc.path, tc.body, code, msg, tc.want)
		}
	}

	code, raw, _ = a.do(t, http.MethodGet, "/api/v1/logs/audit/filters", "")
	if f := decode[api.AuditFilters](t, raw); code != http.StatusOK || !slices.Contains(f.Users, testAdmin) ||
		!slices.Contains(f.Actions, "create_incident") {
		t.Fatalf("audit filters = %d %+v", code, f)
	}

	code, raw, _ = a.do(t, http.MethodGet, "/api/v1/logs/audit/retention", "")
	if got := decode[api.AuditRetention](t, raw); code != http.StatusOK || got.Days != 400 {
		t.Fatalf("audit retention = %d %+v", code, got)
	}

	code, raw, _ = a.do(t, http.MethodGet, "/api/v1/logs/audit?action=update_audit_retention", "")
	if logs := decode[api.ListAuditLogsResponse](t, raw); code != http.StatusOK || logs.TotalCount != 1 {
		t.Fatalf("the retention change was not audited: %+v", logs)
	}
}
