package db

import (
	"errors"
	"testing"
)

func TestRetention(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)

	r, err := d.GetRetention(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if r != (Retention{MaxAgeDays: 31}) {
		t.Fatalf("default = %+v, want 31 days", r)
	}

	if err := d.UpdateRetention(t.Context(), Retention{MaxAgeDays: 30}); err != nil {
		t.Fatal(err)
	}

	if r, err = d.GetRetention(t.Context()); err != nil || r.MaxAgeDays != 30 {
		t.Fatalf("retention = %+v, %v, want 30 days", r, err)
	}

	for _, days := range []int{0, 3651} {
		if err := d.UpdateRetention(t.Context(), Retention{MaxAgeDays: days}); !errors.Is(err, ErrConstraintCheck) {
			t.Errorf("UpdateRetention(%d) = %v, want %v", days, err, ErrConstraintCheck)
		}
	}
}
