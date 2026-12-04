package db

import (
	"encoding/json"
	"errors"
	"testing"
)

const (
	mainStreet = `{"civic":[{"name":"HNO","value":"12"},{"name":"RD","value":"Main St"}],"method":"Manual","verified":true}`
	elmStreet  = `{"civic":[{"name":"RD","value":"Elm St"}],"method":"Manual"}`
)

func TestSetIncidentLocation(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	i, err := d.CreateIncident(ctx, urn(), "+15555550100")
	if err != nil {
		t.Fatal(err)
	}

	if got, _ := d.GetIncident(ctx, i.ID); got.Location != nil {
		t.Fatalf("a new incident has location %+v", got.Location)
	}

	for range 2 {
		if err := d.SetIncidentLocation(ctx, i.ID, json.RawMessage(mainStreet), "a@example.com"); err != nil {
			t.Fatal(err)
		}
	}

	got, err := d.GetIncident(ctx, i.ID)
	if err != nil || got.Location == nil || got.Location.SetBy != "a@example.com" || !sameJSON(string(got.Location.Location), mainStreet) {
		t.Fatalf("location = %+v, %v", got.Location, err)
	}

	if err := d.SetIncidentLocation(ctx, i.ID, nil, "b@example.com"); err != nil {
		t.Fatal(err)
	}

	if got, _ := d.GetIncident(ctx, i.ID); got.Location != nil {
		t.Fatalf("a cleared location = %+v", got.Location)
	}

	var rows int
	if err := d.reader().QueryRowContext(ctx, `SELECT count(*) FROM incident_locations WHERE incident_id = ?`, i.ID).Scan(&rows); err != nil || rows != 2 {
		t.Fatalf("history = %d rows, %v, want 2: an unchanged location is not written again", rows, err)
	}

	if err := d.CloseIncident(ctx, i.ID, "a@example.com", "misdial", ""); err != nil {
		t.Fatal(err)
	}

	if err := d.SetIncidentLocation(ctx, i.ID, json.RawMessage(elmStreet), "a@example.com"); !errors.Is(err, ErrIncidentClosed) {
		t.Fatalf("setting the location of a closed incident = %v", err)
	}

	if err := d.SetIncidentLocation(ctx, 999, json.RawMessage(elmStreet), "a@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("setting the location of an unknown incident = %v", err)
	}
}

func TestMergeIncidentLocation(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	incident := func() int64 {
		t.Helper()

		i, err := d.CreateIncident(ctx, urn(), "+15555550100")
		if err != nil {
			t.Fatal(err)
		}

		return i.ID
	}

	location := func(id int64) string {
		t.Helper()

		i, err := d.GetIncident(ctx, id)
		if err != nil {
			t.Fatal(err)
		}

		if i.Location == nil {
			return ""
		}

		return string(i.Location.Location)
	}

	older, newer := incident(), incident()
	if err := d.SetIncidentLocation(ctx, newer, json.RawMessage(elmStreet), "b@example.com"); err != nil {
		t.Fatal(err)
	}

	if kept, err := d.MergeIncident(ctx, newer, older, "a@example.com"); err != nil || kept != older {
		t.Fatalf("merge = %d, %v", kept, err)
	}

	if got := location(older); !sameJSON(got, elmStreet) {
		t.Fatalf("an incident without a location took %s, want the other's", got)
	}

	if i, _ := d.GetIncident(ctx, older); i.Location.SetBy != "b@example.com" {
		t.Fatalf("set by %q, want the author of the other's location", i.Location.SetBy)
	}

	third := incident()
	if err := d.SetIncidentLocation(ctx, third, json.RawMessage(mainStreet), "c@example.com"); err != nil {
		t.Fatal(err)
	}

	if _, err := d.MergeIncident(ctx, older, third, "a@example.com"); err != nil {
		t.Fatal(err)
	}

	if got := location(older); !sameJSON(got, elmStreet) {
		t.Fatalf("the kept incident's location = %s, want its own", got)
	}
}

func TestCallerLocation(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	c, err := d.InsertCall(ctx, call("+15555550100"), urn())
	if err != nil {
		t.Fatal(err)
	}

	if i, _ := d.GetIncident(ctx, c.IncidentID); i.Caller != nil {
		t.Fatalf("caller location without one = %+v", i.Caller)
	}

	sent := `[{"shape":{"type":"Circle","positions":[{"latitude":45.4,"longitude":-75.7}],"radius":50},"method":"Cell"}]`
	if err := d.UpdateCallLocations(ctx, c.ID, sent); err != nil {
		t.Fatal(err)
	}

	i, err := d.GetIncident(ctx, c.IncidentID)
	if err != nil || i.Caller == nil || i.Caller.Source != CallerLocationCall || i.Caller.ID != c.ID ||
		!sameJSON(string(i.Caller.Location), sent[1:len(sent)-1]) {
		t.Fatalf("caller location from the call = %+v, %v", i.Caller, err)
	}

	lat, lon, radius := 45.41, -75.71, 8

	r, err := d.InsertAMLReport(ctx, AMLReport{
		MSISDN: "15555550100", Latitude: &lat, Longitude: &lon, Radius: &radius,
		Method: "GNSS",
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := d.InsertAMLReport(ctx, AMLReport{MSISDN: "15555550199", Latitude: &lon, Longitude: &lat, Method: "GNSS"}); err != nil {
		t.Fatal(err)
	}

	want := `{"shape":{"type":"Circle","positions":[{"latitude":45.41,"longitude":-75.71}],"radius":8},"method":"GNSS"}`

	i, err = d.GetIncident(ctx, c.IncidentID)
	if err != nil || i.Caller == nil || i.Caller.Source != CallerLocationAML || i.Caller.ID != r.ID ||
		!sameJSON(string(i.Caller.Location), want) {
		t.Fatalf("caller location from the handset = %+v, %v", i.Caller, err)
	}
}
