package server_test

import (
	"context"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/smsc/smpp"
)

func startSMSC(t *testing.T) (*smpp.Server, string) {
	t.Helper()

	server, err := smpp.NewServer(smpp.ServerConfig{
		SystemID: "ella-smsc",
		Handler: smpp.HandlerFunc(func(context.Context, *smpp.Session, smpp.Request) smpp.Response {
			return smpp.Response{Status: smpp.StatusOK, PDU: &smpp.SubmitSMResp{MessageID: "1"}}
		}),
		Authenticate: func(_ context.Context, req smpp.BindRequest) smpp.BindOutcome {
			if req.Bind.Password != "secret" {
				return smpp.BindOutcome{Status: smpp.StatusBindFail}
			}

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

	go func() { _ = server.Serve(ln) }()

	t.Cleanup(func() { _ = server.Close() })

	return server, ln.Addr().String()
}

func waitStatus(t *testing.T, r *running, want string) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)

	for {
		code, raw := r.call(t, http.DefaultClient, http.MethodGet, "/api/v1/smscs/tcc", nil)
		got := decode[api.SMSC](t, raw)

		if code == http.StatusOK && len(got.Sessions) == 1 && got.Sessions[0].Status == want {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("sessions = %d %+v, want one %s", code, got, want)
		}

		time.Sleep(20 * time.Millisecond)
	}
}

func TestSMSCOverHTTP(t *testing.T) {
	smsc, addr := startSMSC(t)
	dbPath := filepath.Join(t.TempDir(), "psap.db")
	r := startAt(t, nil, dbPath)

	params := api.SMSCParams{Name: "tcc", Addresses: []string{addr}, Texts: api.Account{SystemID: "tcc", Password: "secret"}}
	if code, raw := r.call(t, http.DefaultClient, http.MethodPost, "/api/v1/smscs", params); code != http.StatusCreated {
		t.Fatalf("add SMSC = %d %s", code, raw)
	}

	waitStatus(t, r, "bound")

	if _, err := smsc.Deliver(t.Context(), "tcc", &smpp.DeliverSM{Message: smpp.Message{
		Destination: smpp.Address{Addr: "911"}, PriorityFlag: 3, ShortMessage: []byte("help"),
	}}); err != nil {
		t.Fatalf("Deliver: %v", err)
	}

	if got := r.rec.Messages(t, "text received"); len(got) != 1 || got[0]["destination"] != "911" || got[0]["account"] != "texts" || got[0]["smsc"] != "tcc" {
		t.Fatalf("text logs = %v", got)
	}

	code, raw := r.call(t, http.DefaultClient, http.MethodGet, "/api/v1/metrics", nil)
	if code != http.StatusOK || !containsLine(string(raw), `ellapsap_smpp_sessions{account="texts",smsc="tcc",status="bound"} 1`) {
		t.Fatalf("metrics = %d, want one bound session", code)
	}

	if err := r.stop(); err != nil {
		t.Fatal(err)
	}

	waitSMSC(t, smsc, 0)

	r = startAt(t, nil, dbPath)
	waitStatus(t, r, "bound")
	waitSMSC(t, smsc, 1)

	params.Enabled = new(false)
	if code, raw := r.call(t, http.DefaultClient, http.MethodPut, "/api/v1/smscs/tcc", params); code != http.StatusOK {
		t.Fatalf("disable = %d %s", code, raw)
	}

	waitSMSC(t, smsc, 0)

	params.Enabled = nil
	if code, raw := r.call(t, http.DefaultClient, http.MethodPut, "/api/v1/smscs/tcc", params); code != http.StatusOK {
		t.Fatalf("enable = %d %s", code, raw)
	}

	waitStatus(t, r, "bound")

	if code, raw := r.call(t, http.DefaultClient, http.MethodDelete, "/api/v1/smscs/tcc", nil); code != http.StatusOK {
		t.Fatalf("delete = %d %s", code, raw)
	}

	waitSMSC(t, smsc, 0)
}

func waitSMSC(t *testing.T, smsc *smpp.Server, want int) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)
	for len(smsc.Sessions("tcc")) != want {
		if time.Now().After(deadline) {
			t.Fatalf("the SMSC has %d sessions, want %d", len(smsc.Sessions("tcc")), want)
		}

		time.Sleep(20 * time.Millisecond)
	}
}

func containsLine(text, line string) bool {
	for l := range strings.Lines(text) {
		if strings.TrimSpace(l) == line {
			return true
		}
	}

	return false
}
