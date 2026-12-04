package api_test

import (
	"net/http"
	"slices"
	"strconv"
	"testing"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/psap/internal/db"
)

func TestIncidentLocation(t *testing.T) {
	t.Parallel()

	a := newTestAPI(t)
	ctx := t.Context()

	c, err := a.store.InsertCall(ctx, db.Call{CallID: "sip-1", Trunk: "ims", Service: "urn:service:sos", Number: "+15555550100"},
		testURN())
	if err != nil {
		t.Fatal(err)
	}

	if err := a.store.UpdateCallLocations(ctx, c.ID,
		`[{"shape":{"type":"Circle","positions":[{"latitude":45.4,"longitude":-75.7}],"radius":50},"method":"Cell"}]`); err != nil {
		t.Fatal(err)
	}

	other, err := a.store.InsertCall(ctx, db.Call{CallID: "sip-2", Trunk: "ims", Service: "urn:service:sos", Number: "+15555550199"},
		testURN())
	if err != nil {
		t.Fatal(err)
	}

	lat, lon := 45.41, -75.71

	rep, err := a.store.InsertAMLReport(ctx, db.AMLReport{MSISDN: "15555550100", Latitude: &lat, Longitude: &lon, Method: "GNSS"})
	if err != nil {
		t.Fatal(err)
	}

	stranger, err := a.store.InsertAMLReport(ctx, db.AMLReport{MSISDN: "15555550199", Latitude: &lat, Longitude: &lon, Method: "GNSS"})
	if err != nil {
		t.Fatal(err)
	}

	incident, _ := a.store.GetIncident(ctx, c.IncidentID)
	path := "/api/v1/incidents/" + incident.URN + "/location"

	code, raw, msg := a.do(t, http.MethodGet, "/api/v1/incidents/"+incident.URN, "")
	if got := decode[api.Incident](t, raw); code != http.StatusOK || got.Location != nil || got.CallerLocation == nil ||
		got.CallerLocation.Source != "aml" || got.CallerLocation.ID != rep.ID {
		t.Fatalf("incident = %d %q %+v", code, msg, got)
	}

	code, raw, msg = a.do(t, http.MethodPut, path, `{"civic": [{"name": "HNO", "value": "12"}, {"name": "RD", "value": "Main St"}],
		"shape": {"type": "Point", "positions": [{"latitude": 45.42, "longitude": -75.69, "altitude": 70}]},
		"verified": true, "source": {"kind": "manual"}}`)
	if code != http.StatusOK {
		t.Fatalf("set = %d %q", code, msg)
	}

	l := decode[api.Incident](t, raw).Location
	if l == nil || l.Method != "Manual" || !l.Verified || l.SetBy != testAdmin || len(l.Civic) != 2 || l.Shape == nil ||
		l.Source.Kind != "manual" {
		t.Fatalf("location = %+v", l)
	}

	code, raw, msg = a.do(t, http.MethodPut, path, `{"shape": {"type": "Circle", "positions": [{"latitude": 45.4,
		"longitude": -75.7}], "radius": 50}, "source": {"kind": "call", "call_id": `+strconv.FormatInt(c.ID, 10)+`, "index": 0}}`)
	if l := decode[api.Incident](t, raw).Location; code != http.StatusOK || l == nil || l.Method != "Cell" || l.Verified ||
		len(l.Civic) != 0 || l.Source.CallID == nil || *l.Source.CallID != c.ID {
		t.Fatalf("copy a call location = %d %q %+v", code, msg, l)
	}

	code, raw, msg = a.do(t, http.MethodPut, path, `{"shape": {"type": "Point", "positions": [{"latitude": 45.41,
		"longitude": -75.71}]}, "source": {"kind": "aml", "aml_id": `+strconv.FormatInt(rep.ID, 10)+`}}`)
	if l := decode[api.Incident](t, raw).Location; code != http.StatusOK || l == nil || l.Method != "GNSS" {
		t.Fatalf("copy an AML location = %d %q %+v", code, msg, l)
	}

	point := `"shape": {"type": "Point", "positions": [{"latitude": 1, "longitude": 1}]}`

	for _, tc := range []struct {
		body string
		want int
	}{
		{`{"source": {"kind": "manual"}}`, http.StatusBadRequest},
		{
			`{"shape": {"type": "Point", "positions": [{"latitude": 91, "longitude": 1}]}, "source": {"kind": "manual"}}`,
			http.StatusBadRequest,
		},
		{`{"civic": [{"name": "country", "value": "Canada"}], "source": {"kind": "manual"}}`, http.StatusBadRequest},
		{`{` + point + `, "source": {"kind": "guess"}}`, http.StatusBadRequest},
		{`{` + point + `, "source": {"kind": "manual", "call_id": 1}}`, http.StatusBadRequest},
		{
			`{` + point + `, "source": {"kind": "call", "call_id": ` + strconv.FormatInt(other.ID, 10) + `, "index": 0}}`,
			http.StatusBadRequest,
		},
		{
			`{` + point + `, "source": {"kind": "call", "call_id": ` + strconv.FormatInt(c.ID, 10) + `, "index": 1}}`,
			http.StatusBadRequest,
		},
		{
			`{` + point + `, "source": {"kind": "aml", "aml_id": ` + strconv.FormatInt(stranger.ID, 10) + `}}`,
			http.StatusBadRequest,
		},
		{`{` + point + `, "source": {"kind": "manual"}, "note": "x"}`, http.StatusBadRequest},
	} {
		if code, _, msg := a.do(t, http.MethodPut, path, tc.body); code != tc.want {
			t.Errorf("PUT %s = %d %q, want %d", tc.body, code, msg, tc.want)
		}
	}

	code, raw, msg = a.do(t, http.MethodDelete, path, "")
	if got := decode[api.Incident](t, raw); code != http.StatusOK || got.Location != nil {
		t.Fatalf("clear = %d %q %+v", code, msg, got.Location)
	}

	if err := a.store.EndCall(ctx, c.ID, db.CallAbandoned, 0); err != nil {
		t.Fatal(err)
	}

	if code, _, msg := a.do(t, http.MethodPost, "/api/v1/incidents/"+incident.URN+"/close", `{"disposition":"misdial"}`); code != http.StatusOK {
		t.Fatalf("close = %d %q", code, msg)
	}

	if code, _, _ := a.do(t, http.MethodPut, path, `{`+point+`, "source": {"kind": "manual"}}`); code != http.StatusConflict {
		t.Fatalf("set on a closed incident = %d, want %d", code, http.StatusConflict)
	}

	if code, _, _ := a.do(t, http.MethodDelete, "/api/v1/incidents/urn:emergency:uid:incidentid:0000000000:x/location",
		""); code != http.StatusNotFound {
		t.Fatalf("clear an unknown incident = %d", code)
	}

	for action, want := range map[string]string{
		"set_incident_location":   testAdmin + ": Emergency location of incident " + incident.URN + " set",
		"clear_incident_location": testAdmin + ": Emergency location of incident " + incident.URN + " cleared",
	} {
		if got := a.auditEvents(t, action); !slices.Contains(got, want) {
			t.Errorf("audit %s = %q, want %q", action, got, want)
		}
	}
}
