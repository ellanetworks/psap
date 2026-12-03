package db

import (
	"errors"
	"testing"
	"time"
)

func TestAMLReports(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	top := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

	created, err := d.InsertAMLReport(ctx, AMLReport{
		MSISDN: "15550001", SMSC: "smsc", Raw: `A"ML=1;lt=+1.00000`, Encoding: "packed", Version: "1",
		Latitude: new(1.0), Longitude: new(-2.5), Radius: new(50), TimeOfPositioning: &top, Confidence: new(95),
		Method: "G", IMSI: "001010000000001", IMEI: "356708041746734", MCC: "001", MNC: "01",
		Findings: `[{"rule":"AML-7"}]`,
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := d.GetAMLReport(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}

	if *got.Latitude != 1 || *got.Longitude != -2.5 || *got.Radius != 50 || !got.TimeOfPositioning.Equal(top) ||
		*got.Confidence != 95 || got.Method != "G" || got.Findings != `[{"rule":"AML-7"}]` {
		t.Fatalf("report = %+v", got)
	}

	none, err := d.InsertAMLReport(ctx, AMLReport{MSISDN: "15550002", Method: "N"})
	if err != nil {
		t.Fatal(err)
	}

	list, err := d.ListAMLReports(ctx, AMLFilter{MSISDN: "15550002"})
	if err != nil || len(list) != 1 || list[0].ID != none.ID || list[0].Latitude != nil || list[0].Findings != "[]" {
		t.Fatalf("ListAMLReports = %+v, %v", list, err)
	}

	if list, err := d.ListAMLReports(ctx, AMLFilter{After: created.ID}); err != nil || len(list) != 1 {
		t.Fatalf("ListAMLReports after = %+v, %v", list, err)
	}

	if list, err := d.ListAMLReports(ctx, AMLFilter{
		MSISDN: "15550002", Since: none.CreatedAt, Until: none.CreatedAt,
	}); err != nil || len(list) != 1 {
		t.Fatalf("ListAMLReports in its time = %+v, %v", list, err)
	}

	if list, err := d.ListAMLReports(ctx, AMLFilter{MSISDN: "15550002", Since: none.CreatedAt.Add(time.Millisecond)}); err != nil ||
		len(list) != 0 {
		t.Fatalf("ListAMLReports since after it = %+v, %v", list, err)
	}

	if list, err := d.ListAMLReports(ctx, AMLFilter{MSISDN: "15550002", Until: none.CreatedAt.Add(-time.Millisecond)}); err != nil ||
		len(list) != 0 {
		t.Fatalf("ListAMLReports until before it = %+v, %v", list, err)
	}

	if _, err := d.DeleteIncidents(ctx, time.Time{}); err != nil {
		t.Fatal(err)
	}

	if _, err := d.GetAMLReport(ctx, created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("report after everything was deleted = %v, want %v", err, ErrNotFound)
	}
}
