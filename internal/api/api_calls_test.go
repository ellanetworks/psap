package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/psap/internal/calls"
	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/media"
	"github.com/ellanetworks/psap/internal/sipua"
)

type voice struct {
	err    error
	by     string
	offer  string
	hungUp int64
}

func (v *voice) Answer(_ context.Context, id int64, by, offer string) (string, error) {
	if v.err != nil {
		return "", v.err
	}

	v.by, v.offer = by, offer

	return "v=0 answer for " + offer, nil
}

func (v *voice) Callback(_ context.Context, id int64, by, offer string) (int64, string, error) {
	if v.err != nil {
		return 0, "", v.err
	}

	v.by, v.offer = by, offer

	return id + 100, "v=0 callback answer for " + offer, nil
}

func (v *voice) HangUp(_ context.Context, id int64, by string) error {
	if v.err != nil {
		return v.err
	}

	v.by, v.hungUp = by, id

	return nil
}

func TestAnswerAndHangUp(t *testing.T) {
	t.Parallel()

	store := openStore(t)
	v := &voice{}
	cfg := testConfig(t, store)
	cfg.Voice = v
	h := newHandler(t, cfg)

	c, err := store.InsertCall(t.Context(), db.Call{CallID: "c1", Trunk: "ims", Service: "urn:service:sos"})
	if err != nil {
		t.Fatal(err)
	}

	rec := serve(h, request(http.MethodPost, "/api/v1/calls/1/answer", `{"sdp": "v=0 offer"}`))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"sdp":"v=0 answer for v=0 offer"`) ||
		v.by != "admin@example.com" {
		t.Fatalf("answer = %d %s, by %q", rec.Code, rec.Body.String(), v.by)
	}

	if rec := serve(h, request(http.MethodPost, "/api/v1/calls/1/hangup", "")); rec.Code != http.StatusNoContent ||
		v.hungUp != c.ID {
		t.Fatalf("hang up = %d %s", rec.Code, rec.Body.String())
	}

	if err := store.AnswerCall(t.Context(), c.ID, "admin@example.com"); err != nil {
		t.Fatal(err)
	}

	rec = serve(h, request(http.MethodGet, "/api/v1/calls/1", ""))
	if !strings.Contains(rec.Body.String(), `"state":"answered"`) ||
		!strings.Contains(rec.Body.String(), `"answered_by":"admin@example.com"`) {
		t.Fatalf("answered call = %s", rec.Body.String())
	}

	for _, tc := range []struct {
		path, body string
		err        error
		want       int
	}{
		{"/api/v1/calls/1/answer", `{"sdp": ""}`, nil, http.StatusBadRequest},
		{"/api/v1/calls/1/answer", `{}`, nil, http.StatusBadRequest},
		{"/api/v1/calls/99/answer", `{"sdp": "v=0"}`, nil, http.StatusNotFound},
		{"/api/v1/calls/99/hangup", "", nil, http.StatusNotFound},
		{"/api/v1/calls/1/answer", `{"sdp": "v=0"}`, calls.ErrAnswered, http.StatusConflict},
		{"/api/v1/calls/1/answer", `{"sdp": "v=0"}`, calls.ErrNotActive, http.StatusConflict},
		{"/api/v1/calls/1/answer", `{"sdp": "v=0"}`, calls.ErrNoVoice, http.StatusConflict},
		{"/api/v1/calls/1/answer", `{"sdp": "v=0"}`, media.ErrBrowserOffer, http.StatusBadRequest},
		{"/api/v1/calls/1/answer", `{"sdp": "v=0"}`, errors.New("boom"), http.StatusInternalServerError},
		{"/api/v1/calls/1/hangup", "", calls.ErrNotAnswered, http.StatusConflict},
	} {
		v.err = tc.err

		if rec := serve(h, request(http.MethodPost, tc.path, tc.body)); rec.Code != tc.want {
			t.Errorf("POST %s %s with %v = %d, want %d", tc.path, tc.body, tc.err, rec.Code, tc.want)
		}
	}
}

func TestAnswerWithoutVoice(t *testing.T) {
	t.Parallel()

	store := openStore(t)
	h := newHandler(t, testConfig(t, store))

	if _, err := store.InsertCall(t.Context(), db.Call{CallID: "c1", Trunk: "ims", Service: "urn:service:sos"}); err != nil {
		t.Fatal(err)
	}

	if rec := serve(h, request(http.MethodPost, "/api/v1/calls/1/answer", `{"sdp": "v=0"}`)); rec.Code != http.StatusConflict {
		t.Fatalf("answer without voice = %d %s", rec.Code, rec.Body.String())
	}
}

func TestCalls(t *testing.T) {
	t.Parallel()

	store := openStore(t)
	h := newHandler(t, testConfig(t, store))

	c, err := store.InsertCall(t.Context(), db.Call{
		CallID: "c1", Trunk: "ims", Service: "urn:service:sos", Callback: "+15555550100",
		Locations: `[{"shape":{"type":"Point","positions":[{"latitude":1,"longitude":2}]}}]`,
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.InsertCall(t.Context(), db.Call{CallID: "c2", Trunk: "ims", Service: "urn:service:sos"}); err != nil {
		t.Fatal(err)
	}

	if err := store.EndCall(t.Context(), c.ID, db.CallAbandoned, 0); err != nil {
		t.Fatal(err)
	}

	rec := serve(h, request(http.MethodGet, "/api/v1/calls?order=desc", ""))

	var list struct {
		Result api.ListCallsResponse `json:"result"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != http.StatusOK || len(list.Result.Items) != 2 ||
		list.Result.Items[0].Service != "urn:service:sos" || list.Result.Items[1].Locations[0].Shape.Positions[0].Longitude != 2 {
		t.Fatalf("list = %d %s", rec.Code, rec.Body.String())
	}

	rec = serve(h, request(http.MethodGet, "/api/v1/calls/counts", ""))

	var counts struct {
		Result api.CallCounts `json:"result"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &counts); err != nil || counts.Result.Received != 2 ||
		counts.Result.Ringing != 1 || counts.Result.Abandoned != 1 {
		t.Fatalf("counts = %d %s", rec.Code, rec.Body.String())
	}

	for path, want := range map[string]int{
		"/api/v1/calls/1":               http.StatusOK,
		"/api/v1/calls/99":              http.StatusNotFound,
		"/api/v1/calls/x":               http.StatusNotFound,
		"/api/v1/calls?order=sideways":  http.StatusBadRequest,
		"/api/v1/calls?limit=0":         http.StatusBadRequest,
		"/api/v1/calls?wait=31":         http.StatusBadRequest,
		"/api/v1/calls/counts?since=no": http.StatusBadRequest,
	} {
		if rec := serve(h, request(http.MethodGet, path, "")); rec.Code != want {
			t.Errorf("GET %s = %d, want %d", path, rec.Code, want)
		}
	}
}

func TestCallRetention(t *testing.T) {
	t.Parallel()

	h := newHandler(t, testConfig(t, openStore(t)))

	if rec := serve(h, request(http.MethodGet, "/api/v1/calls/retention", "")); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"max_age_days":31`) {
		t.Fatalf("GET = %d %s", rec.Code, rec.Body.String())
	}

	if rec := serve(h, request(http.MethodPut, "/api/v1/calls/retention", `{"max_age_days": 365}`)); rec.Code != http.StatusOK {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body.String())
	}

	if rec := serve(h, request(http.MethodGet, "/api/v1/calls/retention", "")); !strings.Contains(rec.Body.String(),
		`"max_age_days":365`) {
		t.Fatalf("after PUT = %s", rec.Body.String())
	}

	if rec := serve(h, request(http.MethodPut, "/api/v1/calls/retention", `{"max_age_days": 0}`)); rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT 0 days = %d", rec.Code)
	}
}

func TestCallAML(t *testing.T) {
	t.Parallel()

	store := openStore(t)
	h := newHandler(t, testConfig(t, store))

	if _, err := store.InsertCall(t.Context(), db.Call{
		CallID: "c1", Trunk: "ims", Service: "urn:service:sos",
		Callback: "+1-555-555-0100",
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := store.InsertCall(t.Context(), db.Call{
		CallID: "c2", Trunk: "ims", Service: "urn:service:sos",
		Callback: "sip:caller@ims.example.com",
	}); err != nil {
		t.Fatal(err)
	}

	for _, msisdn := range []string{"15555550100", "15555550199"} {
		if _, err := store.InsertAMLReport(t.Context(), db.AMLReport{
			MSISDN: msisdn, Latitude: new(45.4), Longitude: new(-75.7),
			Radius: new(12), Method: "G",
		}); err != nil {
			t.Fatal(err)
		}
	}

	var got struct {
		Result api.ListAMLReportsResponse `json:"result"`
	}

	rec := serve(h, request(http.MethodGet, "/api/v1/calls/1/aml", ""))
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || len(got.Result.Items) != 1 ||
		got.Result.Items[0].MSISDN != "15555550100" || *got.Result.Items[0].Radius != 12 {
		t.Fatalf("call 1 AML = %d %s", rec.Code, rec.Body.String())
	}

	rec = serve(h, request(http.MethodGet, "/api/v1/calls/2/aml", ""))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("call 2 AML = %d %s", rec.Code, rec.Body.String())
	}

	if rec := serve(h, request(http.MethodGet, "/api/v1/calls/99/aml", "")); rec.Code != http.StatusNotFound {
		t.Fatalf("missing call AML = %d", rec.Code)
	}
}

func TestCallBack(t *testing.T) {
	t.Parallel()

	store := openStore(t)
	v := &voice{}
	cfg := testConfig(t, store)
	cfg.Voice = v
	h := newHandler(t, cfg)

	if _, err := store.InsertCall(t.Context(), db.Call{CallID: "c1", Trunk: "ims", Service: "urn:service:sos"}); err != nil {
		t.Fatal(err)
	}

	rec := serve(h, request(http.MethodPost, "/api/v1/calls/1/callback", `{"sdp": "v=0 offer"}`))
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"id":101`) ||
		!strings.Contains(rec.Body.String(), `"sdp":"v=0 callback answer for v=0 offer"`) || v.by != "admin@example.com" {
		t.Fatalf("callback = %d %s", rec.Code, rec.Body.String())
	}

	for err, want := range map[error]int{
		calls.ErrNotOver:         http.StatusConflict,
		calls.ErrNoCallback:      http.StatusConflict,
		sipua.ErrNoCallbackURI:   http.StatusConflict,
		sipua.ErrNoCallbackTrunk: http.StatusConflict,
		media.ErrBrowserOffer:    http.StatusBadRequest,
		errors.New("boom"):       http.StatusInternalServerError,
	} {
		v.err = err
		if rec := serve(h, request(http.MethodPost, "/api/v1/calls/1/callback", `{"sdp": "v=0"}`)); rec.Code != want {
			t.Errorf("%v: %d, want %d", err, rec.Code, want)
		}
	}

	v.err = nil

	for path, want := range map[string]int{
		"/api/v1/calls/1/callback":  http.StatusBadRequest,
		"/api/v1/calls/99/callback": http.StatusNotFound,
	} {
		body := `{"sdp": ""}`
		if want == http.StatusNotFound {
			body = `{"sdp": "v=0"}`
		}

		if rec := serve(h, request(http.MethodPost, path, body)); rec.Code != want {
			t.Errorf("%s: %d, want %d", path, rec.Code, want)
		}
	}
}
