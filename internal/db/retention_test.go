package db

import (
	"errors"
	"testing"
)

func TestRetentionDefaults(t *testing.T) {
	t.Parallel()

	r, err := openTestDB(t).GetRetention(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if want := (Retention{MaxAgeDays: 7, MaxCalls: 10000}); r != want {
		t.Fatalf("retention = %+v, want %+v", r, want)
	}
}

func TestUpdateRetention(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	want := Retention{MaxAgeDays: 30, MaxCalls: 500}

	if err := d.UpdateRetention(t.Context(), want); err != nil {
		t.Fatal(err)
	}

	got, err := d.GetRetention(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if got != want {
		t.Fatalf("retention = %+v, want %+v", got, want)
	}
}

func TestUpdateRetentionRejectsOutOfRange(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)

	for _, r := range []Retention{{MaxAgeDays: 0, MaxCalls: 1}, {MaxAgeDays: 1, MaxCalls: 0}, {MaxAgeDays: 3651, MaxCalls: 1}} {
		if err := d.UpdateRetention(t.Context(), r); !errors.Is(err, ErrConstraintCheck) {
			t.Errorf("UpdateRetention(%+v) = %v, want %v", r, err, ErrConstraintCheck)
		}
	}
}
