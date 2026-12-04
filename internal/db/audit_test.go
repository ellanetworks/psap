package db

import (
	"errors"
	"slices"
	"testing"
	"time"
)

func TestAuditEvents(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()
	t0 := time.Date(2026, 12, 4, 17, 0, 0, 0, time.UTC)

	for i, e := range []AuditEvent{
		{Actor: "a@example.com", Action: "close_incident", IP: "10.0.0.1", Details: "Incident closed"},
		{Actor: "b@example.com", Action: "close_incident", IP: "10.0.0.2", Details: "Incident closed"},
		{Actor: "a@example.com", Action: "auth_login", IP: "10.0.0.1", Details: "User logged in"},
	} {
		e.CreatedAt = t0.Add(time.Duration(i) * time.Hour)
		if err := d.InsertAuditEvent(ctx, e); err != nil {
			t.Fatal(err)
		}
	}

	all, total, err := d.ListAuditEvents(ctx, AuditFilter{}, 1, 2)
	if err != nil || total != 3 || len(all) != 2 || all[0].Action != "auth_login" {
		t.Fatalf("first page = %+v, %d, %v; want the newest first", all, total, err)
	}

	for _, tc := range []struct {
		f    AuditFilter
		want int
	}{
		{AuditFilter{Actor: "A@example.com"}, 2},
		{AuditFilter{Action: "close_incident"}, 2},
		{AuditFilter{Start: t0.Add(time.Hour)}, 2},
		{AuditFilter{End: t0.Add(time.Hour)}, 1},
		{AuditFilter{Actor: "a@example.com", Action: "close_incident"}, 1},
	} {
		if _, n, err := d.ListAuditEvents(ctx, tc.f, 1, 10); err != nil || n != tc.want {
			t.Errorf("%+v = %d, %v, want %d", tc.f, n, err, tc.want)
		}
	}

	users, actions, err := d.ListAuditValues(ctx)
	if err != nil || !slices.Equal(users, []string{"a@example.com", "b@example.com"}) ||
		!slices.Equal(actions, []string{"auth_login", "close_incident"}) {
		t.Fatalf("ListAuditValues = %v, %v, %v", users, actions, err)
	}

	if n, err := d.DeleteAuditEvents(ctx, t0.Add(90*time.Minute)); err != nil || n != 2 {
		t.Fatalf("DeleteAuditEvents = %d, %v, want 2", n, err)
	}

	if days, err := d.GetAuditRetention(ctx); err != nil || days != 31 {
		t.Fatalf("default audit retention = %d, %v", days, err)
	}

	if err := d.UpdateAuditRetention(ctx, 400); err != nil {
		t.Fatal(err)
	}

	if days, _ := d.GetAuditRetention(ctx); days != 400 {
		t.Fatalf("audit retention = %d, want 400", days)
	}

	if err := d.UpdateAuditRetention(ctx, 0); !errors.Is(err, ErrInvalid) {
		t.Fatalf("an audit retention of 0 days = %v", err)
	}
}
