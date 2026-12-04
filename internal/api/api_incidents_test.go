package api_test

import (
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/psap/internal/db"
)

const closeBody = `{"disposition": "handled"}`

func TestIncidents(t *testing.T) {
	t.Parallel()

	store := openStore(t)
	h := newHandler(t, testConfig(t, store))
	ctx := t.Context()

	firstURN, secondURN := testURN(), testURN()

	first, err := store.InsertCall(ctx, db.Call{
		CallID: "sip-1", Trunk: "ims", Service: "urn:service:sos",
		Number: "+15555550100",
	}, firstURN)
	if err != nil {
		t.Fatal(err)
	}

	second, err := store.InsertCall(ctx, db.Call{
		CallID: "sip-2", Trunk: "ims", Service: "urn:service:sos",
		Number: "+15555550100",
	}, secondURN)
	if err != nil {
		t.Fatal(err)
	}

	path := func(id, rest string) string {
		return "/api/v1/incidents/" + id + rest
	}

	if c := call[api.Call](t, h, http.MethodGet, "/api/v1/calls/"+strconv.FormatInt(first.ID, 10), "", http.StatusOK); c.IncidentID != firstURN {
		t.Fatalf("the call's incident = %q, want %q", c.IncidentID, firstURN)
	}

	got := call[api.Incident](t, h, http.MethodGet, path(firstURN, ""), "", http.StatusOK)
	if got.LastCall == nil || *got.LastCall != "ringing" {
		t.Fatalf("last call = %v, want ringing", got.LastCall)
	}

	if got.ID != firstURN || got.State != "open" || !got.Ringing || !got.Live || got.Calls != 1 ||
		len(got.Numbers) != 1 || got.Numbers[0] != "+15555550100" || got.ClosedAt != nil || got.ClosedBy != nil ||
		!strings.HasSuffix(got.ID, ":psap.test") {
		t.Fatalf("incident = %+v", got)
	}

	list := call[api.ListIncidentsResponse](t, h, http.MethodGet, "/api/v1/incidents?order=desc&state=open&number=%2B15555550100",
		"", http.StatusOK)
	if len(list.Items) != 2 || list.Items[0].ID != secondURN {
		t.Fatalf("open incidents of the number = %+v", list)
	}

	soon := url.QueryEscape(got.CreatedAt.Add(time.Minute).Format(time.RFC3339))
	if later := call[api.ListIncidentsResponse](t, h, http.MethodGet, "/api/v1/incidents?start="+soon, "", http.StatusOK); len(later.Items) != 0 {
		t.Fatalf("incidents started after a minute from now = %+v", later)
	}

	before := url.QueryEscape(got.CreatedAt.Add(-time.Minute).Format(time.RFC3339))
	if window := call[api.ListIncidentsResponse](t, h, http.MethodGet, "/api/v1/incidents?start="+before+"&end="+soon, "",
		http.StatusOK); len(window.Items) != 2 {
		t.Fatalf("incidents started in the last minute = %+v", window)
	}

	found := call[api.ListIncidentsResponse](t, h, http.MethodGet, "/api/v1/incidents?q="+got.ID, "", http.StatusOK)
	if len(found.Items) != 1 || found.Items[0].ID != firstURN {
		t.Fatalf("search by URN = %+v", found)
	}

	callError(t, h, http.MethodPost, path(firstURN, "/close"), closeBody, http.StatusConflict)

	merged := call[api.Incident](t, h, http.MethodPost, path(firstURN, "/merge"),
		`{"with": "`+secondURN+`"}`, http.StatusOK)
	if merged.ID != firstURN || merged.Calls != 2 {
		t.Fatalf("merge = %+v", merged)
	}

	if merged := call[api.ListIncidentsResponse](t, h, http.MethodGet, "/api/v1/incidents?state=merged", "",
		http.StatusOK); len(merged.Items) != 1 || merged.Items[0].ID != secondURN {
		t.Fatalf("merged incidents = %+v", merged)
	}

	if closed := call[api.ListIncidentsResponse](t, h, http.MethodGet, "/api/v1/incidents?state=closed", "",
		http.StatusOK); len(closed.Items) != 0 {
		t.Fatalf("closed incidents without the merged one = %+v", closed)
	}

	source := call[api.Incident](t, h, http.MethodGet, path(secondURN, ""), "", http.StatusOK)
	if source.State != "merged" || source.MergedInto == nil || *source.MergedInto != firstURN ||
		source.ClosedBy == nil || *source.ClosedBy != "admin@example.com" {
		t.Fatalf("merged incident = %+v", source)
	}

	for _, c := range []int64{first.ID, second.ID} {
		if err := store.EndCall(ctx, c, db.CallAbandoned, 0); err != nil {
			t.Fatal(err)
		}
	}

	closed := call[api.Incident](t, h, http.MethodPost, path(firstURN, "/close"), closeBody, http.StatusOK)
	if closed.State != "closed" || closed.ClosedAt == nil || closed.Live {
		t.Fatalf("closed = %+v", closed)
	}

	reopened := call[api.Incident](t, h, http.MethodPost, path(firstURN, "/reopen"), "", http.StatusOK)
	if reopened.State != "open" || reopened.ClosedAt != nil || reopened.ClosedBy != nil {
		t.Fatalf("reopened = %+v", reopened)
	}

	callError(t, h, http.MethodPost, path(firstURN, "/reopen"), "", http.StatusConflict)
	callError(t, h, http.MethodPost, path(secondURN, "/reopen"), "", http.StatusConflict)
	call[api.Incident](t, h, http.MethodPost, path(firstURN, "/close"), closeBody, http.StatusOK)

	if counts := call[api.IncidentCounts](t, h, http.MethodGet, "/api/v1/incidents/counts", "", http.StatusOK); counts !=
		(api.IncidentCounts{}) {
		t.Fatalf("counts = %+v", counts)
	}

	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPost, path(firstURN, "/close"), closeBody, http.StatusConflict},
		{http.MethodPost, path(firstURN, "/merge"), `{"with": "` + secondURN + `"}`, http.StatusConflict},
		{http.MethodPost, path(firstURN, "/merge"), `{"with": "urn:emergency:uid:incidentid:0000000000:x"}`, http.StatusBadRequest},
		{http.MethodPost, path(firstURN, "/merge"), `{"with": 2}`, http.StatusBadRequest},
		{http.MethodPost, path(firstURN, "/merge"), `{}`, http.StatusBadRequest},
		{http.MethodPost, path("urn:emergency:uid:incidentid:0000000000:x", "/close"), closeBody, http.StatusNotFound},
		{http.MethodGet, path("urn:emergency:uid:incidentid:0000000000:x", ""), "", http.StatusNotFound},
		{http.MethodGet, "/api/v1/incidents/x", "", http.StatusNotFound},
		{http.MethodGet, "/api/v1/incidents?state=lost", "", http.StatusBadRequest},
		{http.MethodGet, "/api/v1/incidents?order=up", "", http.StatusBadRequest},
		{http.MethodGet, "/api/v1/incidents?limit=0", "", http.StatusBadRequest},
		{http.MethodGet, "/api/v1/incidents?wait=31", "", http.StatusBadRequest},
		{http.MethodGet, "/api/v1/incidents?start=yesterday", "", http.StatusBadRequest},
		{http.MethodGet, "/api/v1/incidents?start=2026-12-02T00:00:00Z&end=2026-12-01T00:00:00Z", "", http.StatusBadRequest},
		{http.MethodGet, "/api/v1/incidents?q=" + strings.Repeat("a", 201), "", http.StatusBadRequest},
	} {
		callError(t, h, tc.method, tc.path, tc.body, tc.want)
	}
}

func TestSameIncidentMerge(t *testing.T) {
	t.Parallel()

	store := openStore(t)
	h := newHandler(t, testConfig(t, store))

	id := testURN()

	if _, err := store.InsertCall(t.Context(), db.Call{CallID: "sip-1", Trunk: "ims", Service: "urn:service:sos"}, id); err != nil {
		t.Fatal(err)
	}

	callError(t, h, http.MethodPost, "/api/v1/incidents/"+id+"/merge", `{"with": "`+id+`"}`, http.StatusBadRequest)
}

func TestIncidentAML(t *testing.T) {
	t.Parallel()

	store := openStore(t)
	h := newHandler(t, testConfig(t, store))

	locatedURN, unknownURN := testURN(), testURN()

	if _, err := store.InsertCall(t.Context(), db.Call{
		CallID: "c1", Trunk: "ims", Service: "urn:service:sos", Number: "+1-555-555-0100",
	}, locatedURN); err != nil {
		t.Fatal(err)
	}

	if _, err := store.InsertCall(t.Context(), db.Call{
		CallID: "c2", Trunk: "ims", Service: "urn:service:sos", Number: "sip:caller@ims.example.com",
	}, unknownURN); err != nil {
		t.Fatal(err)
	}

	for _, msisdn := range []string{"15555550100", "15555550199"} {
		if _, err := store.InsertAMLReport(t.Context(), db.AMLReport{
			MSISDN: msisdn, Latitude: new(45.4), Longitude: new(-75.7), Radius: new(12), Method: "G",
		}); err != nil {
			t.Fatal(err)
		}
	}

	got := call[api.ListAMLReportsResponse](t, h, http.MethodGet,
		"/api/v1/incidents/"+locatedURN+"/aml", "", http.StatusOK)
	if len(got.Items) != 1 || got.Items[0].MSISDN != "15555550100" || *got.Items[0].Radius != 12 {
		t.Fatalf("AML of the incident = %+v", got)
	}

	none := call[api.ListAMLReportsResponse](t, h, http.MethodGet,
		"/api/v1/incidents/"+unknownURN+"/aml", "", http.StatusOK)
	if len(none.Items) != 0 {
		t.Fatalf("AML of an incident without a number = %+v", none)
	}

	callError(t, h, http.MethodGet, "/api/v1/incidents/99/aml", "", http.StatusNotFound)
}

func TestCreateIncidentAndCall(t *testing.T) {
	t.Parallel()

	store := openStore(t)
	v := &voice{}
	cfg := testConfig(t, store)
	cfg.Voice = v
	cfg.ElementID = "psap.test"
	h := newHandler(t, cfg)

	created := call[api.Incident](t, h, http.MethodPost, "/api/v1/incidents", `{"number": "+1-613-555-0142"}`,
		http.StatusCreated)
	if !strings.HasSuffix(created.ID, ":psap.test") || created.State != "open" || len(created.Numbers) != 1 ||
		created.Numbers[0] != "+16135550142" {
		t.Fatalf("created = %+v", created)
	}

	if empty := call[api.Incident](t, h, http.MethodPost, "/api/v1/incidents", `{}`, http.StatusCreated); len(empty.Numbers) != 0 {
		t.Fatalf("an incident without a number = %+v", empty)
	}

	callError(t, h, http.MethodPost, "/api/v1/incidents", `{"number": "6135550142"}`, http.StatusBadRequest)

	path := "/api/v1/incidents/" + url.PathEscape(created.ID) + "/call"

	callError(t, h, http.MethodPost, path, `{"number": "+16135550142", "sdp": "v=0 offer"}`, http.StatusConflict)

	if _, err := store.CreateSIPTrunk(t.Context(), db.SIPTrunk{
		Name: "ims", Enabled: true, InboundCIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")},
	}); err != nil {
		t.Fatal(err)
	}

	v.err = nil

	placed := call[api.Callback](t, h, http.MethodPost, path, `{"number": "+16135550142", "sdp": "v=0 offer"}`,
		http.StatusCreated)
	if placed.SDP != "v=0 call answer for v=0 offer" || v.trunk != "ims" || v.number != "+16135550142" ||
		v.by != "admin@example.com" {
		t.Fatalf("call = %+v, voice %+v", placed, v)
	}

	callError(t, h, http.MethodPost, path, `{"number": "6135550142", "sdp": "v=0"}`, http.StatusBadRequest)
	callError(t, h, http.MethodPost, path, `{"number": "+16135550142"}`, http.StatusBadRequest)
}
