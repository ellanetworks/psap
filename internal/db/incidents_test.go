package db

import (
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/ellanetworks/psap/internal/emergency"
)

func urn() string {
	return emergency.NewIncidentURN("psap.test", time.Now())
}

func call(callback string) Call {
	return Call{CallID: "call-" + callback, Trunk: "ims", Service: "urn:service:sos", Number: callback}
}

func TestIncidentPerCall(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	first, err := d.InsertCall(ctx, call("+15555550100"), urn())
	if err != nil {
		t.Fatal(err)
	}

	second, err := d.InsertCall(ctx, call("+15555550100"), urn())
	if err != nil {
		t.Fatal(err)
	}

	if first.IncidentID == second.IncidentID {
		t.Fatal("a second call from the same number joined the open incident")
	}

	i, err := d.GetIncident(ctx, first.IncidentID)
	if err != nil || i.State != IncidentOpen || !emergency.ValidIncidentURN(i.URN) || i.Calls != 1 || !i.Ringing ||
		!i.Live || len(i.Numbers) != 1 || i.Numbers[0] != "+15555550100" {
		t.Fatalf("GetIncident = %+v, %v", i, err)
	}

	if _, err := d.InsertCall(ctx, call("+15555550100")); !errors.Is(err, ErrNoIncidentURN) {
		t.Fatalf("a call without an incident URN = %v, want %v", err, ErrNoIncidentURN)
	}
}

func TestIncidentFromTheNetwork(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()
	network := "urn:emergency:uid:incidentid:56f3a91bc2:bcf.example.org"

	a, err := d.InsertCall(ctx, call("+15555550100"), network, urn())
	if err != nil {
		t.Fatal(err)
	}

	b, err := d.InsertCall(ctx, call("+15555550101"), network, urn())
	if err != nil || b.IncidentID != a.IncidentID {
		t.Fatalf("a call with the same incident URN = %+v, %v, want incident %d", b, err, a.IncidentID)
	}

	if i, _ := d.GetIncident(ctx, a.IncidentID); i.URN != network || len(i.Numbers) != 2 {
		t.Fatalf("incident = %+v", i)
	}

	for _, c := range []int64{a.ID, b.ID} {
		if err := d.EndCall(ctx, c, CallEnded, 0); err != nil {
			t.Fatal(err)
		}
	}

	if err := d.CloseIncident(ctx, a.IncidentID, "taker@example.com", "misdial", ""); err != nil {
		t.Fatal(err)
	}

	c, err := d.InsertCall(ctx, call("+15555550100"), network, urn())
	if err != nil || c.IncidentID != a.IncidentID || !c.Reopened {
		t.Fatalf("a call to a closed incident = %+v, %v, want it reopened", c, err)
	}

	if i, _ := d.GetIncident(ctx, a.IncidentID); i.State != IncidentOpen || i.ClosedAt != nil || i.Calls != 3 {
		t.Fatalf("reopened incident = %+v", i)
	}
}

func TestTextsJoinTheOpenConversation(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	first := insert(t, d, inbound("15550001", "911", "help"))
	second := insert(t, d, inbound("15550001", "911", "please"))
	other := insert(t, d, inbound("15550002", "911", "fire"))

	if second.IncidentID != first.IncidentID || other.IncidentID == first.IncidentID {
		t.Fatalf("incidents = %d, %d, %d", first.IncidentID, second.IncidentID, other.IncidentID)
	}

	answered, err := d.InsertCall(ctx, call("+15550003"), urn())
	if err != nil {
		t.Fatal(err)
	}

	if in := insert(t, d, inbound("15550003", "911", "I cannot talk")); in.IncidentID == answered.IncidentID {
		t.Fatal("a text from a caller joined the incident of their call")
	}

	reply, err := d.InsertText(ctx, Text{
		IncidentID: answered.IncidentID, Direction: DirectionOut, Number: "15550003", EmergencyNumber: "911", SMSC: "smsc",
		Encoding: "gsm7", Body: "can you talk?", Status: TextSending,
	})
	if err != nil || reply.IncidentID != answered.IncidentID {
		t.Fatalf("a text from an incident = %+v, %v", reply, err)
	}

	if in := insert(t, d, inbound("15550003", "911", "no")); in.IncidentID != answered.IncidentID {
		t.Fatalf("the answer is in incident %d, want %d", in.IncidentID, answered.IncidentID)
	}

	if err := d.CloseIncident(ctx, first.IncidentID, "taker@example.com", "misdial", ""); err != nil {
		t.Fatal(err)
	}

	if later := insert(t, d, inbound("15550001", "911", "again")); later.IncidentID == first.IncidentID {
		t.Fatal("a text joined a closed incident")
	}

	if _, err := d.InsertText(ctx, Text{
		IncidentID: first.IncidentID, Direction: DirectionOut, Number: "15550001", EmergencyNumber: "911", SMSC: "smsc",
		Encoding: "gsm7", Body: "x", Status: TextSending,
	}); !errors.Is(err, ErrIncidentClosed) {
		t.Fatalf("a text to a closed incident = %v, want %v", err, ErrIncidentClosed)
	}
}

func TestMergeIncident(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	target, err := d.InsertCall(ctx, call("+15555550100"), urn())
	if err != nil {
		t.Fatal(err)
	}

	source, err := d.InsertCall(ctx, call("+15555550100"), urn())
	if err != nil {
		t.Fatal(err)
	}

	text := insert(t, d, inbound("15555550100", "911", "help"))
	if text.IncidentID == source.IncidentID || text.IncidentID == target.IncidentID {
		t.Fatal("a text joined the incident of a call")
	}

	if _, err := d.MergeIncident(ctx, text.IncidentID, source.IncidentID, "taker@example.com"); err != nil {
		t.Fatal(err)
	}

	if _, err := d.MergeIncident(ctx, source.IncidentID, target.IncidentID, "taker@example.com"); err != nil {
		t.Fatal(err)
	}

	merged, err := d.GetIncident(ctx, source.IncidentID)
	if err != nil || merged.State != IncidentMerged || merged.MergedInto == nil || *merged.MergedInto != target.IncidentID ||
		merged.ClosedBy != "taker@example.com" || merged.Calls != 0 {
		t.Fatalf("merged incident = %+v, %v", merged, err)
	}

	if earlier, _ := d.GetIncident(ctx, text.IncidentID); earlier.MergedInto == nil || *earlier.MergedInto != target.IncidentID {
		t.Fatalf("an incident merged before = %+v, want it to point to %d", earlier, target.IncidentID)
	}

	got, err := d.GetIncident(ctx, target.IncidentID)
	if err != nil || got.Calls != 2 || got.Texts != 1 || len(got.Numbers) != 1 {
		t.Fatalf("target = %+v, %v", got, err)
	}

	targetIncident, _ := d.GetIncident(ctx, target.IncidentID)

	if moved, _ := d.GetCall(ctx, source.ID); moved.IncidentID != target.IncidentID || moved.IncidentURN != targetIncident.URN {
		t.Fatalf("the call stayed in incident %d %s", moved.IncidentID, moved.IncidentURN)
	}

	if merged.MergedURN != targetIncident.URN {
		t.Fatalf("merged into %q, want %q", merged.MergedURN, targetIncident.URN)
	}

	if byURN, err := d.GetIncidentByURN(ctx, strings.ToUpper(merged.URN)); err != nil || byURN.ID != source.IncidentID {
		t.Fatalf("GetIncidentByURN = %+v, %v", byURN, err)
	}

	if _, err := d.GetIncidentByURN(ctx, "urn:emergency:uid:incidentid:0000000000:x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown URN = %v", err)
	}

	if _, err := d.MergeIncident(ctx, target.IncidentID, target.IncidentID, "x"); !errors.Is(err, ErrSameIncident) {
		t.Fatalf("merging into itself = %v", err)
	}

	if _, err := d.MergeIncident(ctx, target.IncidentID, source.IncidentID, "x"); !errors.Is(err, ErrIncidentClosed) {
		t.Fatalf("merging into a merged incident = %v", err)
	}

	sourceURN := merged.URN

	c, err := d.InsertCall(ctx, call("+15555550101"), sourceURN, urn())
	if err != nil || c.IncidentID != target.IncidentID {
		t.Fatalf("a call with the URN of a merged incident = %+v, %v, want incident %d", c, err, target.IncidentID)
	}
}

func TestCloseIncident(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	c, err := d.InsertCall(ctx, call("+15555550100"), urn())
	if err != nil {
		t.Fatal(err)
	}

	if err := d.CloseIncident(ctx, c.IncidentID, "taker@example.com", "misdial", ""); !errors.Is(err, ErrIncidentLive) {
		t.Fatalf("closing with a ringing call = %v, want %v", err, ErrIncidentLive)
	}

	if err := d.EndCall(ctx, c.ID, CallAbandoned, 0); err != nil {
		t.Fatal(err)
	}

	if err := d.CloseIncident(ctx, c.IncidentID, "taker@example.com", "misdial", ""); err != nil {
		t.Fatal(err)
	}

	if err := d.CloseIncident(ctx, c.IncidentID, "taker@example.com", "misdial", ""); !errors.Is(err, ErrIncidentClosed) {
		t.Fatalf("closing twice = %v", err)
	}

	if _, err := d.InsertCall(ctx, Call{
		IncidentID: c.IncidentID, CallID: "out", Direction: DirectionOut, Trunk: "ims", Number: "+15555550100",
		PlacedBy: "taker@example.com",
	}); !errors.Is(err, ErrIncidentClosed) {
		t.Fatalf("a callback from a closed incident = %v", err)
	}

	if err := d.CloseIncident(ctx, 99, "x", "misdial", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("closing an unknown incident = %v", err)
	}

	if err := d.ReopenIncident(ctx, c.IncidentID, "a@example.com"); err != nil {
		t.Fatal(err)
	}

	if i, _ := d.GetIncident(ctx, c.IncidentID); i.State != IncidentOpen || i.ClosedAt != nil || i.ClosedBy != "" {
		t.Fatalf("reopened incident = %+v", i)
	}

	if err := d.ReopenIncident(ctx, c.IncidentID, "a@example.com"); !errors.Is(err, ErrIncidentOpen) {
		t.Fatalf("reopening an open incident = %v", err)
	}

	other, err := d.InsertCall(ctx, call("+15555550101"), urn())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := d.MergeIncident(ctx, other.IncidentID, c.IncidentID, "taker@example.com"); err != nil {
		t.Fatal(err)
	}

	if err := d.ReopenIncident(ctx, other.IncidentID, "a@example.com"); !errors.Is(err, ErrIncidentMerged) {
		t.Fatalf("reopening a merged incident = %v", err)
	}

	if err := d.ReopenIncident(ctx, 99, "a@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("reopening an unknown incident = %v", err)
	}
}

func TestListIncidents(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	a, err := d.InsertCall(ctx, Call{CallID: "sip-call-a", Trunk: "ims", Service: "urn:service:sos", Number: "+15555550100"},
		urn())
	if err != nil {
		t.Fatal(err)
	}

	b := insert(t, d, inbound("15550002", "911", "fire"))

	if err := d.EndCall(ctx, a.ID, CallAbandoned, 0); err != nil {
		t.Fatal(err)
	}

	if err := d.CloseIncident(ctx, a.IncidentID, "taker@example.com", "misdial", ""); err != nil {
		t.Fatal(err)
	}

	ia, _ := d.GetIncident(ctx, a.IncidentID)

	for name, tc := range map[string]struct {
		f    IncidentFilter
		want []int64
	}{
		"all newest first": {IncidentFilter{Newest: true}, []int64{b.IncidentID, a.IncidentID}},
		"open":             {IncidentFilter{State: IncidentOpen}, []int64{b.IncidentID}},
		"closed":           {IncidentFilter{State: IncidentClosed}, []int64{a.IncidentID}},
		"merged":           {IncidentFilter{State: IncidentMerged}, []int64{}},
		"number":           {IncidentFilter{Number: "+15550002"}, []int64{b.IncidentID}},
		"partial number":   {IncidentFilter{Query: "5555550"}, []int64{a.IncidentID}},
		"urn":              {IncidentFilter{Query: ia.URN[len(emergency.IncidentPrefix):][:12]}, []int64{a.IncidentID}},
		"call ID":          {IncidentFilter{Query: "sip-call-a"}, []int64{a.IncidentID}},
		"nothing":          {IncidentFilter{Query: "nothing"}, []int64{}},
	} {
		list, err := d.ListIncidents(ctx, tc.f)
		if err != nil {
			t.Fatal(err)
		}

		got := []int64{}
		for _, i := range list {
			got = append(got, i.ID)
		}

		if len(got) != len(tc.want) || (len(got) > 0 && got[0] != tc.want[0]) || (len(got) > 1 && got[1] != tc.want[1]) {
			t.Errorf("%s: incidents = %v, want %v", name, got, tc.want)
		}
	}

	if c, err := d.CountIncidents(ctx); err != nil || c != (IncidentCounts{Open: 1}) {
		t.Fatalf("CountIncidents = %+v, %v", c, err)
	}
}

func TestDeleteIncidents(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	closed, err := d.InsertCall(ctx, call("+15555550100"), urn())
	if err != nil {
		t.Fatal(err)
	}

	if err := d.EndCall(ctx, closed.ID, CallEnded, 0); err != nil {
		t.Fatal(err)
	}

	if err := d.CloseIncident(ctx, closed.IncidentID, "taker@example.com", "misdial", ""); err != nil {
		t.Fatal(err)
	}

	open := insert(t, d, inbound("15550002", "911", "fire"))

	live, err := d.InsertCall(ctx, call("+15555550101"), urn())
	if err != nil {
		t.Fatal(err)
	}

	if n, err := d.DeleteIncidents(ctx, time.Now().Add(-time.Hour)); err != nil || n != 0 {
		t.Fatalf("DeleteIncidents closed before an hour ago = %d, %v", n, err)
	}

	if n, err := d.DeleteIncidents(ctx, time.Now().Add(time.Hour)); err != nil || n != 1 {
		t.Fatalf("DeleteIncidents closed before now = %d, %v", n, err)
	}

	if _, err := d.GetCall(ctx, closed.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the call of a deleted incident = %v", err)
	}

	if _, err := d.GetText(ctx, open.ID); err != nil {
		t.Fatalf("the text of an open incident was deleted: %v", err)
	}

	if n, err := d.DeleteIncidents(ctx, time.Time{}); err != nil || n != 1 {
		t.Fatalf("DeleteIncidents all = %d, %v", n, err)
	}

	if _, err := d.GetCall(ctx, live.ID); err != nil {
		t.Fatalf("a ringing call was deleted: %v", err)
	}
}

func TestCreateIncident(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	i, err := d.CreateIncident(ctx, urn(), "+15550888")
	if err != nil || i.State != IncidentOpen || len(i.Numbers) != 1 || i.Numbers[0] != "+15550888" || i.Calls != 0 {
		t.Fatalf("CreateIncident = %+v, %v", i, err)
	}

	if _, err := d.CreateIncident(ctx, i.URN, ""); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("an incident with a used URN = %v", err)
	}

	if in := insert(t, d, inbound("15550888", "911", "who is this?")); in.IncidentID == i.ID {
		t.Fatal("a text joined an incident with no text from its number")
	}

	if trunk, err := d.GetIncidentTrunk(ctx, i.ID); err != nil || trunk != (IncidentTrunk{}) {
		t.Fatalf("the trunk of an incident without a call and no trunk = %+v, %v", trunk, err)
	}

	if _, err := d.CreateSIPTrunk(ctx, SIPTrunk{
		Name: "ims", Enabled: true, InboundCIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}, SMSC: "smsc",
		CallbackNumber: "+16135550911",
	}); err != nil {
		t.Fatal(err)
	}

	if trunk, err := d.GetIncidentTrunk(ctx, i.ID); err != nil || trunk.Name != "ims" || trunk.CallbackNumber != "+16135550911" {
		t.Fatalf("the only trunk = %+v, %v", trunk, err)
	}
}

func TestMergedIncidentsLiveAsLongAsTheirTarget(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	target, err := d.InsertCall(ctx, call("+15555550100"), urn())
	if err != nil {
		t.Fatal(err)
	}

	source, err := d.InsertCall(ctx, call("+15555550101"), urn())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := d.MergeIncident(ctx, source.IncidentID, target.IncidentID, "taker@example.com"); err != nil {
		t.Fatal(err)
	}

	if n, err := d.DeleteIncidents(ctx, time.Now().Add(time.Hour)); err != nil || n != 0 {
		t.Fatalf("retention deleted %d incidents, %v, want none while the target is open", n, err)
	}

	if err := d.EndCall(ctx, target.ID, CallEnded, 0); err != nil {
		t.Fatal(err)
	}

	if err := d.EndCall(ctx, source.ID, CallEnded, 0); err != nil {
		t.Fatal(err)
	}

	if err := d.CloseIncident(ctx, target.IncidentID, "taker@example.com", "misdial", ""); err != nil {
		t.Fatal(err)
	}

	if _, err := d.DeleteIncidents(ctx, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	if _, err := d.GetIncident(ctx, source.IncidentID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the merged incident after its target was deleted = %v, want %v", err, ErrNotFound)
	}
}

func TestMergeIncidentKeepsTheOlder(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	older, err := d.InsertCall(ctx, call("+15555550100"), urn())
	if err != nil {
		t.Fatal(err)
	}

	newer, err := d.InsertCall(ctx, call("+15555550101"), urn())
	if err != nil {
		t.Fatal(err)
	}

	kept, err := d.MergeIncident(ctx, older.IncidentID, newer.IncidentID, "taker@example.com")
	if err != nil || kept != older.IncidentID {
		t.Fatalf("MergeIncident = %d, %v, want %d", kept, err, older.IncidentID)
	}

	if i, _ := d.GetIncident(ctx, older.IncidentID); i.State != IncidentOpen || i.Calls != 2 {
		t.Fatalf("older incident = %+v, want it open with both calls", i)
	}

	if i, _ := d.GetIncident(ctx, newer.IncidentID); i.State != IncidentMerged || i.MergedInto == nil ||
		*i.MergedInto != older.IncidentID {
		t.Fatalf("newer incident = %+v, want it merged into %d", i, older.IncidentID)
	}
}
