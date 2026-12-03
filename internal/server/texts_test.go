package server_test

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/smsc/smpp"
)

func TestTextConversationOverSMPP(t *testing.T) {
	var (
		mu        sync.Mutex
		submitted []*smpp.SubmitSM
	)

	smsc, err := smpp.NewServer(smpp.ServerConfig{
		SystemID: "ella-smsc",
		Handler: smpp.HandlerFunc(func(_ context.Context, _ *smpp.Session, req smpp.Request) smpp.Response {
			mu.Lock()
			defer mu.Unlock()

			submitted = append(submitted, req.PDU.(*smpp.SubmitSM))

			return smpp.Response{Status: smpp.StatusOK, PDU: &smpp.SubmitSMResp{MessageID: "42"}}
		}),
		Authenticate: func(_ context.Context, req smpp.BindRequest) smpp.BindOutcome {
			return smpp.BindOutcome{Status: smpp.StatusOK, Account: req.Bind.SystemID}
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	var lc net.ListenConfig

	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	go func() { _ = smsc.Serve(ln) }()

	t.Cleanup(func() { _ = smsc.Close() })

	r := start(t, nil)

	params := api.SMSCParams{Name: "tcc", Addresses: []string{ln.Addr().String()}, Texts: api.Account{SystemID: "tcc"}}
	if code, raw := r.call(t, http.DefaultClient, http.MethodPost, "/api/v1/smscs", params); code != http.StatusCreated {
		t.Fatalf("add SMSC = %d %s", code, raw)
	}

	waitBound(t, r)

	if _, err := smsc.Deliver(t.Context(), "tcc", &smpp.DeliverSM{Message: smpp.Message{
		Source: smpp.Address{TON: 1, NPI: 1, Addr: "15550001"}, Destination: smpp.Address{Addr: "911"}, PriorityFlag: 3,
		ShortMessage: []byte("help"),
	}}); err != nil {
		t.Fatalf("Deliver: %v", err)
	}

	code, raw := r.call(t, http.DefaultClient, http.MethodGet, "/api/v1/texts?direction=in&wait=5", nil)
	if got := decode[api.ListTextsResponse](t, raw); code != http.StatusOK || len(got.Items) != 1 || got.Items[0].Text != "help" {
		t.Fatalf("texts = %d %s", code, raw)
	}

	code, raw = r.call(t, http.DefaultClient, http.MethodPost, "/api/v1/texts", api.SendTextParams{To: "15550001", Text: "on our way"})
	sent := decode[api.Text](t, raw)

	if code != http.StatusCreated || sent.Status != "sent" || sent.EmergencyNumber != "911" {
		t.Fatalf("send = %d %s", code, raw)
	}

	mu.Lock()
	sm := submitted[0]
	mu.Unlock()

	if sm.Source.Addr != "911" || sm.Destination.Addr != "15550001" || string(sm.ShortMessage) != "on our way" ||
		sm.RegisteredDelivery != 1 {
		t.Fatalf("submit_sm = %+v", sm.Message)
	}

	if _, err := smsc.Deliver(t.Context(), "tcc", &smpp.DeliverSM{Message: smpp.Message{
		Source: smpp.Address{TON: 1, NPI: 1, Addr: "15550001"}, Destination: smpp.Address{Addr: "911"}, ESMClass: 0x04,
		DataCoding: 0x01, ShortMessage: []byte("id:42 sub:001 dlvrd:001 submit date:2612011200 done date:2612011200 stat:DELIVRD err:000 text:"),
	}}); err != nil {
		t.Fatalf("Deliver receipt: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)

	for {
		_, raw = r.call(t, http.DefaultClient, http.MethodGet, "/api/v1/texts/"+itoa(sent.ID), nil)
		if decode[api.Text](t, raw).Status == "delivered" {
			break
		}

		if time.Now().After(deadline) {
			t.Fatalf("reply = %s, want delivered", raw)
		}

		time.Sleep(20 * time.Millisecond)
	}

	if got := r.rec.Messages(t, "text received"); len(got) != 1 || got[0]["number"] != "911" {
		t.Fatalf("logs = %v", got)
	}
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}
