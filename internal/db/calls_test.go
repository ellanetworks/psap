package db

import (
	"errors"
	"strconv"
	"testing"
	"time"
)

func TestCalls(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	c, err := d.InsertCall(ctx, Call{CallID: "c1", Trunk: "ims", Service: "urn:service:sos", Number: "+15555550100"}, urn())
	if err != nil || c.ID == 0 || c.IncidentID == 0 || c.State != CallRinging || c.Locations != "[]" {
		t.Fatalf("InsertCall = %+v, %v", c, err)
	}

	if err := d.UpdateCallLocations(ctx, c.ID, `[{"method":"Cell"}]`); err != nil {
		t.Fatal(err)
	}

	if _, err := d.InsertCall(ctx, Call{CallID: "c2", Trunk: "ims", Service: "urn:service:sos"}, urn()); err != nil {
		t.Fatal(err)
	}

	if err := d.EndCall(ctx, c.ID, CallAbandoned, 0); err != nil {
		t.Fatal(err)
	}

	if err := d.EndCall(ctx, c.ID, CallEnded, 0); !errors.Is(err, ErrNotFound) {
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
	if err != nil || len(list) != 2 || list[0].CallID != "c2" || list[0].State != CallAbandoned {
		t.Fatalf("ListCalls = %+v, %v", list, err)
	}

	if c, err := d.CountCalls(ctx, time.Now().Add(-time.Hour), time.Now()); err != nil || c != (CallCounts{Received: 2, Abandoned: 2}) {
		t.Fatalf("CountCalls = %+v, %v", c, err)
	}

	if _, err := d.GetCall(ctx, 99); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetCall unknown = %v", err)
	}
}

func TestAnswerCall(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	c, err := d.InsertCall(ctx, Call{CallID: "c1", Trunk: "ims", Service: "urn:service:sos"}, urn())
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

	if err := d.EndCall(ctx, c.ID, CallEnded, 0); err != nil {
		t.Fatal(err)
	}

	if got, err := d.GetCall(ctx, c.ID); err != nil || got.State != CallEnded || got.AnsweredBy != "taker@example.com" {
		t.Fatalf("GetCall after the end = %+v, %v", got, err)
	}

	if err := d.AnswerCall(ctx, c.ID, "taker@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("answering an ended call = %v, want ErrNotFound", err)
	}
}

func TestCallback(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	in, err := d.InsertCall(ctx, Call{CallID: "c1", Trunk: "ims", Service: "urn:service:sos", Number: "+15555550100"}, urn())
	if err != nil {
		t.Fatal(err)
	}

	if err := d.EndCall(ctx, in.ID, CallAbandoned, 0); err != nil {
		t.Fatal(err)
	}

	out, err := d.InsertCall(ctx, Call{
		CallID: "c2", Direction: DirectionOut, IncidentID: in.IncidentID, CallbackOf: &in.ID, Trunk: "ims",
		Number: "+15555550100", PlacedBy: "taker@example.com",
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := d.GetCall(ctx, out.ID)
	if err != nil || got.State != CallCalling || got.Direction != DirectionOut || got.IncidentID != in.IncidentID ||
		got.CallbackOf == nil || *got.CallbackOf != in.ID ||
		got.PlacedBy != "taker@example.com" || !got.Live() {
		t.Fatalf("callback = %+v, %v", got, err)
	}

	if err := d.AnswerCall(ctx, out.ID, "taker@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("answering a callback as a ringing call = %v", err)
	}

	if err := d.ConnectCall(ctx, out.ID); err != nil {
		t.Fatal(err)
	}

	if err := d.ConnectCall(ctx, out.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("connecting a connected callback = %v", err)
	}

	if got, _ := d.GetCall(ctx, out.ID); got.State != CallAnswered || got.AnsweredBy != "taker@example.com" || got.AnsweredAt == nil {
		t.Fatalf("connected callback = %+v", got)
	}

	if counts, err := d.CountCalls(ctx, time.Time{}, time.Now()); err != nil || counts.Received != 1 || counts.Abandoned != 1 {
		t.Fatalf("counts = %+v, %v", counts, err)
	}

	busy, err := d.InsertCall(ctx, Call{
		CallID: "c3", Direction: DirectionOut, IncidentID: in.IncidentID, Trunk: "ims",
		Number: "+15555550100", PlacedBy: "taker@example.com",
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := d.EndCall(ctx, busy.ID, CallUnanswered, 486); err != nil {
		t.Fatal(err)
	}

	if got, _ := d.GetCall(ctx, busy.ID); got.State != CallUnanswered || got.EndCode != 486 || got.EndedAt == nil {
		t.Fatalf("unanswered callback = %+v", got)
	}

	pending, err := d.InsertCall(ctx, Call{
		CallID: "c4", Direction: DirectionOut, IncidentID: in.IncidentID, Trunk: "ims", Number: "+15555550100",
		PlacedBy: "taker@example.com",
	})
	if err != nil {
		t.Fatal(err)
	}

	if n, err := d.EndActiveCalls(ctx); err != nil || n != 2 {
		t.Fatalf("EndActiveCalls = %d, %v", n, err)
	}

	if got, _ := d.GetCall(ctx, pending.ID); got.State != CallFailed {
		t.Fatalf("a callback still calling at shutdown = %+v", got)
	}

	if got, _ := d.GetCall(ctx, out.ID); got.State != CallEnded {
		t.Fatalf("a connected callback at shutdown = %+v", got)
	}

	if _, err := d.InsertCall(ctx, Call{CallID: "c5", Direction: DirectionOut, IncidentID: in.IncidentID, Trunk: "ims"}); err == nil {
		t.Fatal("a callback without a call taker was stored")
	}
}

func TestCountAnswerTimes(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()
	now := time.Now()

	for i, answerAfter := range []time.Duration{5 * time.Second, 15 * time.Second, 18 * time.Second, 40 * time.Second, -1} {
		c, err := d.InsertCall(ctx, call("+1555555010"+strconv.Itoa(i)), urn())
		if err != nil {
			t.Fatal(err)
		}

		if answerAfter < 0 {
			if err := d.EndCall(ctx, c.ID, CallAbandoned, 0); err != nil {
				t.Fatal(err)
			}

			continue
		}

		if err := d.AnswerCall(ctx, c.ID, "taker@example.com"); err != nil {
			t.Fatal(err)
		}

		if _, err := d.writer.ExecContext(ctx, `UPDATE calls SET answered_at = created_at + ? WHERE id = ?`,
			answerAfter.Milliseconds(), c.ID); err != nil {
			t.Fatal(err)
		}
	}

	got, err := d.CountCalls(ctx, now.Add(-time.Minute), now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	if want := (CallCounts{Received: 5, InProgress: 4, Answered: 4, Within15s: 2, Within20s: 3, Abandoned: 1}); got != want {
		t.Fatalf("CountCalls = %+v, want %+v", got, want)
	}

	if got, _ := d.CountCalls(ctx, now.Add(time.Minute), now.Add(2*time.Minute)); got != (CallCounts{InProgress: 4}) {
		t.Fatalf("CountCalls after the calls = %+v", got)
	}
}
