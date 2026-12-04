package db

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
)

func kinds(t *testing.T, d *DB, id int64) []string {
	t.Helper()

	entries, err := d.ListIncidentEntries(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	out := []string{}
	for _, e := range entries {
		out = append(out, e.Kind+":"+e.Actor+":"+e.Value)
	}

	return out
}

func TestSetIncidentType(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	i, err := d.CreateIncident(ctx, urn(), "+15555550100")
	if err != nil {
		t.Fatal(err)
	}

	for _, code := range []string{"CARDIAC", "CARDIAC", "STROKE"} {
		if err := d.SetIncidentType(ctx, i.ID, code, "a@example.com"); err != nil {
			t.Fatal(err)
		}
	}

	if got, _ := d.GetIncident(ctx, i.ID); got.Type != "STROKE" {
		t.Fatalf("type = %q, want STROKE", got.Type)
	}

	want := []string{"type:a@example.com:CARDIAC", "type:a@example.com:STROKE"}
	if got := kinds(t, d, i.ID); !slices.Equal(got, want) {
		t.Fatalf("entries = %v, want %v: an unchanged type is not written again", got, want)
	}

	if err := d.SetIncidentType(ctx, i.ID, "", "a@example.com"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("an empty type = %v, want ErrInvalid", err)
	}

	if err := d.CloseIncident(ctx, i.ID, "a@example.com", "handled", ""); err != nil {
		t.Fatal(err)
	}

	if err := d.SetIncidentType(ctx, i.ID, "FIRE", "a@example.com"); !errors.Is(err, ErrIncidentClosed) {
		t.Fatalf("setting the type of a closed incident = %v", err)
	}

	if err := d.SetIncidentType(ctx, 99, "FIRE", "a@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("setting the type of a missing incident = %v", err)
	}
}

func TestCloseAndReopenEntries(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	c, err := d.InsertCall(ctx, call("+15555550100"), urn())
	if err != nil {
		t.Fatal(err)
	}

	id := c.IncidentID

	if err := d.EndCall(ctx, c.ID, CallEnded, 0); err != nil {
		t.Fatal(err)
	}

	if err := d.CloseIncident(ctx, id, "a@example.com", "misdial", "Wrong number"); err != nil {
		t.Fatal(err)
	}

	got, err := d.GetIncident(ctx, id)
	if err != nil || got.Dispose != "misdial" || got.State != IncidentClosed {
		t.Fatalf("closed incident = %+v, %v", got, err)
	}

	notes, err := d.ListIncidentNotes(ctx, id)
	if err != nil || len(notes) != 1 || notes[0].Text != "Wrong number" || notes[0].Author != "a@example.com" {
		t.Fatalf("closing note = %+v, %v", notes, err)
	}

	if err := d.ReopenIncident(ctx, id, "b@example.com"); err != nil {
		t.Fatal(err)
	}

	if got, _ := d.GetIncident(ctx, id); got.Dispose != "misdial" {
		t.Fatalf("a reopened incident lost its disposition: %q", got.Dispose)
	}

	if err := d.CloseIncident(ctx, id, "a@example.com", "handled", ""); err != nil {
		t.Fatal(err)
	}

	i, err := d.GetIncident(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	again := call("+15555550100")
	again.CallID = "call-again"

	if _, err := d.InsertCall(ctx, again, i.URN); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"closed:a@example.com:misdial", "reopened:b@example.com:", "closed:a@example.com:handled", "reopened::",
	}
	if got := kinds(t, d, id); !slices.Equal(got, want) {
		t.Fatalf("entries = %v, want %v", got, want)
	}

	if err := d.CloseIncident(ctx, id, "a@example.com", "", ""); !errors.Is(err, ErrIncidentLive) {
		t.Fatalf("closing with a call in progress = %v", err)
	}
}

func TestEntriesIncludeLocations(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	i, err := d.CreateIncident(ctx, urn(), "+15555550100")
	if err != nil {
		t.Fatal(err)
	}

	if err := d.SetIncidentLocation(ctx, i.ID, json.RawMessage(mainStreet), "a@example.com"); err != nil {
		t.Fatal(err)
	}

	if err := d.SetIncidentLocation(ctx, i.ID, nil, "b@example.com"); err != nil {
		t.Fatal(err)
	}

	entries, err := d.ListIncidentEntries(ctx, i.ID)
	if err != nil || len(entries) != 2 {
		t.Fatalf("entries = %+v, %v", entries, err)
	}

	if entries[0].Kind != EntryLocation || !sameJSON(string(entries[0].Location), mainStreet) || entries[1].Location != nil ||
		entries[1].Actor != "b@example.com" {
		t.Fatalf("location entries = %+v", entries)
	}
}

func TestMergeKeepsType(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	older, err := d.CreateIncident(ctx, urn(), "+15555550100")
	if err != nil {
		t.Fatal(err)
	}

	newer, err := d.CreateIncident(ctx, urn(), "+15555550101")
	if err != nil {
		t.Fatal(err)
	}

	third, err := d.CreateIncident(ctx, urn(), "+15555550102")
	if err != nil {
		t.Fatal(err)
	}

	if err := d.SetIncidentType(ctx, newer.ID, "FIRE", "a@example.com"); err != nil {
		t.Fatal(err)
	}

	if err := d.SetIncidentType(ctx, third.ID, "MVA", "a@example.com"); err != nil {
		t.Fatal(err)
	}

	if _, err := d.MergeIncident(ctx, newer.ID, older.ID, "b@example.com"); err != nil {
		t.Fatal(err)
	}

	if got, _ := d.GetIncident(ctx, older.ID); got.Type != "FIRE" {
		t.Fatalf("kept type = %q, want the newer incident's FIRE", got.Type)
	}

	if _, err := d.MergeIncident(ctx, third.ID, older.ID, "b@example.com"); err != nil {
		t.Fatal(err)
	}

	if got, _ := d.GetIncident(ctx, older.ID); got.Type != "FIRE" {
		t.Fatalf("kept type = %q, want FIRE to win over MVA", got.Type)
	}

	want := []string{
		"type:b@example.com:FIRE", "merged:b@example.com:" + newer.URN, "merged:b@example.com:" + third.URN,
	}
	if got := kinds(t, d, older.ID); !slices.Equal(got, want) {
		t.Fatalf("entries = %v, want %v", got, want)
	}

	if got, _ := d.ListIncidents(ctx, IncidentFilter{State: IncidentOpen, Query: "fire"}); len(got) != 1 || got[0].ID != older.ID {
		t.Fatalf("search by type = %+v", got)
	}
}
