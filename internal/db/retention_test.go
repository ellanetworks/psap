package db

import (
	"errors"
	"testing"
)

func TestTextRetention(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)

	r, err := d.GetTextRetention(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if r != (TextRetention{MaxAgeDays: 31}) {
		t.Fatalf("default = %+v, want 31 days", r)
	}

	if err := d.UpdateTextRetention(t.Context(), TextRetention{MaxAgeDays: 30}); err != nil {
		t.Fatal(err)
	}

	if r, err = d.GetTextRetention(t.Context()); err != nil || r.MaxAgeDays != 30 {
		t.Fatalf("retention = %+v, %v, want 30 days", r, err)
	}

	for _, days := range []int{0, 3651} {
		if err := d.UpdateTextRetention(t.Context(), TextRetention{MaxAgeDays: days}); !errors.Is(err, ErrConstraintCheck) {
			t.Errorf("UpdateTextRetention(%d) = %v, want %v", days, err, ErrConstraintCheck)
		}
	}
}
