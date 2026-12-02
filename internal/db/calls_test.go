package db

import (
	"errors"
	"testing"
	"time"
)

func TestCalls(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	c, err := d.InsertCall(ctx, Call{CallID: "c1", Trunk: "ims", Service: "urn:service:sos", Callback: "+15555550100"})
	if err != nil || c.ID == 0 || c.State != CallRinging || c.Locations != "[]" {
		t.Fatalf("InsertCall = %+v, %v", c, err)
	}

	if err := d.UpdateCallLocations(ctx, c.ID, `[{"method":"Cell"}]`); err != nil {
		t.Fatal(err)
	}

	if _, err := d.InsertCall(ctx, Call{CallID: "c2", Trunk: "ims", Service: "urn:service:sos"}); err != nil {
		t.Fatal(err)
	}

	if err := d.EndCall(ctx, c.ID, CallAbandoned); err != nil {
		t.Fatal(err)
	}

	if err := d.EndCall(ctx, c.ID, CallEnded); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ending an ended call = %v, want ErrNotFound", err)
	}

	got, err := d.GetCall(ctx, c.ID)
	if err != nil || got.State != CallAbandoned || got.EndedAt == nil || got.Locations != `[{"method":"Cell"}]` {
		t.Fatalf("GetCall = %+v, %v", got, err)
	}

	if n, err := d.EndActiveCalls(ctx); err != nil || n != 1 {
		t.Fatalf("EndActiveCalls = %d, %v", n, err)
	}

	list, err := d.ListCalls(ctx, CallFilter{Newest: true})
	if err != nil || len(list) != 2 || list[0].CallID != "c2" || list[0].State != CallEnded {
		t.Fatalf("ListCalls = %+v, %v", list, err)
	}

	if c, err := d.CountCalls(ctx, time.Now().Add(-time.Hour)); err != nil || c != (CallCounts{Received: 2, Abandoned: 1}) {
		t.Fatalf("CountCalls = %+v, %v", c, err)
	}

	ringing, err := d.InsertCall(ctx, Call{CallID: "c3", Trunk: "ims", Service: "urn:service:sos"})
	if err != nil {
		t.Fatal(err)
	}

	if n, err := d.DeleteCalls(ctx, time.Now().Add(time.Hour)); err != nil || n != 2 {
		t.Fatalf("DeleteCalls = %d, %v", n, err)
	}

	if _, err := d.GetCall(ctx, ringing.ID); err != nil {
		t.Fatalf("a ringing call was deleted: %v", err)
	}

	r, err := d.GetCallRetention(ctx)
	if err != nil || r.MaxAgeDays != 31 {
		t.Fatalf("GetCallRetention = %+v, %v", r, err)
	}

	if err := d.UpdateCallRetention(ctx, CallRetention{MaxAgeDays: 90}); err != nil {
		t.Fatal(err)
	}

	if err := d.UpdateCallRetention(ctx, CallRetention{MaxAgeDays: 0}); err == nil {
		t.Fatal("a retention of 0 days was accepted")
	}

	if _, err := d.GetCall(ctx, 99); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetCall unknown = %v", err)
	}
}

func TestAnswerCall(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	c, err := d.InsertCall(ctx, Call{CallID: "c1", Trunk: "ims", Service: "urn:service:sos"})
	if err != nil {
		t.Fatal(err)
	}

	if err := d.AnswerCall(ctx, c.ID, "taker@example.com"); err != nil {
		t.Fatal(err)
	}

	if err := d.AnswerCall(ctx, c.ID, "other@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("answering an answered call = %v, want ErrNotFound", err)
	}

	got, err := d.GetCall(ctx, c.ID)
	if err != nil || got.State != CallAnswered || got.AnsweredBy != "taker@example.com" || got.AnsweredAt == nil {
		t.Fatalf("GetCall = %+v, %v", got, err)
	}

	if n, err := d.DeleteCalls(ctx, time.Now().Add(time.Hour)); err != nil || n != 0 {
		t.Fatalf("DeleteCalls of an answered call = %d, %v", n, err)
	}

	if err := d.EndCall(ctx, c.ID, CallEnded); err != nil {
		t.Fatal(err)
	}

	if got, err := d.GetCall(ctx, c.ID); err != nil || got.State != CallEnded || got.AnsweredBy != "taker@example.com" {
		t.Fatalf("GetCall after the end = %+v, %v", got, err)
	}

	if err := d.AnswerCall(ctx, c.ID, "taker@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("answering an ended call = %v, want ErrNotFound", err)
	}
}
