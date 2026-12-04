package db

import (
	"errors"
	"testing"
	"time"
)

func queueKinds(t *testing.T, d *DB) map[string]int64 {
	t.Helper()

	items, err := d.ListQueue(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	kinds := map[string]int64{}
	for _, it := range items {
		kinds[it.Kind+" "+it.Number] = it.IncidentID
	}

	return kinds
}

func TestQueueCalls(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	ringing, err := d.InsertCall(ctx, call("+15555550100"), urn())
	if err != nil {
		t.Fatal(err)
	}

	answered, err := d.InsertCall(ctx, call("+15555550101"), urn())
	if err != nil {
		t.Fatal(err)
	}

	if err := d.AnswerCall(ctx, answered.ID, "taker@example.com"); err != nil {
		t.Fatal(err)
	}

	abandoned, err := d.InsertCall(ctx, call("+15555550102"), urn())
	if err != nil {
		t.Fatal(err)
	}

	if err := d.EndCall(ctx, abandoned.ID, CallAbandoned, 0); err != nil {
		t.Fatal(err)
	}

	got := queueKinds(t, d)
	if len(got) != 2 || got["call +15555550100"] != ringing.IncidentID || got["abandoned +15555550102"] != abandoned.IncidentID {
		t.Fatalf("queue = %v", got)
	}

	if _, err := d.InsertCall(ctx, Call{
		Direction: DirectionOut, IncidentID: abandoned.IncidentID, CallID: "back",
		Trunk: "ims", Number: "+15555550102", PlacedBy: "taker@example.com", CallbackOf: &abandoned.ID,
	}); err != nil {
		t.Fatal(err)
	}

	if err := d.EndCall(ctx, ringing.ID, CallAbandoned, 0); err != nil {
		t.Fatal(err)
	}

	if err := d.CloseIncident(ctx, ringing.IncidentID, "taker@example.com", "misdial", ""); err != nil {
		t.Fatal(err)
	}

	if got := queueKinds(t, d); len(got) != 0 {
		t.Fatalf("queue after a callback and a close = %v", got)
	}
}

func TestQueueTexts(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	first := insert(t, d, inbound("15555550100", "911", "help"))
	insert(t, d, inbound("15555550100", "911", "please"))

	items, err := d.ListQueue(ctx)
	if err != nil || len(items) != 1 || items[0].Kind != QueueText || items[0].TextID == nil ||
		*items[0].TextID != first.ID || items[0].Text != "help" || items[0].Service != "911" {
		t.Fatalf("queue = %+v, %v", items, err)
	}

	reply := outbound("On our way", 0)
	reply.IncidentID = first.IncidentID
	reply.Number = "15555550100"

	if _, err := d.InsertText(ctx, reply); err != nil {
		t.Fatal(err)
	}

	if got := queueKinds(t, d); len(got) != 0 {
		t.Fatalf("queue after a reply = %v", got)
	}
}

func TestQueueOrder(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	text := insert(t, d, inbound("15555550100", "911", "help"))

	time.Sleep(5 * time.Millisecond)

	c, err := d.InsertCall(ctx, call("+15555550101"), urn())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := d.MergeIncident(ctx, text.IncidentID, c.IncidentID, "taker@example.com"); err != nil {
		t.Fatal(err)
	}

	items, err := d.ListQueue(ctx)
	if err != nil || len(items) != 2 || items[0].Kind != QueueText || items[1].Kind != QueueCall ||
		items[0].IncidentID != text.IncidentID || items[1].IncidentID != text.IncidentID {
		t.Fatalf("queue = %+v, %v", items, err)
	}

	if err := d.AnswerCall(ctx, c.ID, "taker@example.com"); err != nil {
		t.Fatal(err)
	}

	if got := queueKinds(t, d); len(got) != 0 {
		t.Fatalf("queue after the call is answered = %v", got)
	}
}

func TestQueueSettings(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	if s, err := d.GetQueueSettings(ctx); err != nil || s.WarningAfterSeconds != 15 {
		t.Fatalf("default = %+v, %v", s, err)
	}

	if err := d.UpdateQueueSettings(ctx, QueueSettings{WarningAfterSeconds: 30}); err != nil {
		t.Fatal(err)
	}

	if s, _ := d.GetQueueSettings(ctx); s.WarningAfterSeconds != 30 {
		t.Fatalf("updated = %+v", s)
	}

	if err := d.UpdateQueueSettings(ctx, QueueSettings{WarningAfterSeconds: 4}); err == nil {
		t.Fatal("4 seconds was accepted")
	}
}

func TestUserAvailability(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	id, err := d.CreateUser(ctx, NewUser{Email: "taker@example.com", Role: RoleCallTaker}, 10)
	if err != nil {
		t.Fatal(err)
	}

	if u, _ := d.GetUserByID(ctx, id); !u.Available {
		t.Fatal("a new user is not available")
	}

	if err := d.UpdateUserAvailability(ctx, id, false); err != nil {
		t.Fatal(err)
	}

	if users, err := d.ListAllUsers(ctx); err != nil || len(users) != 1 || users[0].Available {
		t.Fatalf("users = %+v, %v", users, err)
	}

	if err := d.UpdateUserAvailability(ctx, 99, false); err == nil {
		t.Fatal("an unknown user was updated")
	}
}

func TestQueueFailedReply(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	first := insert(t, d, inbound("15555550100", "911", "help"))

	reply := outbound("On our way", 0)
	reply.IncidentID = first.IncidentID
	reply.Number = "15555550100"
	reply.Status = TextFailed

	if _, err := d.InsertText(ctx, reply); err != nil {
		t.Fatal(err)
	}

	if got := queueKinds(t, d); got["text 15555550100"] != first.IncidentID {
		t.Fatalf("queue after a failed reply = %v, want the text still waiting", got)
	}
}

func TestQueueAbandonedPerCaller(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	first, err := d.InsertCall(ctx, call("+15555550100"), urn())
	if err != nil {
		t.Fatal(err)
	}

	second, err := d.InsertCall(ctx, call("+15555550101"), urn())
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range []Call{first, second} {
		if err := d.EndCall(ctx, c.ID, CallAbandoned, 0); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := d.MergeIncident(ctx, first.IncidentID, second.IncidentID, "taker@example.com"); err != nil {
		t.Fatal(err)
	}

	if got := queueKinds(t, d); len(got) != 2 {
		t.Fatalf("queue = %v, want both callers", got)
	}

	reply := outbound("Are you safe?", 0)
	reply.IncidentID = first.IncidentID
	reply.Number = "15555550101"

	if _, err := d.InsertText(ctx, reply); err != nil {
		t.Fatal(err)
	}

	if got := queueKinds(t, d); len(got) != 1 || got["abandoned +15555550100"] != first.IncidentID {
		t.Fatalf("queue after texting one caller = %v, want only the other", got)
	}
}

func TestQueueCutOff(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	c, err := d.InsertCall(ctx, call("+15555550100"), urn())
	if err != nil {
		t.Fatal(err)
	}

	if err := d.MarkCallCutOff(ctx, c.ID, "taker@example.com"); !errors.Is(err, ErrNotCutOff) {
		t.Fatalf("cutting off a ringing call = %v", err)
	}

	if err := d.AnswerCall(ctx, c.ID, "taker@example.com"); err != nil {
		t.Fatal(err)
	}

	if err := d.EndCall(ctx, c.ID, CallEnded, 0); err != nil {
		t.Fatal(err)
	}

	if got := queueKinds(t, d); len(got) != 0 {
		t.Fatalf("queue after a call that ended = %v", got)
	}

	if err := d.MarkCallCutOff(ctx, c.ID, "taker@example.com"); err != nil {
		t.Fatal(err)
	}

	if got, _ := d.GetCall(ctx, c.ID); got.CutOffBy != "taker@example.com" || got.CutOffAt == nil {
		t.Fatalf("call = %+v", got)
	}

	if got := queueKinds(t, d); len(got) != 1 || got["cut_off +15555550100"] != c.IncidentID {
		t.Fatalf("queue after a cut-off call = %v", got)
	}

	if _, err := d.InsertCall(ctx, Call{
		Direction: DirectionOut, IncidentID: c.IncidentID, CallID: "back",
		Trunk: "ims", Number: "+15555550100", PlacedBy: "taker@example.com", CallbackOf: &c.ID,
	}); err != nil {
		t.Fatal(err)
	}

	if got := queueKinds(t, d); len(got) != 0 {
		t.Fatalf("queue after a callback = %v", got)
	}

	if err := d.MarkCallCutOff(ctx, 999, "taker@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cutting off an unknown call = %v", err)
	}
}
