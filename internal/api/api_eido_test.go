package api_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/psap/internal/eido"
)

func TestRetrieveEIDO(t *testing.T) {
	t.Parallel()

	a := newTestAPI(t)

	code, raw, msg := a.do(t, http.MethodPost, "/api/v1/incidents", `{"number": "+15555550100"}`)
	if code != http.StatusCreated {
		t.Fatalf("create incident = %d %q", code, msg)
	}

	incident := decode[api.Incident](t, raw)
	base := "/api/v1/incidents/" + incident.ID

	for _, step := range []struct{ method, path, body string }{
		{http.MethodPut, base + "/type", `{"type": "CARDIAC"}`},
		{http.MethodPost, base + "/notes", `{"text": "Chest pain"}`},
		{http.MethodPut, base + "/location", `{"civic": [{"name": "RD", "value": "Main St"}], "source": {"kind": "manual"}}`},
	} {
		if code, _, msg := a.do(t, step.method, step.path, step.body); code/100 != 2 {
			t.Fatalf("%s %s = %d %q", step.method, step.path, code, msg)
		}
	}

	path := "/IncidentData/v1/incidents/" + url.PathEscape(incident.ID)

	for _, tc := range []struct {
		accept string
		want   int
	}{
		{"", http.StatusOK},
		{`application/emergency.eido+json; version="1,2,3"`, http.StatusOK},
		{"application/emergency.eido+json", http.StatusOK},
		{"*/*", http.StatusOK},
		{`application/emergency.eido+json; version="2"`, http.StatusNotAcceptable},
		{"text/html", http.StatusNotAcceptable},
	} {
		req := authRequest(http.MethodGet, path, "", a.token)
		if tc.accept != "" {
			req.Header.Set("Accept", tc.accept)
		}

		rec := serve(a.handler, req)
		if rec.Code != tc.want {
			t.Errorf("Accept %q = %d %s, want %d", tc.accept, rec.Code, rec.Body, tc.want)
			continue
		}

		if tc.want != http.StatusOK {
			continue
		}

		if ct := rec.Header().Get("Content-Type"); ct != `application/emergency.eido+json; version="1"` {
			t.Errorf("Content-Type = %q", ct)
		}

		var doc eido.EIDO
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatalf("EIDO %s: %v", rec.Body, err)
		}

		if doc.ID != incident.ID || doc.Version != "1.0" || doc.Incident == nil || doc.Incident.Type != "CARDIAC" ||
			len(doc.Notes) != 1 || len(doc.Locations) != 1 || doc.Agencies[0].ID != "psap.test" {
			t.Fatalf("EIDO = %s", rec.Body)
		}
	}

	missing := authRequest(http.MethodGet, "/IncidentData/v1/incidents/"+
		url.PathEscape("urn:emergency:uid:incidentid:0000000000:x"), "", a.token)
	if rec := serve(a.handler, missing); rec.Code != http.StatusNotFound {
		t.Fatalf("a missing incident = %d", rec.Code)
	}

	if rec := serve(a.handler, authRequest(http.MethodGet, path, "", "")); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token = %d", rec.Code)
	}

	want := testAdmin + ": EIDO of incident " + incident.ID + " sent to " + testAdmin
	if got := a.auditEvents(t, "retrieve_eido"); len(got) != 4 || !slices.Contains(got, want) {
		t.Fatalf("audit retrieve_eido = %q, want %q 4 times", got, want)
	}
}

func TestIncidentDataVersions(t *testing.T) {
	t.Parallel()

	a := newTestAPI(t)

	rec := serve(a.handler, authRequest(http.MethodGet, "/IncidentData/Versions", "", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("Versions = %d", rec.Code)
	}

	var v api.ServiceVersions
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil || v.Fingerprint == "" ||
		!slices.Equal(v.Versions, []api.ServiceVersion{{Major: 1, Minor: 0}}) {
		t.Fatalf("Versions = %s, %v", rec.Body, err)
	}
}

func TestDispatchSystem(t *testing.T) {
	t.Parallel()

	a := newTestAPI(t)
	cad := "cad@example.com"

	if code, _, _ := a.do(t, http.MethodPost, "/api/v1/users",
		`{"email": "`+cad+`", "password": "`+testPassword+`", "role_id": 3}`); code != http.StatusBadRequest {
		t.Fatalf("a dispatch system with a password = %d, want %d", code, http.StatusBadRequest)
	}

	if code, _, msg := a.do(t, http.MethodPost, "/api/v1/users", `{"email": "`+cad+`", "role_id": 3}`); code != http.StatusCreated {
		t.Fatalf("create a dispatch system = %d %q", code, msg)
	}

	if code, _, _ := a.do(t, http.MethodPut, "/api/v1/users/"+cad+"/password",
		`{"password": "`+testPassword+`"}`); code != http.StatusBadRequest {
		t.Fatalf("set the password of a dispatch system = %d, want %d", code, http.StatusBadRequest)
	}

	token := a.createToken(t, a.token, "/api/v1/users/"+cad+"/api-tokens", `{"name": "cad"}`)

	code, raw, msg := a.do(t, http.MethodPost, "/api/v1/incidents", `{"number": "+15555550100"}`)
	if code != http.StatusCreated {
		t.Fatalf("create incident = %d %q", code, msg)
	}

	incident := decode[api.Incident](t, raw)

	if code, _, _ := a.doAs(t, token, http.MethodGet, "/api/v1/incidents", ""); code != http.StatusOK {
		t.Fatalf("list incidents as a dispatch system = %d", code)
	}

	rec := serve(a.handler, authRequest(http.MethodGet, "/IncidentData/v1/incidents/"+url.PathEscape(incident.ID), "", token))
	if rec.Code != http.StatusOK {
		t.Fatalf("retrieve an EIDO as a dispatch system = %d %s", rec.Code, rec.Body)
	}

	if code, _, _ := a.doAs(t, token, http.MethodGet, "/api/v1/incidents/"+incident.ID, ""); code != http.StatusForbidden {
		t.Fatalf("get an incident as a dispatch system = %d, want %d", code, http.StatusForbidden)
	}

	want := cad + ": EIDO of incident " + incident.ID + " sent to " + cad
	if got := a.auditEvents(t, "retrieve_eido"); !slices.Contains(got, want) {
		t.Fatalf("audit retrieve_eido = %q, want %q", got, want)
	}
}
