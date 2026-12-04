package api_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/psap/internal/db"
)

func TestIncidentNotes(t *testing.T) {
	t.Parallel()

	a := newTestAPI(t)

	code, raw, msg := a.do(t, http.MethodPost, "/api/v1/incidents", `{"number": "+15555550100"}`)
	if code != http.StatusCreated {
		t.Fatalf("create incident = %d %q", code, msg)
	}

	incident := decode[api.Incident](t, raw)
	notes := "/api/v1/incidents/" + incident.ID + "/notes"

	code, raw, msg = a.do(t, http.MethodPost, notes, `{"text": "  Smoke on the second floor\n"}`)
	if code != http.StatusCreated {
		t.Fatalf("add note = %d %q", code, msg)
	}

	if n := decode[api.Note](t, raw); n.Author != testAdmin || n.Text != "Smoke on the second floor" || n.CreatedAt.IsZero() {
		t.Fatalf("note = %+v", n)
	}

	if code, _, msg := a.do(t, http.MethodPost, "/api/v1/incidents/"+incident.ID+"/close", `{"disposition":"misdial"}`); code != http.StatusOK {
		t.Fatalf("close = %d %q", code, msg)
	}

	if code, _, msg := a.do(t, http.MethodPost, notes, `{"text": "Called back, all clear"}`); code != http.StatusCreated {
		t.Fatalf("add a note to a closed incident = %d %q", code, msg)
	}

	code, raw, msg = a.do(t, http.MethodGet, notes, "")
	if code != http.StatusOK {
		t.Fatalf("list notes = %d %q", code, msg)
	}

	list := decode[api.ListNotesResponse](t, raw)
	if len(list.Items) != 2 || list.Items[0].Text != "Smoke on the second floor" || list.Items[1].Text != "Called back, all clear" {
		t.Fatalf("notes = %+v", list)
	}

	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPost, notes, `{"text": "   "}`, http.StatusBadRequest},
		{http.MethodPost, notes, `{"text": "` + strings.Repeat("a", db.MaxNoteLength+1) + `"}`, http.StatusBadRequest},
		{http.MethodPost, notes, `{"text": 1}`, http.StatusBadRequest},
		{http.MethodPost, notes, `{"text": "x", "private": true}`, http.StatusBadRequest},
		{http.MethodPost, "/api/v1/incidents/urn:emergency:uid:incidentid:0000000000:x/notes", `{"text": "x"}`, http.StatusNotFound},
		{http.MethodGet, "/api/v1/incidents/urn:emergency:uid:incidentid:0000000000:x/notes", "", http.StatusNotFound},
	} {
		if code, _, msg := a.do(t, tc.method, tc.path, tc.body); code != tc.want {
			t.Errorf("%s %s %s = %d %q, want %d", tc.method, tc.path, tc.body, code, msg, tc.want)
		}
	}

	want := testAdmin + ": Note added to incident " + incident.ID
	if got := a.auditEvents(t, "add_incident_note"); len(got) != 2 || !slices.Contains(got, want) {
		t.Fatalf("audit add_incident_note = %q, want %q twice", got, want)
	}
}

func TestNoNoteOnAMergedIncident(t *testing.T) {
	t.Parallel()

	a := newTestAPI(t)

	var ids []string

	for range 2 {
		code, raw, msg := a.do(t, http.MethodPost, "/api/v1/incidents", `{"number": "+15555550100"}`)
		if code != http.StatusCreated {
			t.Fatalf("create incident = %d %q", code, msg)
		}

		ids = append(ids, decode[api.Incident](t, raw).ID)
	}

	if code, _, msg := a.do(t, http.MethodPost, "/api/v1/incidents/"+ids[0]+"/notes", `{"text": "first"}`); code != http.StatusCreated {
		t.Fatalf("add note = %d %q", code, msg)
	}

	if code, _, msg := a.do(t, http.MethodPost, "/api/v1/incidents/"+ids[1]+"/merge", `{"with": "`+ids[0]+`"}`); code != http.StatusOK {
		t.Fatalf("merge = %d %q", code, msg)
	}

	merged, kept := ids[1], ids[0]

	code, raw, _ := a.do(t, http.MethodGet, "/api/v1/incidents/"+merged, "")
	if code != http.StatusOK {
		t.Fatal(code)
	}

	if decode[api.Incident](t, raw).State != db.IncidentMerged {
		merged, kept = kept, merged
	}

	if code, _, _ := a.do(t, http.MethodPost, "/api/v1/incidents/"+merged+"/notes", `{"text": "late"}`); code != http.StatusConflict {
		t.Fatalf("a note on a merged incident = %d, want %d", code, http.StatusConflict)
	}

	code, raw, _ = a.do(t, http.MethodGet, "/api/v1/incidents/"+kept+"/notes", "")
	if list := decode[api.ListNotesResponse](t, raw); code != http.StatusOK || len(list.Items) != 1 || list.Items[0].Text != "first" {
		t.Fatalf("notes of the kept incident = %d %+v", code, list)
	}
}
