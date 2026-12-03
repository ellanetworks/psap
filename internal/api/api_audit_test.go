package api_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/ellanetworks/psap/internal/db"
)

func TestCallTakerCannotConfigure(t *testing.T) {
	t.Parallel()

	a := newTestAPI(t)
	token := a.userLogin(t, "taker@example.com", db.RoleCallTaker)

	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/smscs", ""},
		{http.MethodPut, "/api/v1/incidents/retention", `{"max_age_days": 7}`},
		{http.MethodDelete, "/api/v1/incidents", ""},
		{http.MethodGet, "/api/v1/users", ""},
	} {
		if code, _, _ := a.doAs(t, token, tc.method, tc.path, tc.body); code != http.StatusForbidden {
			t.Errorf("%s %s as a call taker = %d, want %d", tc.method, tc.path, code, http.StatusForbidden)
		}
	}

	if code, _, msg := a.doAs(t, token, http.MethodGet, "/api/v1/incidents", ""); code != http.StatusOK {
		t.Fatalf("incidents as a call taker = %d %q", code, msg)
	}
}

func TestConfigurationChangesAreAudited(t *testing.T) {
	t.Parallel()

	a := newTestAPI(t)

	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPut, "/api/v1/incidents/retention", `{"max_age_days": 7}`},
		{http.MethodPost, "/api/v1/smscs", `{"name": "ella-smsc", "addresses": ["127.0.0.1:2775"], "texts": {"system_id": "tcc", "password": "secret"}}`},
		{http.MethodDelete, "/api/v1/smscs/ella-smsc", ""},
		{http.MethodDelete, "/api/v1/incidents", ""},
	} {
		if code, _, msg := a.do(t, tc.method, tc.path, tc.body); code >= http.StatusBadRequest {
			t.Fatalf("%s %s = %d %q", tc.method, tc.path, code, msg)
		}
	}

	for action, want := range map[string]string{
		"update_retention": testAdmin + ": Retention set to 7 days",
		"create_smsc":      testAdmin + ": SMSC ella-smsc added",
		"delete_smsc":      testAdmin + ": SMSC ella-smsc deleted",
		"delete_incidents": testAdmin + ": All incidents without a call in progress, and all AML reports, deleted (0 incidents)",
	} {
		if got := a.auditEvents(t, action); !slices.Contains(got, want) {
			t.Errorf("audit %s = %q, want %q", action, got, want)
		}
	}
}
