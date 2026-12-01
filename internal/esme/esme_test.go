package esme_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/esme"
	"github.com/ellanetworks/smsc/smpp"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

const (
	systemID = "tcc"
	password = "secret"
)

type smsc struct {
	server *smpp.Server
	addr   string
}

func startSMSC(t *testing.T) *smsc {
	t.Helper()

	server, err := smpp.NewServer(smpp.ServerConfig{
		SystemID: "ella-smsc",
		Handler: smpp.HandlerFunc(func(context.Context, *smpp.Session, smpp.Request) smpp.Response {
			return smpp.Response{Status: smpp.StatusOK, PDU: &smpp.SubmitSMResp{MessageID: "1"}}
		}),
		Authenticate: func(_ context.Context, req smpp.BindRequest) smpp.BindOutcome {
			if (req.Bind.SystemID != systemID && req.Bind.SystemID != "aml") || req.Bind.Password != password {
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

	return &smsc{server: server, addr: ln.Addr().String()}
}

func (s *smsc) states() []smpp.State {
	var out []smpp.State
	for _, info := range s.server.Sessions(systemID) {
		out = append(out, info.State)
	}

	slices.Sort(out)

	return out
}

type recorder struct {
	mu        sync.Mutex
	delivered []string
	status    smpp.CommandStatus
}

func (r *recorder) Deliver(_ context.Context, o esme.Origin, _ *smpp.Session, m *smpp.DeliverSM) smpp.Response {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.delivered = append(r.delivered, o.SMSC+":"+o.Account+":"+m.Destination.Addr+":"+string(m.ShortMessage))

	return smpp.Response{Status: r.status, PDU: &smpp.DeliverSMResp{}}
}

func newManager(t *testing.T, h esme.Handler) *esme.Manager {
	t.Helper()

	m := esme.New(esme.Config{Handler: h, MinBackoff: 20 * time.Millisecond, MaxBackoff: 50 * time.Millisecond})

	t.Cleanup(func() { m.Close(context.Background()) })

	return m
}

func testSMSC(addrs ...string) db.SMSC {
	return db.SMSC{
		Name: "tcc", Enabled: true, Addresses: addrs, Texts: db.Account{SystemID: systemID, Password: password},
	}
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}

		time.Sleep(10 * time.Millisecond)
	}
}

func allBound(m *esme.Manager, n int) func() bool {
	return func() bool {
		sessions, ok := m.Sessions("tcc")
		if !ok || len(sessions) != n {
			return false
		}

		for _, s := range sessions {
			if s.Status != esme.StatusBound {
				return false
			}
		}

		return true
	}
}

func TestBindsToEveryAddressAndDelivers(t *testing.T) {
	t.Parallel()

	a, b := startSMSC(t), startSMSC(t)
	rec := &recorder{}
	m := newManager(t, rec)

	if err := m.Apply(t.Context(), []db.SMSC{testSMSC(a.addr, b.addr)}); err != nil {
		t.Fatal(err)
	}

	eventually(t, "two bound sessions", allBound(m, 2))

	sessions, _ := m.Sessions("tcc")
	for i, s := range sessions {
		if s.Account != esme.AccountTexts || s.Address != []string{a.addr, b.addr}[i] || s.SMSCSystemID != "ella-smsc" {
			t.Errorf("session %d = %+v", i, s)
		}
	}

	if _, err := b.server.Deliver(t.Context(), systemID, &smpp.DeliverSM{Message: smpp.Message{
		Source: smpp.Address{TON: 1, NPI: 1, Addr: "15550001111"}, Destination: smpp.Address{Addr: "911"},
		PriorityFlag: 3, ShortMessage: []byte("help"),
	}}); err != nil {
		t.Fatalf("Deliver: %v", err)
	}

	rec.mu.Lock()
	defer rec.mu.Unlock()

	if want := []string{"tcc:texts:911:help"}; !slices.Equal(rec.delivered, want) {
		t.Fatalf("delivered = %v, want %v", rec.delivered, want)
	}
}

func TestDeliverStatusReachesTheSMSC(t *testing.T) {
	t.Parallel()

	s := startSMSC(t)
	m := newManager(t, &recorder{status: smpp.StatusXTAppn})

	if err := m.Apply(t.Context(), []db.SMSC{testSMSC(s.addr)}); err != nil {
		t.Fatal(err)
	}

	eventually(t, "a bound session", allBound(m, 1))

	_, err := s.server.Deliver(t.Context(), systemID, &smpp.DeliverSM{Message: smpp.Message{ShortMessage: []byte("x")}})

	var se *smpp.StatusError
	if !errors.As(err, &se) || se.Status != smpp.StatusXTAppn {
		t.Fatalf("Deliver = %v, want %s", err, smpp.StatusXTAppn)
	}
}

func TestRebindsOnChange(t *testing.T) {
	t.Parallel()

	s := startSMSC(t)
	m := newManager(t, nil)
	e := testSMSC(s.addr)

	if err := m.Apply(t.Context(), []db.SMSC{e}); err != nil {
		t.Fatal(err)
	}

	eventually(t, "a transceiver session", func() bool { return slices.Equal(s.states(), []smpp.State{smpp.StateBoundTRX}) })

	if err := m.Apply(t.Context(), []db.SMSC{e}); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(s.states(), []smpp.State{smpp.StateBoundTRX}) {
		t.Fatalf("applying the same SMSC rebound: states = %v", s.states())
	}

	e.Addresses = append(e.Addresses, startSMSC(t).addr)
	if err := m.Apply(t.Context(), []db.SMSC{e}); err != nil {
		t.Fatal(err)
	}

	eventually(t, "a session per address", allBound(m, 2))
	eventually(t, "one session on the first SMSC", func() bool { return slices.Equal(s.states(), []smpp.State{smpp.StateBoundTRX}) })

	e.Enabled = false
	if err := m.Apply(t.Context(), []db.SMSC{e}); err != nil {
		t.Fatal(err)
	}

	eventually(t, "no session", func() bool { return len(s.states()) == 0 })

	if sessions, ok := m.Sessions("tcc"); !ok || len(sessions) != 0 {
		t.Fatalf("disabled SMSC sessions = %+v, %v", sessions, ok)
	}

	if err := m.Apply(t.Context(), nil); err != nil {
		t.Fatal(err)
	}

	if _, ok := m.Sessions("tcc"); ok {
		t.Fatal("a deleted SMSC still has sessions")
	}
}

func TestRefusedBindRetries(t *testing.T) {
	t.Parallel()

	s := startSMSC(t)
	m := newManager(t, nil)
	e := testSMSC(s.addr)
	e.Texts.Password = "wrong"

	if err := m.Apply(t.Context(), []db.SMSC{e}); err != nil {
		t.Fatal(err)
	}

	eventually(t, "a refused bind", func() bool {
		sessions, _ := m.Sessions("tcc")

		return len(sessions) == 1 && sessions[0].Status != esme.StatusBound && strings.Contains(sessions[0].LastError, "bind refused")
	})

	e.Texts.Password = password
	if err := m.Apply(t.Context(), []db.SMSC{e}); err != nil {
		t.Fatal(err)
	}

	eventually(t, "a bound session", allBound(m, 1))
}

func TestRebindsWhenTheSMSCCloses(t *testing.T) {
	t.Parallel()

	s := startSMSC(t)
	m := newManager(t, nil)

	if err := m.Apply(t.Context(), []db.SMSC{testSMSC(s.addr)}); err != nil {
		t.Fatal(err)
	}

	eventually(t, "a bound session", allBound(m, 1))

	if n := s.server.CloseAccount(systemID); n != 1 {
		t.Fatalf("closed %d sessions, want 1", n)
	}

	eventually(t, "a new session", func() bool { return len(s.states()) == 1 })
	eventually(t, "a bound session", allBound(m, 1))
}

func TestApplyAfterClose(t *testing.T) {
	t.Parallel()

	m := esme.New(esme.Config{})
	m.Close(t.Context())

	if err := m.Apply(t.Context(), nil); err == nil {
		t.Fatal("Apply after Close succeeded")
	}
}

func TestSessionsMetric(t *testing.T) {
	t.Parallel()

	s := startSMSC(t)
	m := newManager(t, nil)

	if err := m.Apply(t.Context(), []db.SMSC{testSMSC(s.addr)}); err != nil {
		t.Fatal(err)
	}

	eventually(t, "a bound session", allBound(m, 1))

	reg := prometheus.NewRegistry()
	reg.MustRegister(m.Collectors()...)

	want := `
# HELP ellapsap_smpp_sessions SMPP sessions to the SMSCs, by SMSC, account (texts, aml) and status (connecting, bound, disconnected).
# TYPE ellapsap_smpp_sessions gauge
ellapsap_smpp_sessions{account="texts",smsc="tcc",status="bound"} 1
ellapsap_smpp_sessions{account="texts",smsc="tcc",status="connecting"} 0
ellapsap_smpp_sessions{account="texts",smsc="tcc",status="disconnected"} 0
`
	if err := testutil.GatherAndCompare(reg, strings.NewReader(want), "ellapsap_smpp_sessions"); err != nil {
		t.Fatal(err)
	}
}

func selfSigned(t *testing.T) (string, string) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "psap"}, NotBefore: time.Now(),
		NotAfter: time.Now().Add(time.Hour),
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}

	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}))
}

func TestTLSConfig(t *testing.T) {
	t.Parallel()

	cert, key := selfSigned(t)

	if cfg, err := esme.TLSConfig(db.TLS{}); cfg != nil || err != nil {
		t.Errorf("TLS off = %v, %v, want nil", cfg, err)
	}

	cfg, err := esme.TLSConfig(db.TLS{Enabled: true, ServerName: "smsc", CACertificate: cert, Certificate: cert, Key: key})
	if err != nil {
		t.Fatal(err)
	}

	if cfg.ServerName != "smsc" || cfg.RootCAs == nil || len(cfg.Certificates) != 1 || cfg.InsecureSkipVerify {
		t.Errorf("TLS config = %+v", cfg)
	}

	for name, tc := range map[string]db.TLS{
		"bad CA":           {Enabled: true, CACertificate: "nope"},
		"certificate only": {Enabled: true, Certificate: cert},
		"key only":         {Enabled: true, Key: key},
		"mismatched pair":  {Enabled: true, Certificate: cert, Key: "nope"},
	} {
		if _, err := esme.TLSConfig(tc); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestTextsAndAMLAccounts(t *testing.T) {
	t.Parallel()

	s := startSMSC(t)
	rec := &recorder{}
	m := newManager(t, rec)
	c := testSMSC(s.addr)

	if err := m.Apply(t.Context(), []db.SMSC{c}); err != nil {
		t.Fatal(err)
	}

	eventually(t, "a bound session", allBound(m, 1))

	c.AML = &db.Account{SystemID: "aml", Password: password}
	if err := m.Apply(t.Context(), []db.SMSC{c}); err != nil {
		t.Fatal(err)
	}

	eventually(t, "two bound sessions", allBound(m, 2))

	sessions, _ := m.Sessions("tcc")
	if sessions[0].Account != esme.AccountTexts || sessions[1].Account != esme.AccountAML {
		t.Fatalf("sessions = %+v", sessions)
	}

	if _, err := s.server.Deliver(t.Context(), "aml", &smpp.DeliverSM{Message: smpp.Message{
		Destination: smpp.Address{Addr: "112"}, ShortMessage: []byte(`A"ML=1`),
	}}); err != nil {
		t.Fatal(err)
	}

	rec.mu.Lock()
	defer rec.mu.Unlock()

	if want := []string{`tcc:aml:112:A"ML=1`}; !slices.Equal(rec.delivered, want) {
		t.Fatalf("delivered = %v, want %v", rec.delivered, want)
	}
}

func TestSubmit(t *testing.T) {
	t.Parallel()

	var (
		mu        sync.Mutex
		submitted []string
	)

	server, err := smpp.NewServer(smpp.ServerConfig{
		SystemID: "ella-smsc",
		Handler: smpp.HandlerFunc(func(_ context.Context, _ *smpp.Session, req smpp.Request) smpp.Response {
			sm := req.PDU.(*smpp.SubmitSM)

			mu.Lock()
			defer mu.Unlock()

			submitted = append(submitted, sm.Destination.Addr)

			if sm.Destination.Addr == "0" {
				return smpp.Response{Status: smpp.StatusInvDstAdr}
			}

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

	go func() { _ = server.Serve(ln) }()

	t.Cleanup(func() { _ = server.Close() })

	m := newManager(t, nil)
	o := esme.Origin{SMSC: "tcc", Account: esme.AccountTexts}

	if _, err := m.Submit(t.Context(), o, &smpp.SubmitSM{}); !errors.Is(err, esme.ErrNotBound) {
		t.Fatalf("Submit without SMSC = %v, want %v", err, esme.ErrNotBound)
	}

	if err := m.Apply(t.Context(), []db.SMSC{testSMSC(ln.Addr().String())}); err != nil {
		t.Fatal(err)
	}

	eventually(t, "a bound session", allBound(m, 1))

	id, err := m.Submit(t.Context(), o, &smpp.SubmitSM{Message: smpp.Message{Destination: smpp.Address{Addr: "15550001"}}})
	if err != nil || id != "42" {
		t.Fatalf("Submit = %q, %v", id, err)
	}

	var se *smpp.StatusError
	if _, err := m.Submit(t.Context(), o, &smpp.SubmitSM{Message: smpp.Message{Destination: smpp.Address{Addr: "0"}}}); !errors.As(err, &se) ||
		se.Status != smpp.StatusInvDstAdr {
		t.Fatalf("refused Submit = %v", err)
	}

	if _, err := m.Submit(t.Context(), esme.Origin{SMSC: "tcc", Account: esme.AccountAML}, &smpp.SubmitSM{}); !errors.Is(err, esme.ErrNotBound) {
		t.Fatalf("Submit on the AML account = %v, want %v", err, esme.ErrNotBound)
	}
}
