package db

import (
	"errors"
	"strings"
	"testing"
)

func TestIncidentNotes(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	older, err := d.CreateIncident(ctx, urn(), "+15555550100")
	if err != nil {
		t.Fatal(err)
	}

	newer, err := d.CreateIncident(ctx, urn(), "+15555550100")
	if err != nil {
		t.Fatal(err)
	}

	first, err := d.AddIncidentNote(ctx, older.ID, "a@example.com", "Smoke on the second floor")
	if err != nil || first.Author != "a@example.com" || first.Text != "Smoke on the second floor" {
		t.Fatalf("note = %+v, %v", first, err)
	}

	if _, err := d.AddIncidentNote(ctx, newer.ID, "b@example.com", "Caller is the neighbour"); err != nil {
		t.Fatal(err)
	}

	if err := d.CloseIncident(ctx, older.ID, "a@example.com", "misdial", ""); err != nil {
		t.Fatal(err)
	}

	if _, err := d.AddIncidentNote(ctx, older.ID, "a@example.com", "Called back, all clear"); err != nil {
		t.Fatalf("a note on a closed incident = %v", err)
	}

	if err := d.ReopenIncident(ctx, older.ID, "a@example.com"); err != nil {
		t.Fatal(err)
	}

	kept, err := d.MergeIncident(ctx, newer.ID, older.ID, "a@example.com")
	if err != nil || kept != older.ID {
		t.Fatalf("merge = %d, %v", kept, err)
	}

	notes, err := d.ListIncidentNotes(ctx, older.ID)
	if err != nil {
		t.Fatal(err)
	}

	var texts []string
	for _, n := range notes {
		texts = append(texts, n.Text)
	}

	if got := strings.Join(texts, "|"); got != "Smoke on the second floor|Caller is the neighbour|Called back, all clear" {
		t.Fatalf("notes of the kept incident = %q", got)
	}

	if left, err := d.ListIncidentNotes(ctx, newer.ID); err != nil || len(left) != 0 {
		t.Fatalf("notes of the merged incident = %+v, %v", left, err)
	}

	if _, err := d.AddIncidentNote(ctx, newer.ID, "a@example.com", "late"); !errors.Is(err, ErrIncidentMerged) {
		t.Fatalf("a note on a merged incident = %v", err)
	}

	if _, err := d.AddIncidentNote(ctx, 999, "a@example.com", "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a note on an unknown incident = %v", err)
	}

	for _, text := range []string{"", strings.Repeat("é", MaxNoteLength+1)} {
		if _, err := d.AddIncidentNote(ctx, older.ID, "a@example.com", text); !errors.Is(err, ErrInvalid) {
			t.Fatalf("a note of %d characters = %v", len([]rune(text)), err)
		}
	}

	if _, err := d.AddIncidentNote(ctx, older.ID, "a@example.com", strings.Repeat("é", MaxNoteLength)); err != nil {
		t.Fatalf("a note of %d characters = %v", MaxNoteLength, err)
	}

	if err := d.CloseIncident(ctx, older.ID, "a@example.com", "misdial", ""); err != nil {
		t.Fatal(err)
	}

	if _, err := d.DeleteIncidents(ctx, older.CreatedAt.AddDate(1, 0, 0)); err != nil {
		t.Fatal(err)
	}

	var left int
	if err := d.reader().QueryRowContext(ctx, `SELECT count(*) FROM incident_notes`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("notes after deleting their incidents = %d, %v", left, err)
	}
}
