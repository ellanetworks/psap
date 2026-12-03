package api_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/texts"
)

func queueAPI(t *testing.T) (*testAPI, *texts.Service) {
	t.Helper()

	var svc *texts.Service

	a := newUninitializedAPI(t, func(c *api.Config) {
		svc = texts.New(texts.Config{ElementID: "psap.test", Store: c.Auth.(*db.DB), Sender: okSender{}})
		c.Messaging = svc
	})
	a.token = initialize(t, a.handler)

	return a, svc
}

func (a *testAPI) takerLogin(t *testing.T) string {
	t.Helper()

	a.createUser(t, "taker@example.com", db.RoleCallTaker)
	token, _ := a.login(t, "taker@example.com", testPassword)

	return token
}

func (a *testAPI) queue(t *testing.T, token string) api.Queue {
	t.Helper()

	code, result, msg := a.doAs(t, token, http.MethodGet, "/api/v1/queue", "")
	if code != http.StatusOK {
		t.Fatalf("GET /api/v1/queue = %d %q", code, msg)
	}

	return decode[api.Queue](t, result)
}

func TestQueue(t *testing.T) {
	t.Parallel()

	a, svc := queueAPI(t)
	taker := a.takerLogin(t)

	q := a.queue(t, taker)
	if len(q.Items) != 0 || len(q.Abandoned) != 0 || q.Available != 1 || q.WarningAfterSeconds != 15 || q.Now == "" {
		t.Fatalf("empty queue = %+v", q)
	}

	c, err := a.store.InsertCall(t.Context(), db.Call{
		CallID: "sip-1", Trunk: "ims", Service: "urn:service:sos",
		Number: "+15555550100",
	}, testURN())
	if err != nil {
		t.Fatal(err)
	}

	q = a.queue(t, taker)
	if len(q.Items) != 1 || q.Items[0].Kind != "call" || q.Items[0].CallID == nil || *q.Items[0].CallID != c.ID ||
		q.Items[0].Number != "+15555550100" || q.Items[0].IncidentID == "" {
		t.Fatalf("queue with a ringing call = %+v", q)
	}

	done := make(chan api.Queue)

	go func() {
		_, result, _ := a.doAs(t, taker, http.MethodGet,
			"/api/v1/queue?wait=10&version="+strconv.FormatUint(q.Version, 10), "")

		var v api.Queue

		_ = json.Unmarshal(result, &v)
		done <- v
	}()

	time.Sleep(50 * time.Millisecond)
	receive(svc, "15555550101", "911", "help")

	select {
	case got := <-done:
		if got.Version == q.Version || len(got.Items) != 2 || got.Items[1].Kind != "text" || got.Items[1].Text != "help" {
			t.Fatalf("queue after a text = %+v", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the queue did not return when a text arrived")
	}

	for _, query := range []string{"?version=x", "?wait=31", "?wait=-1"} {
		if code, _, _ := a.doAs(t, taker, http.MethodGet, "/api/v1/queue"+query, ""); code != http.StatusBadRequest {
			t.Errorf("GET /api/v1/queue%s = %d, want 400", query, code)
		}
	}
}

func TestAvailability(t *testing.T) {
	t.Parallel()

	a, _ := queueAPI(t)
	taker := a.takerLogin(t)

	if q := a.queue(t, taker); q.Available != 1 {
		t.Fatalf("available = %d, want 1", q.Available)
	}

	code, result, msg := a.doAs(t, taker, http.MethodPut, "/api/v1/users/me/availability", `{"available": false}`)
	if u := decode[api.User](t, result); code != http.StatusOK || u.Available {
		t.Fatalf("PUT my availability = %d %+v %q", code, u, msg)
	}

	if q := a.queue(t, taker); q.Available != 0 {
		t.Fatalf("available = %d, want 0", q.Available)
	}

	code, result, _ = a.do(t, http.MethodGet, "/api/v1/call-takers", "")
	list := decode[api.ListCallTakersResponse](t, result)

	if code != http.StatusOK || len(list.Items) != 2 {
		t.Fatalf("call takers = %d %+v", code, list)
	}

	for _, ct := range list.Items {
		switch ct.Email {
		case "taker@example.com":
			if !ct.Online || ct.Available || ct.Call != nil {
				t.Errorf("taker = %+v", ct)
			}
		case testAdmin:
			if ct.Online || !ct.Available {
				t.Errorf("admin = %+v", ct)
			}
		}
	}

	if code, _, msg := a.do(t, http.MethodPut, "/api/v1/users/taker@example.com/availability",
		`{"available": true}`); code != http.StatusOK {
		t.Fatalf("PUT a user's availability = %d %q", code, msg)
	}

	if q := a.queue(t, taker); q.Available != 1 {
		t.Fatalf("available after an admin set it = %d, want 1", q.Available)
	}

	if got := a.auditEvents(t, "update_availability"); len(got) != 2 {
		t.Fatalf("audit events = %v", got)
	}

	for _, body := range []string{`{}`, `{"available": null}`, `{"available": "yes"}`} {
		if code, _, _ := a.doAs(t, taker, http.MethodPut, "/api/v1/users/me/availability", body); code != http.StatusBadRequest {
			t.Errorf("PUT %s = %d, want 400", body, code)
		}
	}

	if code, _, _ := a.do(t, http.MethodPut, "/api/v1/users/nobody@example.com/availability",
		`{"available": true}`); code != http.StatusNotFound {
		t.Errorf("an unknown user = %d, want 404", code)
	}
}

func TestQueueSettings(t *testing.T) {
	t.Parallel()

	a, _ := queueAPI(t)

	for _, body := range []string{`{"warning_after_seconds": 4}`, `{"warning_after_seconds": 301}`, `{}`} {
		if code, _, _ := a.do(t, http.MethodPut, "/api/v1/queue/settings", body); code != http.StatusBadRequest {
			t.Errorf("PUT %s = %d, want 400", body, code)
		}
	}

	if code, _, msg := a.do(t, http.MethodPut, "/api/v1/queue/settings", `{"warning_after_seconds": 30}`); code != http.StatusOK {
		t.Fatalf("PUT settings = %d %q", code, msg)
	}

	code, result, _ := a.do(t, http.MethodGet, "/api/v1/queue/settings", "")
	if s := decode[api.QueueSettings](t, result); code != http.StatusOK || s.WarningAfterSeconds != 30 {
		t.Fatalf("GET settings = %d %+v", code, s)
	}

	if q := a.queue(t, a.token); q.WarningAfterSeconds != 30 {
		t.Fatalf("queue warning = %d, want 30", q.WarningAfterSeconds)
	}

	if got := a.auditEvents(t, "update_queue_settings"); len(got) != 1 {
		t.Fatalf("audit events = %v", got)
	}
}
