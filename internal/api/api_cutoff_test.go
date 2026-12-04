package api_test

import (
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/psap/internal/db"
)

func TestCallCutOff(t *testing.T) {
	t.Parallel()

	a := newTestAPI(t)
	ctx := t.Context()

	c, err := a.store.InsertCall(ctx, db.Call{CallID: "c1", Trunk: "ims", Service: "urn:service:sos", Number: "+15555550100"},
		testURN())
	if err != nil {
		t.Fatal(err)
	}

	path := "/api/v1/calls/" + strconv.FormatInt(c.ID, 10) + "/cut-off"

	if code, _, _ := a.do(t, http.MethodPost, path, ""); code != http.StatusConflict {
		t.Fatalf("cut off a ringing call = %d, want %d", code, http.StatusConflict)
	}

	if err := a.store.AnswerCall(ctx, c.ID, testAdmin); err != nil {
		t.Fatal(err)
	}

	if err := a.store.EndCall(ctx, c.ID, db.CallEnded, 0); err != nil {
		t.Fatal(err)
	}

	code, raw, msg := a.do(t, http.MethodPost, path, "")
	if got := decode[api.Call](t, raw); code != http.StatusOK || got.CutOffBy == nil || *got.CutOffBy != testAdmin ||
		got.CutOffAt == nil {
		t.Fatalf("cut off = %d %q %+v", code, msg, got)
	}

	code, raw, _ = a.do(t, http.MethodGet, "/api/v1/queue", "")
	if q := decode[api.Queue](t, raw); code != http.StatusOK || len(q.Abandoned) != 1 || q.Abandoned[0].Kind != "cut_off" {
		t.Fatalf("queue = %d %+v", code, q)
	}

	if code, _, _ := a.do(t, http.MethodPost, "/api/v1/calls/999/cut-off", ""); code != http.StatusNotFound {
		t.Fatalf("cut off an unknown call = %d", code)
	}

	c, _ = a.store.GetCall(ctx, c.ID)

	want := testAdmin + ": Call " + strconv.FormatInt(c.ID, 10) + " in incident " + c.IncidentURN + " marked cut off"
	if got := a.auditEvents(t, "mark_call_cut_off"); !slices.Contains(got, want) {
		t.Fatalf("audit = %q, want %q", got, want)
	}
}

func TestAnswerOutOfOrder(t *testing.T) {
	t.Parallel()

	a := newUninitializedAPI(t, func(cfg *api.Config) { cfg.Voice = &voice{} })
	a.token = initialize(t, a.handler)
	ctx := t.Context()

	older, err := a.store.InsertCall(ctx, db.Call{CallID: "c1", Trunk: "ims", Service: "urn:service:sos", Number: "+15555550100"},
		testURN())
	if err != nil {
		t.Fatal(err)
	}

	time.Sleep(5 * time.Millisecond)

	newer, err := a.store.InsertCall(ctx, db.Call{CallID: "c2", Trunk: "ims", Service: "urn:service:sos", Number: "+15555550101"},
		testURN())
	if err != nil {
		t.Fatal(err)
	}

	answer := func(c db.Call) {
		t.Helper()

		if code, _, msg := a.do(t, http.MethodPost, "/api/v1/calls/"+strconv.FormatInt(c.ID, 10)+"/answer",
			`{"sdp": "v=0"}`); code != http.StatusOK {
			t.Fatalf("answer = %d %q", code, msg)
		}

		if err := a.store.AnswerCall(ctx, c.ID, testAdmin); err != nil {
			t.Fatal(err)
		}
	}

	answer(newer)

	older, _ = a.store.GetCall(ctx, older.ID)

	want := testAdmin + ": Call " + strconv.FormatInt(newer.ID, 10) + " answered while incident " + older.IncidentURN +
		" waited longer"
	if got := a.auditEvents(t, "answer_out_of_order"); len(got) != 1 || got[0] != want {
		t.Fatalf("audit = %q, want %q", got, want)
	}

	answer(older)

	if got := a.auditEvents(t, "answer_out_of_order"); len(got) != 1 {
		t.Fatalf("answering the oldest call was recorded as out of order: %q", got)
	}
}
