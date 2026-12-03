package api_test

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/psap/internal/esme"
	"github.com/ellanetworks/psap/internal/texts"
	"github.com/ellanetworks/smsc/smpp"
)

type okSender struct{}

func (okSender) Submit(context.Context, esme.Origin, *smpp.SubmitSM) (string, error) { return "7", nil }

func (okSender) Sessions(string) ([]esme.Session, bool) {
	return []esme.Session{{Account: esme.AccountTexts, Status: esme.StatusBound}}, true
}

func textsHandler(t *testing.T) (http.Handler, *texts.Service) {
	t.Helper()

	store := openStore(t)
	svc := texts.New(texts.Config{ElementID: "psap.test", Store: store, Sender: okSender{}})
	cfg := testConfig(t, store)
	cfg.Messaging = svc

	return newHandler(t, cfg), svc
}

func receive(svc *texts.Service, msisdn, number, body string) {
	svc.Deliver(context.Background(), esme.Origin{SMSC: "ella-smsc", Account: "texts"}, nil, &smpp.DeliverSM{
		Message: smpp.Message{
			Source: smpp.Address{TON: 1, NPI: 1, Addr: msisdn}, Destination: smpp.Address{Addr: number},
			ShortMessage: []byte(body),
		},
	})
}

func TestTexts(t *testing.T) {
	t.Parallel()

	h, svc := textsHandler(t)

	if got := call[api.ListTextsResponse](t, h, http.MethodGet, "/api/v1/texts", "", http.StatusOK); len(got.Items) != 0 {
		t.Fatalf("texts = %+v", got)
	}

	receive(svc, "15550001", "911", "help")
	receive(svc, "15550002", "999", "fire")

	list := call[api.ListTextsResponse](t, h, http.MethodGet, "/api/v1/texts?number=15550001", "", http.StatusOK)
	if len(list.Items) != 1 || list.Items[0].Text != "help" || list.Items[0].EmergencyNumber != "911" ||
		list.Items[0].Number != "15550001" || list.Items[0].Parts == nil ||
		len(list.Items[0].PDUs) != 1 || list.Items[0].PDUs[0].Command != "deliver_sm" {
		t.Fatalf("texts = %+v", list)
	}

	first := list.Items[0].ID

	if got := call[api.Text](t, h, http.MethodGet, "/api/v1/texts/"+strconv.FormatInt(first, 10), "", http.StatusOK); got.ID != first {
		t.Fatalf("text = %+v", got)
	}

	callError(t, h, http.MethodGet, "/api/v1/texts/999", "", http.StatusNotFound)
	callError(t, h, http.MethodGet, "/api/v1/texts/abc", "", http.StatusNotFound)

	sent := call[api.Text](t, h, http.MethodPost, "/api/v1/texts", `{"to": "15550001", "text": "on our way"}`, http.StatusCreated)
	if sent.Direction != "out" || sent.EmergencyNumber != "911" || sent.SMSC != "ella-smsc" || sent.Status != "sent" ||
		len(sent.Parts) != 1 || sent.Parts[0].MessageID != "7" {
		t.Fatalf("sent = %+v", sent)
	}

	after := call[api.ListTextsResponse](t, h, http.MethodGet, "/api/v1/texts?after="+strconv.FormatInt(first, 10), "", http.StatusOK)
	if len(after.Items) != 2 || after.Items[1].ID != sent.ID {
		t.Fatalf("after = %+v", after)
	}

	thread := call[api.ListTextsResponse](t, h, http.MethodGet, "/api/v1/texts?incident="+url.QueryEscape(sent.IncidentID),
		"", http.StatusOK)
	if !strings.HasPrefix(sent.IncidentID, "urn:emergency:uid:incidentid:") || len(thread.Items) != 2 || thread.Items[0].ID != first || thread.Items[1].ID != sent.ID {
		t.Fatalf("texts of incident %s = %+v", sent.IncidentID, thread)
	}

	if none := call[api.ListTextsResponse](t, h, http.MethodGet, "/api/v1/texts?incident=x", "", http.StatusOK); len(none.Items) != 0 {
		t.Fatalf("texts of an unknown incident = %+v", none)
	}

	callError(t, h, http.MethodPost, "/api/v1/texts", `{"incident_id": "x", "to": "15550001", "text": "x"}`, http.StatusNotFound)

	counts := call[api.TextCounts](t, h, http.MethodGet, "/api/v1/texts/counts", "", http.StatusOK)
	if counts.Received != 2 || counts.Sent != 1 {
		t.Fatalf("counts = %+v", counts)
	}

	call[api.MessageResponse](t, h, http.MethodDelete, "/api/v1/incidents", "", http.StatusOK)

	if got := call[api.ListTextsResponse](t, h, http.MethodGet, "/api/v1/texts", "", http.StatusOK); len(got.Items) != 0 {
		t.Fatalf("texts after delete = %+v", got)
	}
}

func TestWaitForText(t *testing.T) {
	t.Parallel()

	h, svc := textsHandler(t)

	go func() {
		time.Sleep(100 * time.Millisecond)
		receive(svc, "15550001", "911", "help")
	}()

	start := time.Now()

	list := call[api.ListTextsResponse](t, h, http.MethodGet, "/api/v1/texts?direction=in&wait=10", "", http.StatusOK)
	if len(list.Items) != 1 || time.Since(start) > 5*time.Second {
		t.Fatalf("wait = %+v after %s", list, time.Since(start))
	}

	start = time.Now()

	list = call[api.ListTextsResponse](t, h, http.MethodGet, "/api/v1/texts?after="+strconv.FormatInt(list.Items[0].ID, 10)+"&wait=1", "",
		http.StatusOK)
	if len(list.Items) != 0 || time.Since(start) < time.Second {
		t.Fatalf("wait timeout = %+v after %s", list, time.Since(start))
	}
}

func TestTextRequestsRejected(t *testing.T) {
	t.Parallel()

	h, _ := textsHandler(t)

	for name, tc := range map[string]struct {
		method, path, body, want string
	}{
		"bad after":     {http.MethodGet, "/api/v1/texts?after=x", "", "after"},
		"bad limit":     {http.MethodGet, "/api/v1/texts?limit=501", "", "limit"},
		"bad direction": {http.MethodGet, "/api/v1/texts?direction=up", "", "direction"},
		"long wait":     {http.MethodGet, "/api/v1/texts?wait=31", "", "wait"},
		"bad since":     {http.MethodGet, "/api/v1/texts/counts?since=today", "", "since"},
		"no to":         {http.MethodPost, "/api/v1/texts", `{"text": "x"}`, "to"},
		"letters":       {http.MethodPost, "/api/v1/texts", `{"to": "15a", "text": "x"}`, "to"},
		"bad from":      {http.MethodPost, "/api/v1/texts", `{"to": "1", "from": "9-1-1", "text": "x"}`, "from"},
		"empty":         {http.MethodPost, "/api/v1/texts", `{"to": "1", "text": ""}`, "text"},
		"no source":     {http.MethodPost, "/api/v1/texts", `{"to": "1", "text": "x"}`, "from is required"},
		"no smsc":       {http.MethodPost, "/api/v1/texts", `{"to": "1", "from": "911", "text": "x"}`, "smsc is required"},
		"unknown field": {http.MethodPost, "/api/v1/texts", `{"to": "1", "text": "x", "x": 1}`, "Invalid"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if msg := callError(t, h, tc.method, tc.path, tc.body, http.StatusBadRequest); !strings.Contains(msg, tc.want) {
				t.Fatalf("error = %q, want it to mention %q", msg, tc.want)
			}
		})
	}
}
