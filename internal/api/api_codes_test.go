package api_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/psap/internal/db"
)

func TestIncidentCodes(t *testing.T) {
	t.Parallel()

	a := newTestAPI(t)

	code, raw, msg := a.do(t, http.MethodGet, "/api/v1/incidents/codes", "")
	if code != http.StatusOK {
		t.Fatalf("codes = %d %q", code, msg)
	}

	codes := decode[api.IncidentCodes](t, raw)
	if len(codes.Types) != 245 || len(codes.Dispositions) != 10 {
		t.Fatalf("codes = %d types, %d dispositions", len(codes.Types), len(codes.Dispositions))
	}

	seen := map[string]bool{}
	for _, c := range slices.Concat(codes.Types, codes.Dispositions) {
		if c.Code == "" || c.Label == "" || seen[c.Code] {
			t.Fatalf("code %+v is empty or repeated", c)
		}

		seen[c.Code] = true
	}
}

func TestIncidentTypeAndDisposition(t *testing.T) {
	t.Parallel()

	a := newTestAPI(t)

	code, raw, msg := a.do(t, http.MethodPost, "/api/v1/incidents", `{"number": "+15555550100"}`)
	if code != http.StatusCreated {
		t.Fatalf("create incident = %d %q", code, msg)
	}

	incident := decode[api.Incident](t, raw)
	if incident.Type != nil || incident.Disposition != nil {
		t.Fatalf("a new incident = %+v", incident)
	}

	base := "/api/v1/incidents/" + incident.ID

	code, raw, msg = a.do(t, http.MethodPut, base+"/type", `{"type": "CARDIAC"}`)
	if got := decode[api.Incident](t, raw); code != http.StatusOK || got.Type == nil || *got.Type != "CARDIAC" ||
		got.TypeLabel == nil || *got.TypeLabel == "" {
		t.Fatalf("set type = %d %q %+v", code, msg, got)
	}

	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPut, base + "/type", `{"type": "cardiac"}`, http.StatusBadRequest},
		{http.MethodPut, base + "/type", `{}`, http.StatusBadRequest},
		{http.MethodPost, base + "/close", `{}`, http.StatusBadRequest},
		{http.MethodPost, base + "/close", `{"disposition": "arrest"}`, http.StatusBadRequest},
		{
			http.MethodPost, base + "/close", `{"disposition": "misdial", "note": "` + strings.Repeat("a", db.MaxNoteLength+1) + `"}`,
			http.StatusBadRequest,
		},
		{http.MethodPut, "/api/v1/incidents/urn:emergency:uid:incidentid:0000000000:x/type", `{"type": "FUNK"}`, http.StatusNotFound},
		{http.MethodGet, "/api/v1/incidents/urn:emergency:uid:incidentid:0000000000:x/entries", "", http.StatusNotFound},
	} {
		if code, _, msg := a.do(t, tc.method, tc.path, tc.body); code != tc.want {
			t.Errorf("%s %s %s = %d %q, want %d", tc.method, tc.path, tc.body, code, msg, tc.want)
		}
	}

	code, raw, msg = a.do(t, http.MethodPost, base+"/close", `{"disposition": "handled", "note": " Advice given "}`)
	if got := decode[api.Incident](t, raw); code != http.StatusOK || got.Disposition == nil || *got.Disposition != "handled" ||
		got.DispLabel == nil {
		t.Fatalf("close = %d %q %+v", code, msg, got)
	}

	if code, _, _ := a.do(t, http.MethodPut, base+"/type", `{"type": "FUNK"}`); code != http.StatusConflict {
		t.Fatalf("set the type of a closed incident = %d, want %d", code, http.StatusConflict)
	}

	if code, _, msg := a.do(t, http.MethodPost, base+"/reopen", ""); code != http.StatusOK {
		t.Fatalf("reopen = %d %q", code, msg)
	}

	code, raw, msg = a.do(t, http.MethodGet, base+"/entries", "")
	if code != http.StatusOK {
		t.Fatalf("entries = %d %q", code, msg)
	}

	entries := decode[api.ListEntriesResponse](t, raw).Items

	var kinds []string
	for _, e := range entries {
		kinds = append(kinds, e.Kind)
	}

	if !slices.Equal(kinds, []string{"type", "closed", "reopened"}) || *entries[0].Code != "CARDIAC" ||
		*entries[1].Code != "handled" || *entries[2].Actor != testAdmin {
		t.Fatalf("entries = %+v", entries)
	}

	code, raw, _ = a.do(t, http.MethodGet, base+"/notes", "")
	if notes := decode[api.ListNotesResponse](t, raw); code != http.StatusOK || len(notes.Items) != 1 ||
		notes.Items[0].Text != "Advice given" {
		t.Fatalf("closing note = %+v", notes)
	}

	for action, want := range map[string]string{
		"set_incident_type": testAdmin + ": Type of incident " + incident.ID + " set to CARDIAC",
		"close_incident":    testAdmin + ": Incident " + incident.ID + " closed: handled",
	} {
		if got := a.auditEvents(t, action); !slices.Contains(got, want) {
			t.Errorf("audit %s = %q, want %q", action, got, want)
		}
	}
}
