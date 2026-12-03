package sipua

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ellanetworks/ims/sip"
	"github.com/ellanetworks/ims/sip/transaction"
	"github.com/ellanetworks/ims/sip/ua"
	"github.com/ellanetworks/psap/internal/db"
	"go.opentelemetry.io/otel/trace"
)

type Config struct {
	Addresses      []netip.Addr
	Port           int
	TLSPort        int
	TLS            *tls.Config
	OnInvite       func(ctx context.Context, in Invite, r *ua.Request) ua.Handler
	TracerProvider trace.TracerProvider
	Logger         *slog.Logger
}

type Invite struct {
	Trunk   string
	Contact sip.Address
}

type Agent struct {
	cfg      Config
	agent    *ua.Agent
	trunks   atomic.Pointer[[]db.SIPTrunk]
	resolver sip.Resolver
}

const (
	AnswerTimeout  = 24 * time.Hour
	resolveTimeout = 5 * time.Second
)

var errNotAllowed = errors.New("sipua: no enabled SIP trunk has this source")

func New(cfg Config) (*Agent, error) {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}

	a := &Agent{cfg: cfg}
	a.trunks.Store(&[]db.SIPTrunk{})

	local := netip.AddrPortFrom(cfg.Addresses[0], uint16(cfg.Port))

	agent, err := ua.New(ua.Config{
		Transaction: transaction.Config{
			Logger:         cfg.Logger,
			Filter:         a.filter,
			TracerProvider: cfg.TracerProvider,
		},
		Prepare:  a.prepare,
		Contact:  sip.Address{URI: sip.URI{Scheme: "sip", Host: sip.FormatHost(local.Addr()), Port: local.Port()}},
		OnInvite: a.onInvite,
		Policy:   ua.Policy{AnswerTimeout: AnswerTimeout},
		Logger:   cfg.Logger,
	})
	if err != nil {
		return nil, err
	}

	a.agent = agent

	return a, nil
}

func (a *Agent) Start(ctx context.Context) error {
	for _, addr := range a.cfg.Addresses {
		if _, err := a.agent.Layer().Listen(ctx, netip.AddrPortFrom(addr, uint16(a.cfg.Port))); err != nil {
			return err
		}

		if a.cfg.TLS != nil {
			if _, err := a.agent.Layer().ListenTLS(ctx, netip.AddrPortFrom(addr, uint16(a.cfg.TLSPort)), a.cfg.TLS); err != nil {
				return err
			}
		}
	}

	return nil
}

func (a *Agent) Shutdown(ctx context.Context) error {
	return a.agent.Shutdown(ctx)
}

func (a *Agent) SetTrunks(trunks []db.SIPTrunk) {
	a.trunks.Store(&trunks)
}

func (a *Agent) trunkOf(remote netip.Addr) (string, bool) {
	remote = remote.Unmap()

	for _, t := range *a.trunks.Load() {
		if !t.Enabled {
			continue
		}

		for _, c := range t.InboundCIDRs {
			if c.Contains(remote) {
				return t.Name, true
			}
		}
	}

	return "", false
}

func (a *Agent) filter(m sip.Message) error {
	if _, ok := m.(*sip.Request); !ok {
		return nil
	}

	if _, ok := a.trunkOf(m.Env().Flow.Remote.Addr()); ok {
		return nil
	}

	return &sip.StatusError{StatusCode: 403, Err: errNotAllowed}
}

// RFC 3261 section 8.1.2
// RFC 3263 section 4
func (a *Agent) prepare(ctx context.Context, req *sip.Request) error {
	target := req.URI

	switch route, err := req.Header.TopRoute(); {
	case err == nil && route.URI.IsLooseRouter():
		target = route.URI
	case err != nil && !errors.Is(err, sip.ErrMissingHeader):
		return err
	}

	if strings.EqualFold(req.URI.Scheme, "sips") {
		target.Scheme = "sips"
	}

	flow, err := a.flow(ctx, target)
	if err != nil {
		return err
	}

	req.Flow = flow
	req.Header.Prepend("Via", sip.NewVia(flow.Transport, flow.Local).String())

	return nil
}

// RFC 3263 section 4
func (a *Agent) flow(ctx context.Context, target sip.URI) (sip.Flow, error) {
	ctx, cancel := context.WithTimeout(ctx, resolveTimeout)
	defer cancel()

	servers, err := a.resolver.Resolve(ctx, target)
	if err != nil {
		return sip.Flow{}, err
	}

	for _, srv := range servers {
		port := a.cfg.Port

		if srv.Transport == sip.TLS {
			if a.cfg.TLS == nil {
				continue
			}

			port = a.cfg.TLSPort
		}

		for _, addr := range a.cfg.Addresses {
			if addr.Is4() == srv.Addr.Addr().Unmap().Is4() {
				return sip.Flow{Transport: srv.Transport, Local: netip.AddrPortFrom(addr, uint16(port)), Remote: srv.Addr}, nil
			}
		}
	}

	return sip.Flow{}, fmt.Errorf("sipua: no SIP address of the family of the servers of %s", target.Host)
}

func (a *Agent) onInvite(ctx context.Context, r *ua.Request) ua.Handler {
	req := r.Message()
	trunk, _ := a.trunkOf(req.Flow.Remote.Addr())

	return a.cfg.OnInvite(ctx, Invite{Trunk: trunk, Contact: a.contact(req)}, r)
}

// RFC 3261 section 12.1.1
// RFC 3261 section 19.1.4
func (a *Agent) contact(req *sip.Request) sip.Address {
	local := req.Flow.Local
	if !local.IsValid() {
		local = netip.AddrPortFrom(a.cfg.Addresses[0], uint16(a.cfg.Port))
	}

	u := sip.URI{Scheme: "sip", Host: sip.FormatHost(local.Addr().Unmap()), Port: local.Port()}

	secure := strings.EqualFold(string(req.Flow.Transport), string(sip.TLS))
	if !secure && a.cfg.TLS != nil && wantsSIPS(req) {
		secure = true
		u.Port = uint16(a.cfg.TLSPort)
	}

	switch {
	case secure:
		u.Scheme = "sips"
	case strings.EqualFold(string(req.Flow.Transport), string(sip.TCP)):
		u.Params = sip.Params{{Name: "transport", Value: "tcp"}}
	}

	return sip.Address{URI: u}
}

func wantsSIPS(req *sip.Request) bool {
	if strings.EqualFold(req.URI.Scheme, "sips") {
		return true
	}

	if rr := req.Header.Values("Record-Route"); len(rr) > 0 {
		routes, err := sip.ParseAddressList(rr[0])

		return err == nil && len(routes) > 0 && strings.EqualFold(routes[0].URI.Scheme, "sips")
	}

	contacts, err := sip.ParseAddressList(req.Header.Get("Contact"))

	return err == nil && len(contacts) > 0 && strings.EqualFold(contacts[0].URI.Scheme, "sips")
}
