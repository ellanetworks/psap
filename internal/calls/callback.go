package calls

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"time"

	"github.com/ellanetworks/ims/sip"
	"github.com/ellanetworks/ims/sip/ua"
	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/media"
	"github.com/ellanetworks/psap/internal/sipua"
)

var ErrNoCallback = errors.New("calls: the call has no number to call back")

type placement struct {
	incident   int64
	callbackOf *int64
	trunk      string
	number     string
}

// TS 23.167 clause 7.5.2
// ETSI TS 103 479 clause 6.1.2.5
func (s *Service) Callback(ctx context.Context, id int64, by, offer string) (int64, string, error) {
	orig, err := s.cfg.Store.GetCall(ctx, id)
	if err != nil {
		return 0, "", err
	}

	if orig.Live() {
		return 0, "", ErrNotOver
	}

	number, ok := sipua.GlobalNumber(orig.Number)
	if !ok {
		return 0, "", ErrNoCallback
	}

	return s.place(ctx, placement{incident: orig.IncidentID, callbackOf: &orig.ID, trunk: orig.Trunk, number: number}, by,
		offer)
}

// ETSI TS 103 479 clause 6.1.2.5
func (s *Service) Call(ctx context.Context, incident int64, trunk, number, by, offer string) (int64, string, error) {
	n, ok := sipua.GlobalNumber(number)
	if !ok {
		return 0, "", ErrNoCallback
	}

	if trunk == "" {
		return 0, "", sipua.ErrNoCallbackTrunk
	}

	return s.place(ctx, placement{incident: incident, trunk: trunk, number: n}, by, offer)
}

func (s *Service) place(ctx context.Context, p placement, by, offer string) (int64, string, error) {
	if s.cfg.Browsers == nil || s.dialer == nil {
		return 0, "", ErrNoVoice
	}

	if err := s.dialer.Callable(p.trunk); err != nil {
		return 0, "", err
	}

	c := &call{trunk: p.trunk, outgoing: true, ringing: make(chan struct{}), answeredBy: by}

	var leg *media.Leg

	peer, answer, err := s.cfg.Browsers.Connect(ctx, offer, func(pcm []int16) {
		if l := c.media(); l != nil {
			l.Write(pcm)
		}
	})
	if err != nil {
		return 0, "", err
	}

	callID := sip.NewTag()

	stored, err := s.cfg.Store.InsertCall(context.WithoutCancel(ctx), db.Call{
		IncidentID: p.incident, CallID: callID, Direction: db.DirectionOut, CallbackOf: p.callbackOf, Trunk: p.trunk,
		Number: p.number, PlacedBy: by,
	})
	if err != nil {
		peer.Close()
		return 0, "", err
	}

	c.id = stored.ID

	s.mu.Lock()
	s.active[c.id] = c
	s.mu.Unlock()

	out, err := s.dialer.Call(context.WithoutCancel(ctx), sipua.Dial{
		Trunk: p.trunk, Number: p.number, CallID: callID,
		Offer: func(local netip.Addr) ([]byte, error) {
			l, err := s.open(ctx, local, c)
			if err != nil {
				return nil, err
			}

			c.mu.Lock()
			defer c.mu.Unlock()

			leg, c.leg = l, l
			c.peer = peer
			l.SetSink(peer.Write)

			return c.sdp(), nil
		},
		Handler: s.callbackHandler(c),
	})
	if err != nil {
		s.finished(ctx, c, db.CallFailed, 0)
		peer.Close()

		return 0, "", err
	}

	c.mu.Lock()
	c.out = out
	c.mu.Unlock()

	go s.watch(c, peer, leg)
	go s.giveUp(context.WithoutCancel(ctx), c, out)

	s.cfg.Logger.InfoContext(ctx, "callback placed", slog.Int64("call", c.id), slog.Int64("incident", p.incident),
		slog.String("trunk", p.trunk))
	s.cfg.Notifier.Notify()

	return c.id, answer, nil
}

func (c *call) media() *media.Leg {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.leg
}

func (s *Service) watch(c *call, peer *media.Peer, leg *media.Leg) {
	<-peer.Done()

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.peer == peer {
		c.peer = nil

		if leg != nil {
			leg.SetSink(nil)
		}
	}
}

// RFC 3261 section 9.1
func (s *Service) giveUp(ctx context.Context, c *call, out *ua.Outgoing) {
	t := time.NewTimer(s.cfg.CallbackTimeout)
	defer t.Stop()

	select {
	case <-c.ringing:
	case <-t.C:
		_ = out.Cancel(ctx, ua.Change{})
	}
}

func (s *Service) callbackHandler(c *call) ua.Handler {
	return ua.Handler{
		Answer: func(ctx context.Context, _ *ua.Session, sdp []byte) {
			s.answered(ctx, c, sdp)
		},
		Established: func(ctx context.Context, session *ua.Session, _ sip.Message) {
			s.connected(ctx, c, session)
		},
		Request: func(ctx context.Context, _ *ua.Session, r *ua.Request) {
			s.request(ctx, c, nil, r)
		},
		Ended: func(ctx context.Context, _ *ua.Session, e ua.End) {
			state := db.CallUnanswered

			c.mu.Lock()
			if c.session != nil {
				state = db.CallEnded
			}
			c.mu.Unlock()

			s.finished(ctx, c, state, 0)
		},
		Failed: func(ctx context.Context, _ *ua.Outgoing, res *sip.Response, _ error) {
			state, code := db.CallFailed, 0

			if res != nil {
				code = res.StatusCode
				state = outcome(code)
			}

			s.finished(ctx, c, state, code)
		},
	}
}

// RFC 3261 section 21.4.18
// RFC 3261 section 21.4.24
// RFC 3261 section 21.4.26
// RFC 3261 section 21.6.2
// RFC 3261 section 21.6.4
func outcome(code int) string {
	switch code {
	case 408, 480, 486, 487, 600, 603:
		return db.CallUnanswered
	}

	return db.CallFailed
}

func (s *Service) connected(ctx context.Context, c *call, session *ua.Session) {
	c.mu.Lock()
	c.session = session
	c.mu.Unlock()

	c.stopRinging()

	if err := s.cfg.Store.ConnectCall(context.WithoutCancel(ctx), c.id); err != nil {
		s.cfg.Logger.ErrorContext(ctx, "failed to store an answered callback", slog.Int64("call", c.id), slog.Any("error", err))
		return
	}

	s.cfg.Logger.InfoContext(ctx, "callback answered", slog.Int64("call", c.id))
	s.cfg.Notifier.Notify()
}

func (s *Service) finished(ctx context.Context, c *call, state string, code int) {
	c.finish.Do(func() {
		s.mu.Lock()
		delete(s.active, c.id)
		s.mu.Unlock()

		c.mu.Lock()
		c.stopRinging()
		c.close()
		c.mu.Unlock()

		if err := s.cfg.Store.EndCall(context.WithoutCancel(ctx), c.id, state, code); err != nil {
			s.cfg.Logger.ErrorContext(ctx, "failed to end a callback", slog.Int64("call", c.id), slog.Any("error", err))
			return
		}

		s.callbacks.WithLabelValues(c.trunk, state).Inc()
		s.cfg.Logger.InfoContext(ctx, "callback "+state, slog.Int64("call", c.id), slog.Int("code", code))
		s.cfg.Notifier.Notify()
	})
}
