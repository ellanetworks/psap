package calls

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/ellanetworks/ims/sip"
	"github.com/ellanetworks/ims/sip/ua"
	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/emergency"
	"github.com/prometheus/client_golang/prometheus"
)

const RingInterval = 30 * time.Second

type Store interface {
	InsertCall(ctx context.Context, c db.Call) (db.Call, error)
	UpdateCallLocations(ctx context.Context, id int64, locations string) error
	EndCall(ctx context.Context, id int64, state string) error
}

type Notifier interface {
	Notify()
}

type Config struct {
	Store        Store
	Notifier     Notifier
	RingInterval time.Duration
	Logger       *slog.Logger
}

type Service struct {
	cfg   Config
	total *prometheus.CounterVec
}

func New(cfg Config) *Service {
	if cfg.RingInterval == 0 {
		cfg.RingInterval = RingInterval
	}

	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}

	return &Service{cfg: cfg, total: prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "ellapsap_calls_total",
		Help: "Emergency calls received, by SIP trunk and outcome (abandoned or ended).",
	}, []string{"trunk", "outcome"})}
}

func (s *Service) Collectors() []prometheus.Collector {
	return []prometheus.Collector{s.total}
}

// RFC 3261 section 13.3.1.1
// RFC 3262 section 3
func (s *Service) OnInvite(ctx context.Context, trunk string, r *ua.Request) ua.Handler {
	req := r.Message()

	if err := r.Progress(ua.Reply{Code: 180}); err != nil {
		s.cfg.Logger.WarnContext(ctx, "failed to send 180 Ringing", slog.Any("error", err))
	}

	parsed, warnings := emergency.Parse(req)
	s.warn(ctx, req, warnings)

	c, err := s.cfg.Store.InsertCall(ctx, db.Call{
		CallID: req.Header.Get("Call-ID"), Trunk: trunk, Service: parsed.Service, Callback: parsed.Callback,
		Locations: encode(parsed.Locations),
	})
	if err != nil {
		s.cfg.Logger.ErrorContext(ctx, "failed to store a call", slog.Any("error", err))

		_ = r.Reject(500)

		return ua.Handler{}
	}

	s.cfg.Logger.InfoContext(ctx, "emergency call ringing", slog.Int64("call", c.ID), slog.String("trunk", trunk),
		slog.String("service", parsed.Service), slog.Int("locations", len(parsed.Locations)))
	s.cfg.Notifier.Notify()

	stop := make(chan struct{})
	go s.ring(r, stop)

	return ua.Handler{
		Request: func(ctx context.Context, _ *ua.Session, in *ua.Request) { s.request(ctx, c.ID, in) },
		Ended: func(ctx context.Context, _ *ua.Session, e ua.End) {
			close(stop)
			s.end(ctx, c, e)
		},
	}
}

func (s *Service) ring(r *ua.Request, stop <-chan struct{}) {
	t := time.NewTicker(s.cfg.RingInterval)
	defer t.Stop()

	for {
		select {
		case <-stop:
			return
		case <-r.Done():
			return
		case <-t.C:
			if err := r.Progress(ua.Reply{Code: 180}); err != nil {
				return
			}
		}
	}
}

// TS 24.229 clause 5.1.6.10
// RFC 3311 section 5.2
func (s *Service) request(ctx context.Context, id int64, r *ua.Request) {
	req := r.Message()

	if req.Method == "UPDATE" {
		locations, warnings := emergency.Locations(req)
		s.warn(ctx, req, warnings)

		if len(locations) > 0 {
			if err := s.cfg.Store.UpdateCallLocations(ctx, id, encode(locations)); err != nil {
				s.cfg.Logger.ErrorContext(ctx, "failed to store the location of a call", slog.Any("error", err))
			} else {
				s.cfg.Notifier.Notify()
			}
		}
	}

	_ = r.RespondDefault()
}

// RFC 3261 section 9.2
func (s *Service) end(ctx context.Context, c db.Call, e ua.End) {
	state := db.CallEnded
	if e.Cause == ua.EndCancelled {
		state = db.CallAbandoned
	}

	if err := s.cfg.Store.EndCall(ctx, c.ID, state); err != nil {
		s.cfg.Logger.ErrorContext(ctx, "failed to end a call", slog.Any("error", err))
		return
	}

	s.total.WithLabelValues(c.Trunk, state).Inc()
	s.cfg.Logger.InfoContext(ctx, "emergency call "+state, slog.Int64("call", c.ID), slog.String("cause", e.Cause.String()))
	s.cfg.Notifier.Notify()
}

func (s *Service) warn(ctx context.Context, req *sip.Request, warnings []string) {
	for _, w := range warnings {
		s.cfg.Logger.WarnContext(ctx, "unusable element in an emergency call", slog.String("call_id", req.Header.Get("Call-ID")),
			slog.String("detail", w))
	}
}

func encode(locations []emergency.LocationSource) string {
	if locations == nil {
		locations = []emergency.LocationSource{}
	}

	b, err := json.Marshal(locations)
	if err != nil {
		return "[]"
	}

	return string(b)
}
