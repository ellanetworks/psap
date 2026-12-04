package calls

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ellanetworks/ims/sip"
	"github.com/ellanetworks/ims/sip/ua"
	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/emergency"
	"github.com/ellanetworks/psap/internal/media"
	"github.com/ellanetworks/psap/internal/sipua"
	"github.com/prometheus/client_golang/prometheus"
)

const RingInterval = 3 * time.Second

const CallbackTimeout = time.Minute

var (
	ErrNotOver     = errors.New("calls: the call is still in progress")
	ErrNotActive   = errors.New("calls: the call is not in progress")
	ErrAnswered    = errors.New("calls: another call taker answered the call")
	ErrNotAnswered = errors.New("calls: the call is not answered")
	ErrNoVoice     = errors.New("calls: the call has no audio stream the PSAP supports")
)

type Store interface {
	InsertCall(ctx context.Context, c db.Call, urns ...string) (db.Call, error)
	UpdateCallLocations(ctx context.Context, id int64, locations string) error
	AnswerCall(ctx context.Context, id int64, by string) error
	ConnectCall(ctx context.Context, id int64) error
	EndCall(ctx context.Context, id int64, state string, code int) error
	GetCall(ctx context.Context, id int64) (db.Call, error)
}

type Dialer interface {
	Callable(trunk string) error
	Call(ctx context.Context, d sipua.Dial) (*ua.Outgoing, error)
}

type Notifier interface {
	Notify()
}

type Config struct {
	ElementID       string
	Store           Store
	Notifier        Notifier
	RingInterval    time.Duration
	CallbackTimeout time.Duration
	Ports           media.Ports
	Browsers        *media.Browsers
	Logger          *slog.Logger
}

type Service struct {
	cfg       Config
	total     *prometheus.CounterVec
	callbacks *prometheus.CounterVec

	dialer Dialer

	mu     sync.Mutex
	active map[int64]*call
}

func (s *Service) SetDialer(d Dialer) {
	s.dialer = d
}

type call struct {
	id      int64
	trunk   string
	r       *ua.Request
	contact sip.Address
	ringing chan struct{}
	silence sync.Once
	leg     *media.Leg
	offered bool

	offerSent bool
	outgoing  bool
	finish    sync.Once

	mu         sync.Mutex
	local      media.Local
	answeredBy string
	peer       *media.Peer
	out        *ua.Outgoing
	session    *ua.Session
}

func New(cfg Config) *Service {
	if cfg.RingInterval == 0 {
		cfg.RingInterval = RingInterval
	}

	if cfg.CallbackTimeout == 0 {
		cfg.CallbackTimeout = CallbackTimeout
	}

	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}

	return &Service{cfg: cfg, active: map[int64]*call{}, total: prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "ellapsap_calls_total",
		Help: "Emergency calls received, by SIP trunk and outcome (abandoned or ended).",
	}, []string{"trunk", "outcome"}), callbacks: prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "ellapsap_callbacks_total",
		Help: "Callbacks placed, by SIP trunk and outcome (ended, unanswered or failed).",
	}, []string{"trunk", "outcome"})}
}

func (s *Service) Collectors() []prometheus.Collector {
	return []prometheus.Collector{s.total, s.callbacks}
}

// RFC 3261 section 13.3.1.1
// RFC 3262 section 3
func (s *Service) OnInvite(ctx context.Context, in sipua.Invite, r *ua.Request) ua.Handler {
	req := r.Message()

	if emergency.IsTest(req.URI.String()) {
		s.cfg.Logger.InfoContext(ctx, "test call refused", slog.String("service", req.URI.String()))

		_ = r.Reject(404)

		return ua.Handler{}
	}

	c := &call{trunk: in.Trunk, r: r, contact: in.Contact, ringing: make(chan struct{})}
	c.offered = hasSDP(req)
	c.leg = s.leg(ctx, req, c)

	ringing := s.ringingReply(req, c)
	if err := r.Progress(ringing); err != nil {
		s.cfg.Logger.WarnContext(ctx, "failed to send 180 Ringing", slog.Any("error", err))
	}

	ringing.Bodies = nil

	parsed, warnings := emergency.Parse(req)
	s.warn(ctx, req, warnings)

	stored, err := s.cfg.Store.InsertCall(context.WithoutCancel(ctx), db.Call{
		CallID: req.Header.Get("Call-ID"), Trunk: in.Trunk, Service: parsed.Service, Number: parsed.Callback,
		Locations: encode(parsed.Locations), EmergencyID: emergency.CallID(req.Header), Contact: req.Header.Get("Contact"),
		CallerURIs: emergency.CallerURIs(req.Header),
	}, emergency.IncidentID(req.Header), emergency.NewIncidentURN(s.cfg.ElementID, time.Now()))
	if err != nil {
		s.cfg.Logger.ErrorContext(ctx, "failed to store a call", slog.Any("error", err))
		c.close()

		_ = r.Reject(500)

		return ua.Handler{}
	}

	c.id = stored.ID

	if stored.Reopened {
		s.cfg.Logger.InfoContext(ctx, "incident reopened by a call", slog.Int64("call", stored.ID),
			slog.Int64("incident", stored.IncidentID))
	}

	s.mu.Lock()
	s.active[c.id] = c
	s.mu.Unlock()

	s.cfg.Logger.InfoContext(ctx, "emergency call ringing", slog.Int64("call", c.id), slog.String("trunk", in.Trunk),
		slog.String("service", parsed.Service), slog.Int("locations", len(parsed.Locations)),
		slog.Bool("voice", c.leg != nil))
	s.cfg.Notifier.Notify()

	go s.ring(r, ringing, c.ringing)

	locations := parsed.Locations

	return ua.Handler{
		Answer: func(ctx context.Context, _ *ua.Session, sdp []byte) {
			s.answered(ctx, c, sdp)
		},
		Request: func(ctx context.Context, _ *ua.Session, in *ua.Request) {
			locations = s.request(ctx, c, locations, in)
		},
		Ended: func(ctx context.Context, _ *ua.Session, e ua.End) {
			s.end(ctx, c, e)
		},
	}
}

func hasSDP(req *sip.Request) bool {
	_, ok, _ := req.Content().Find("application/sdp")

	return ok
}

func (s *Service) leg(ctx context.Context, req *sip.Request, c *call) *media.Leg {
	if s.cfg.Browsers == nil {
		return nil
	}

	addr := req.Flow.Local.Addr().Unmap()

	if c.offered {
		offer, _, _ := req.Content().Find("application/sdp")
		if _, _, err := media.Answer(offer.Body, media.Local{Addr: addr, Port: 9}); err != nil {
			s.cfg.Logger.WarnContext(ctx, "emergency call without usable audio", slog.String("call_id", req.Header.Get("Call-ID")),
				slog.Any("error", err))

			return nil
		}
	}

	leg, err := s.open(ctx, addr, c)
	if err != nil {
		s.cfg.Logger.ErrorContext(ctx, "failed to open an RTP port", slog.Any("error", err))
		return nil
	}

	return leg
}

func (s *Service) open(ctx context.Context, addr netip.Addr, c *call) (*media.Leg, error) {
	data, control, err := s.cfg.Ports.Listen(addr)
	if err != nil {
		return nil, err
	}

	leg := media.NewLeg(data, control)
	leg.Start(context.WithoutCancel(ctx))

	now := uint64(time.Now().Unix())
	c.local = media.Local{Addr: addr, Port: leg.Local().Port(), Session: now, Version: now}

	return leg, nil
}

func (s *Service) ring(r *ua.Request, ringing ua.Reply, stop <-chan struct{}) {
	t := time.NewTicker(s.cfg.RingInterval)
	defer t.Stop()

	for {
		select {
		case <-stop:
			return
		case <-r.Done():
			return
		case <-t.C:
			if err := r.Progress(ringing); err != nil {
				return
			}
		}
	}
}

// RFC 3264 section 5.1
func (c *call) sdp() []byte {
	c.local.Version++
	c.offerSent = true

	_ = c.leg.Apply(media.Offered())

	return media.Offer(c.local)
}

// RFC 3264 section 6.1
// RFC 3311 section 5.2
func (c *call) answer(offer []byte) ([]byte, error) {
	if c.leg == nil {
		return nil, ErrNoVoice
	}

	l := c.local
	l.Version++

	answer, n, err := media.Answer(offer, l)
	if err != nil {
		return nil, err
	}

	if err := c.leg.Apply(n); err != nil {
		return nil, err
	}

	c.local = l

	return answer, nil
}

func (s *Service) Answer(ctx context.Context, id int64, by, offer string) (string, error) {
	c := s.lookup(id)
	if c == nil {
		return "", ErrNotActive
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	switch {
	case c.answeredBy != "" && c.answeredBy != by:
		return "", ErrAnswered
	case c.leg == nil:
		return "", ErrNoVoice
	}

	peer, answer, err := s.cfg.Browsers.Connect(ctx, offer, c.leg.Write)
	if err != nil {
		return "", err
	}

	if c.answeredBy == "" {
		if err := s.accept(ctx, c, by); err != nil {
			peer.Close()
			return "", err
		}
	}

	if c.peer != nil {
		c.peer.Close()
	}

	c.peer = peer
	c.leg.SetSink(peer.Write)

	go func() {
		<-peer.Done()

		c.mu.Lock()
		defer c.mu.Unlock()

		if c.peer == peer {
			c.peer = nil
			c.leg.SetSink(nil)
		}
	}()

	return answer, nil
}

// RFC 3261 section 13.3.1.4
// RFC 3264 section 5.1
func (s *Service) accept(ctx context.Context, c *call, by string) error {
	rp := ua.Reply{Code: 200}
	rp.Header.Set("Contact", c.contact.String())

	_, _, negotiated := c.r.Session().Negotiated()

	switch {
	case c.offered:
		offer, _, _ := c.r.Message().Content().Find("application/sdp")

		answer, err := c.answer(offer.Body)
		if err != nil {
			return err
		}

		rp.Bodies = []sip.BodyPart{sip.NewBodyPart("application/sdp", answer)}
	case !negotiated && !c.offerSent:
		rp.Bodies = []sip.BodyPart{sip.NewBodyPart("application/sdp", c.sdp())}
	}

	if err := s.cfg.Store.AnswerCall(context.WithoutCancel(ctx), c.id, by); err != nil {
		return err
	}

	c.stopRinging()

	if err := c.r.Respond(rp); err != nil {
		return err
	}

	c.answeredBy = by

	s.cfg.Logger.InfoContext(ctx, "emergency call answered", slog.Int64("call", c.id))
	s.cfg.Notifier.Notify()

	return nil
}

// RFC 3261 section 15.1.1
func (s *Service) HangUp(ctx context.Context, id int64, by string) error {
	c := s.lookup(id)
	if c == nil {
		return ErrNotActive
	}

	c.mu.Lock()
	answered, out, session := c.answeredBy != "", c.out, c.session
	c.mu.Unlock()

	if !answered {
		return ErrNotAnswered
	}

	s.cfg.Logger.InfoContext(ctx, "call taker hung up", slog.Int64("call", id), slog.String("by", by))

	switch {
	case !c.outgoing:
		return c.r.Session().Bye(context.WithoutCancel(ctx), ua.Change{}, nil)
	case session != nil:
		return session.Bye(context.WithoutCancel(ctx), ua.Change{}, nil)
	case out != nil:
		return out.Cancel(context.WithoutCancel(ctx), ua.Change{})
	}

	return ErrNotActive
}

func (s *Service) lookup(id int64) *call {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.active[id]
}

// RFC 3262 section 5
// RFC 3264 section 7
func (s *Service) answered(ctx context.Context, c *call, sdp []byte) {
	if c.leg == nil {
		return
	}

	n, err := media.Answered(sdp)
	if err == nil {
		err = c.leg.Apply(n)
	}

	if err != nil {
		s.cfg.Logger.WarnContext(ctx, "unusable SDP answer", slog.Int64("call", c.id), slog.Any("error", err))
	}
}

// TS 24.229 clause 5.1.6.10
// RFC 3311 section 5.2
// RFC 3264 section 8
func (s *Service) request(ctx context.Context, c *call, known []emergency.LocationSource, r *ua.Request,
) []emergency.LocationSource {
	req := r.Message()

	if req.Method == "UPDATE" {
		received, warnings := emergency.Locations(req)
		s.warn(ctx, req, warnings)

		if merged := emergency.Merge(known, received); len(merged) > len(known) {
			if err := s.cfg.Store.UpdateCallLocations(context.WithoutCancel(ctx), c.id, encode(merged)); err != nil {
				s.cfg.Logger.ErrorContext(ctx, "failed to store the location of a call", slog.Any("error", err))
			} else {
				known = merged

				s.cfg.Notifier.Notify()
			}
		}
	}

	offer, ok := r.Offer()
	if !ok || r.Refresh() {
		_ = r.RespondDefault()
		return known
	}

	c.mu.Lock()
	answer, err := c.answer(offer)
	c.mu.Unlock()

	if err != nil {
		s.cfg.Logger.WarnContext(ctx, "refused an SDP offer", slog.Int64("call", c.id), slog.Any("error", err))

		_ = r.Respond(c.incompatible())

		return known
	}

	_ = r.Respond(ua.Reply{Code: 200, Bodies: []sip.BodyPart{sip.NewBodyPart("application/sdp", answer)}})

	return known
}

// RFC 3261 section 20.43
// RFC 3311 section 5.2
func (c *call) incompatible() ua.Reply {
	rp := ua.Reply{Code: 488}
	rp.Header.Set("Warning", `305 `+c.contact.URI.HostPort()+` "Incompatible media format"`)

	return rp
}

// RFC 3261 section 9.2
func (s *Service) end(ctx context.Context, c *call, e ua.End) {
	s.mu.Lock()
	delete(s.active, c.id)
	s.mu.Unlock()

	c.mu.Lock()
	answered := c.answeredBy != ""

	c.stopRinging()
	c.close()
	c.mu.Unlock()

	state := db.CallEnded
	if !answered && (e.Cause == ua.EndCancelled || e.Cause == ua.EndBye && e.Remote) {
		state = db.CallAbandoned
	}

	if err := s.cfg.Store.EndCall(context.WithoutCancel(ctx), c.id, state, 0); err != nil {
		s.cfg.Logger.ErrorContext(ctx, "failed to end a call", slog.Any("error", err))
		return
	}

	s.total.WithLabelValues(c.trunk, state).Inc()
	s.cfg.Logger.InfoContext(ctx, "emergency call "+state, slog.Int64("call", c.id), slog.String("cause", e.Cause.String()))
	s.cfg.Notifier.Notify()
}

func (c *call) stopRinging() {
	c.silence.Do(func() { close(c.ringing) })
}

func (c *call) close() {
	if c.peer != nil {
		c.peer.Close()
		c.peer = nil
	}

	if c.leg != nil {
		c.leg.Close()
	}
}

func (s *Service) warn(ctx context.Context, req *sip.Request, warnings []string) {
	for _, w := range warnings {
		s.cfg.Logger.WarnContext(ctx, "unusable element in an emergency call", slog.String("call_id", req.Header.Get("Call-ID")),
			slog.String("detail", w))
	}
}

// RFC 3262 section 5
// RFC 3264 section 5.1
func (s *Service) ringingReply(req *sip.Request, c *call) ua.Reply {
	rp := ua.Reply{Code: 180}
	rp.Header.Set("Contact", c.contact.String())

	if !req.Header.HasOptionTag("Require", sip.OptionTag100rel) || c.offered {
		return rp
	}

	var sdp []byte

	if c.leg != nil {
		sdp = c.sdp()
	} else {
		sdp = refusal(c.contact)
	}

	rp.Bodies = []sip.BodyPart{sip.NewBodyPart("application/sdp", sdp)}

	return rp
}

func refusal(contact sip.Address) []byte {
	addr, network := contact.URI.Host, "IP4"
	if strings.Contains(addr, ":") {
		addr, network = strings.Trim(addr, "[]"), "IP6"
	}

	session := strconv.FormatInt(time.Now().Unix(), 10)

	return []byte("v=0\r\no=- " + session + " " + session + " IN " + network + " " + addr + "\r\ns=-\r\nc=IN " + network + " " +
		addr + "\r\nt=0 0\r\nm=audio 0 RTP/AVP 0\r\n")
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
