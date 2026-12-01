package api_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/psap/internal/db"
)

func TestCalls(t *testing.T) {
	t.Parallel()

	store := openStore(t)
	h := newHandler(t, testConfig(t, store))

	c, err := store.InsertCall(t.Context(), db.Call{
		CallID: "c1", Trunk: "ims", Service: "urn:service:sos", Callback: "+15555550100",
		Locations: `[{"shape":{"type":"Point","positions":[{"latitude":1,"longitude":2}]}}]`,
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.InsertCall(t.Context(), db.Call{CallID: "c2", Trunk: "ims", Service: "urn:service:sos"}); err != nil {
		t.Fatal(err)
	}

	if err := store.EndCall(t.Context(), c.ID, db.CallAbandoned); err != nil {
		t.Fatal(err)
	}

	rec := serve(h, request(http.MethodGet, "/api/v1/calls?order=desc", ""))

	var list struct {
		Result api.ListCallsResponse `json:"result"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != http.StatusOK || len(list.Result.Items) != 2 ||
		list.Result.Items[0].Service != "urn:service:sos" || list.Result.Items[1].Locations[0].Shape.Positions[0].Longitude != 2 {
		t.Fatalf("list = %d %s", rec.Code, rec.Body.String())
	}

	rec = serve(h, request(http.MethodGet, "/api/v1/calls/counts", ""))

	var counts struct {
		Result api.CallCounts `json:"result"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &counts); err != nil || counts.Result.Received != 2 ||
		counts.Result.Ringing != 1 || counts.Result.Abandoned != 1 {
		t.Fatalf("counts = %d %s", rec.Code, rec.Body.String())
	}

	for path, want := range map[string]int{
		"/api/v1/calls/1":               http.StatusOK,
		"/api/v1/calls/99":              http.StatusNotFound,
		"/api/v1/calls/x":               http.StatusNotFound,
		"/api/v1/calls?order=sideways":  http.StatusBadRequest,
		"/api/v1/calls?limit=0":         http.StatusBadRequest,
		"/api/v1/calls?wait=31":         http.StatusBadRequest,
		"/api/v1/calls/counts?since=no": http.StatusBadRequest,
	} {
		if rec := serve(h, request(http.MethodGet, path, "")); rec.Code != want {
			t.Errorf("GET %s = %d, want %d", path, rec.Code, want)
		}
	}
}

func TestCallRetention(t *testing.T) {
	t.Parallel()

	h := newHandler(t, testConfig(t, openStore(t)))

	if rec := serve(h, request(http.MethodGet, "/api/v1/calls/retention", "")); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"max_age_days":31`) {
		t.Fatalf("GET = %d %s", rec.Code, rec.Body.String())
	}

	if rec := serve(h, request(http.MethodPut, "/api/v1/calls/retention", `{"max_age_days": 365}`)); rec.Code != http.StatusOK {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body.String())
	}

	if rec := serve(h, request(http.MethodGet, "/api/v1/calls/retention", "")); !strings.Contains(rec.Body.String(),
		`"max_age_days":365`) {
		t.Fatalf("after PUT = %s", rec.Body.String())
	}

	if rec := serve(h, request(http.MethodPut, "/api/v1/calls/retention", `{"max_age_days": 0}`)); rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT 0 days = %d", rec.Code)
	}
}
