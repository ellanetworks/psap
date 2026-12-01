package esme

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/smsc/smpp"
	"github.com/prometheus/client_golang/prometheus"
)

const closeTimeout = 5 * time.Second

const (
	StatusConnecting   = "connecting"
	StatusBound        = "bound"
	StatusDisconnected = "disconnected"
)

const (
	AccountTexts = "texts"
	AccountAML   = "aml"
)

type Session struct {
	Account      string
	Address      string
	Status       string
	Since        time.Time
	SMSCSystemID string
	LastError    string
	LastErrorAt  time.Time
	NextAttempt  time.Time
}

type Origin struct {
	SMSC    string
	Account string
}

type Handler interface {
	Deliver(ctx context.Context, o Origin, s *smpp.Session, m *smpp.DeliverSM) smpp.Response
}

type Config struct {
	Handler                Handler
	MinBackoff, MaxBackoff time.Duration
	Logger                 *slog.Logger
}

type Manager struct {
	cfg Config

	apply  sync.Mutex
	mu     sync.Mutex
	smscs  map[string]*smsc
	closed bool
}

type smsc struct {
	settings string
	conns    []*conn
}

type conn struct {
	account string
	address string
	client  *smpp.Client
}

func New(cfg Config) *Manager {
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}

	return &Manager{cfg: cfg, smscs: map[string]*smsc{}}
}

func settingsOf(s db.SMSC) string {
	s.ID, s.CreatedAt = 0, time.Time{}
	b, _ := json.Marshal(s)

	return string(b)
}

func (m *Manager) Apply(ctx context.Context, smscs []db.SMSC) error {
	m.apply.Lock()
	defer m.apply.Unlock()

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()

		return smpp.ErrClosed
	}

	var (
		stale   []*conn
		changed []db.SMSC
	)

	wanted := map[string]bool{}

	for _, e := range smscs {
		wanted[e.Name] = true

		cur, ok := m.smscs[e.Name]
		if ok && cur.settings == settingsOf(e) {
			continue
		}

		if ok {
			stale = append(stale, cur.conns...)
			cur.conns = nil
		}

		changed = append(changed, e)
	}

	for name, cur := range m.smscs {
		if !wanted[name] {
			stale = append(stale, cur.conns...)

			delete(m.smscs, name)
		}
	}
	m.mu.Unlock()

	closeConns(ctx, stale)

	var errs []error

	for _, e := range changed {
		conns, err := m.connect(e)
		if err != nil {
			errs = append(errs, fmt.Errorf("SMSC %s: %w", e.Name, err))
		}

		m.mu.Lock()

		closed := m.closed
		if !closed {
			m.smscs[e.Name] = &smsc{settings: settingsOf(e), conns: conns}
		}
		m.mu.Unlock()

		if closed {
			closeConns(ctx, conns)
		}
	}

	return errors.Join(errs...)
}

func (m *Manager) connect(s db.SMSC) ([]*conn, error) {
	if !s.Enabled {
		return nil, nil
	}

	tlsConfig, err := TLSConfig(s.TLS)
	if err != nil {
		return nil, err
	}

	accounts := []struct {
		name    string
		account db.Account
	}{{AccountTexts, s.Texts}}
	if s.AML != nil {
		accounts = append(accounts, struct {
			name    string
			account db.Account
		}{AccountAML, *s.AML})
	}

	var conns []*conn

	for _, a := range accounts {
		for _, addr := range s.Addresses {
			c, err := m.newClient(Origin{SMSC: s.Name, Account: a.name}, a.account, addr, tlsConfig)
			if err != nil {
				closeConns(context.Background(), conns)

				return nil, err
			}

			conns = append(conns, &conn{account: a.name, address: addr, client: c})
		}
	}

	for _, c := range conns {
		c.client.Start()
	}

	return conns, nil
}

func (m *Manager) newClient(origin Origin, a db.Account, addr string, tlsConfig *tls.Config) (*smpp.Client, error) {
	logger := m.cfg.Logger.With(slog.String("smsc", origin.SMSC), slog.String("account", origin.Account)).WithGroup("smpp")

	return smpp.NewClient(smpp.ClientConfig{
		Addr: addr,
		TLS:  tlsConfig,
		Bind: smpp.Bind{
			ID: smpp.CmdBindTransceiver, SystemID: a.SystemID, Password: a.Password,
			InterfaceVersion: smpp.InterfaceVersion,
		},
		Handler: smpp.HandlerFunc(func(ctx context.Context, sess *smpp.Session, req smpp.Request) smpp.Response {
			d, ok := req.PDU.(*smpp.DeliverSM)
			if !ok {
				return smpp.Response{Status: smpp.StatusInvCmdID}
			}

			if m.cfg.Handler == nil {
				return smpp.Response{Status: smpp.StatusOK, PDU: &smpp.DeliverSMResp{}}
			}

			return m.cfg.Handler.Deliver(ctx, origin, sess, d)
		}),
		MinBackoff: m.cfg.MinBackoff,
		MaxBackoff: m.cfg.MaxBackoff,
		Logger:     logger,
	})
}

func closeConns(ctx context.Context, conns []*conn) {
	if len(conns) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
	defer cancel()

	var wg sync.WaitGroup

	for _, c := range conns {
		wg.Go(func() { _ = c.client.Close(ctx) })
	}

	wg.Wait()
}

var ErrNotBound = errors.New("no session to the SMSC is bound")

// SMPP 3.4 section 4.4
func (m *Manager) Submit(ctx context.Context, o Origin, sm *smpp.SubmitSM) (string, error) {
	m.mu.Lock()
	e, ok := m.smscs[o.SMSC]

	var conns []*conn
	if ok {
		conns = slices.Clone(e.conns)
	}
	m.mu.Unlock()

	last := ErrNotBound

	for _, c := range conns {
		if c.account != o.Account || c.client.State().Status != smpp.ConnBound {
			continue
		}

		id, err := c.client.SubmitSM(ctx, sm)
		if err == nil {
			return id, nil
		}

		var se *smpp.StatusError
		if errors.As(err, &se) {
			return "", err
		}

		last = err
	}

	return "", last
}

func (m *Manager) Sessions(name string) ([]Session, bool) {
	m.mu.Lock()
	e, ok := m.smscs[name]

	var conns []*conn
	if ok {
		conns = slices.Clone(e.conns)
	}
	m.mu.Unlock()

	if !ok {
		return nil, false
	}

	out := make([]Session, 0, len(conns))

	for _, c := range conns {
		out = append(out, sessionOf(c))
	}

	return out, true
}

func sessionOf(c *conn) Session {
	st := c.client.State()
	s := Session{
		Account: c.account, Address: c.address, Since: st.Since, SMSCSystemID: st.SystemID, LastErrorAt: st.LastErrorAt,
		NextAttempt: st.NextAttempt,
	}

	switch st.Status {
	case smpp.ConnBound:
		s.Status = StatusBound
	case smpp.ConnConnecting:
		s.Status = StatusConnecting
	default:
		s.Status = StatusDisconnected
	}

	if st.LastError != nil {
		s.LastError = st.LastError.Error()
	}

	return s
}

func (m *Manager) Close(ctx context.Context) {
	m.mu.Lock()
	m.closed = true

	var conns []*conn
	for _, e := range m.smscs {
		conns = append(conns, e.conns...)
	}

	m.smscs = map[string]*smsc{}
	m.mu.Unlock()

	closeConns(ctx, conns)
}

func TLSConfig(t db.TLS) (*tls.Config, error) {
	if !t.Enabled {
		return nil, nil //nolint:nilnil
	}

	cfg := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: t.ServerName, InsecureSkipVerify: t.InsecureSkipVerify} // #nosec G402

	if t.CACertificate != "" {
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM([]byte(t.CACertificate)) {
			return nil, errors.New("tls.ca_certificate has no PEM certificate")
		}

		cfg.RootCAs = pool
	}

	switch {
	case t.Certificate != "" && t.Key != "":
		cert, err := tls.X509KeyPair([]byte(t.Certificate), []byte(t.Key))
		if err != nil {
			return nil, fmt.Errorf("tls.certificate and tls.key: %w", err)
		}

		cfg.Certificates = []tls.Certificate{cert}
	case t.Certificate != "" || t.Key != "":
		return nil, errors.New("tls.certificate and tls.key must both be set")
	}

	return cfg, nil
}

var sessionsDesc = prometheus.NewDesc(
	"ellapsap_smpp_sessions",
	"SMPP sessions to the SMSCs, by SMSC, account (texts, aml) and status (connecting, bound, disconnected).",
	[]string{"smsc", "account", "status"}, nil,
)

func (m *Manager) Collectors() []prometheus.Collector {
	return []prometheus.Collector{collector{m}}
}

type collector struct {
	m *Manager
}

func (c collector) Describe(ch chan<- *prometheus.Desc) {
	ch <- sessionsDesc
}

func (c collector) Collect(ch chan<- prometheus.Metric) {
	c.m.mu.Lock()
	names := make([]string, 0, len(c.m.smscs))

	for name := range c.m.smscs {
		names = append(names, name)
	}
	c.m.mu.Unlock()

	slices.Sort(names)

	for _, name := range names {
		sessions, ok := c.m.Sessions(name)
		if !ok {
			continue
		}

		counts := map[[2]string]int{}

		for _, s := range sessions {
			for _, status := range []string{StatusConnecting, StatusBound, StatusDisconnected} {
				counts[[2]string{s.Account, status}] += 0
			}

			counts[[2]string{s.Account, s.Status}]++
		}

		for k, n := range counts {
			ch <- prometheus.MustNewConstMetric(sessionsDesc, prometheus.GaugeValue, float64(n), name, k[0], k[1])
		}
	}
}
