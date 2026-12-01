package sipua

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net/netip"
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
	OnInvite       func(ctx context.Context, trunk string, r *ua.Request) ua.Handler
	TracerProvider trace.TracerProvider
	Logger         *slog.Logger
}

type Agent struct {
	cfg    Config
	agent  *ua.Agent
	trunks atomic.Pointer[[]db.SIPTrunk]
}

const AnswerTimeout = 24 * time.Hour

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

func (a *Agent) prepare(_ context.Context, _ *sip.Request) error {
	return errors.New("sipua: Ella PSAP sends no SIP request yet")
}

func (a *Agent) onInvite(ctx context.Context, r *ua.Request) ua.Handler {
	trunk, _ := a.trunkOf(r.Message().Flow.Remote.Addr())

	return a.cfg.OnInvite(ctx, trunk, r)
}
