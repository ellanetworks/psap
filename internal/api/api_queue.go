package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/ellanetworks/psap/internal/db"
)

const (
	onlineGrace  = 45 * time.Second
	maxQueueText = 160
)

type queueStore interface {
	ListQueue(ctx context.Context) ([]db.QueueItem, error)
	GetQueueSettings(ctx context.Context) (db.QueueSettings, error)
	UpdateQueueSettings(ctx context.Context, s db.QueueSettings) error
	ListAllUsers(ctx context.Context) ([]db.User, error)
	ListLiveCalls(ctx context.Context) ([]db.Call, error)
	UpdateUserAvailability(ctx context.Context, id int64, available bool) error
}

type QueueItem struct {
	Kind         string `json:"kind"`
	IncidentID   string `json:"incident_id"`
	CallID       *int64 `json:"call_id"`
	TextID       *int64 `json:"text_id"`
	Number       string `json:"number"`
	Service      string `json:"service"`
	Text         string `json:"text"`
	Located      bool   `json:"located"`
	WaitingSince string `json:"waiting_since"`
}

type Queue struct {
	Version             uint64      `json:"version"`
	Now                 string      `json:"now"`
	WarningAfterSeconds int         `json:"warning_after_seconds"`
	Available           int         `json:"available"`
	Items               []QueueItem `json:"items"`
	Abandoned           []QueueItem `json:"abandoned"`
}

type QueueSettings struct {
	WarningAfterSeconds int `json:"warning_after_seconds"`
}

type AvailabilityParams struct {
	Available *bool `json:"available"`
}

type CallTakerCall struct {
	ID         int64  `json:"id"`
	IncidentID string `json:"incident_id"`
	Number     string `json:"number"`
}

type CallTaker struct {
	Email     string         `json:"email"`
	RoleID    db.Role        `json:"role_id"`
	Online    bool           `json:"online"`
	Available bool           `json:"available"`
	Call      *CallTakerCall `json:"call"`
}

type ListCallTakersResponse struct {
	Items []CallTaker `json:"items"`
}

type presence struct {
	mu    sync.Mutex
	users map[int64]*seen
}

type seen struct {
	active int
	last   time.Time
}

func newPresence() *presence {
	return &presence{users: map[int64]*seen{}}
}

func (p *presence) enter(id int64, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	s, ok := p.users[id]
	if !ok {
		s = &seen{}
		p.users[id] = s
	}

	was := s.active > 0 || now.Sub(s.last) < onlineGrace
	s.active++
	s.last = now

	return !was
}

func (p *presence) leave(id int64, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if s, ok := p.users[id]; ok {
		s.active--
		s.last = now
	}
}

func (a *auth) leave(id int64) {
	a.presence.leave(id, a.cfg.Now())

	time.AfterFunc(onlineGrace+time.Second, func() {
		if !a.presence.online(id, a.cfg.Now()) {
			a.cfg.notify()
		}
	})
}

func (p *presence) online(id int64, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	s, ok := p.users[id]

	return ok && (s.active > 0 || now.Sub(s.last) < onlineGrace)
}

func (a *auth) availableCallTakers(ctx context.Context) (int, error) {
	users, err := a.cfg.Queue.ListAllUsers(ctx)
	if err != nil {
		return 0, err
	}

	now := a.cfg.Now()
	n := 0

	for _, u := range users {
		if u.Available && allowed(u.Role, permHandleIncidents) && a.presence.online(u.ID, now) {
			n++
		}
	}

	return n, nil
}

func queueParams(r *http.Request) (version uint64, known bool, wait time.Duration, msg string) {
	q := r.URL.Query()

	if v := q.Get("version"); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			return 0, false, 0, "version must be a non-negative integer"
		}

		version, known = n, true
	}

	if v := q.Get("wait"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || time.Duration(n)*time.Second > maxWait {
			return 0, false, 0, fmt.Sprintf("wait must be between 0 and %d seconds", int(maxWait.Seconds()))
		}

		wait = time.Duration(n) * time.Second
	}

	return version, known, wait, ""
}

// NENA 57-750 section 3.1
func getQueue(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		version, known, wait, msg := queueParams(r)
		if msg != "" {
			writeError(r.Context(), w, http.StatusBadRequest, msg, nil, cfg.Logger)
			return
		}

		if p, _ := principalFrom(r.Context()); !p.APIToken {
			if a.presence.enter(p.UserID, cfg.Now()) {
				cfg.notify()
			}

			defer a.leave(p.UserID)
		}

		var (
			current uint64
			changed <-chan struct{}
		)

		if cfg.Messaging != nil {
			current, changed = cfg.Messaging.Notifier().Version()
		}

		if known && version == current && wait > 0 && changed != nil {
			deadline := time.NewTimer(wait)
			defer deadline.Stop()

			select {
			case <-changed:
			case <-deadline.C:
			case <-r.Context().Done():
				return
			}

			current, _ = cfg.Messaging.Notifier().Version()
		}

		resp, err := a.queue(r.Context(), current)
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to list the queue", err, cfg.Logger)
			return
		}

		writeResponse(r.Context(), w, resp, http.StatusOK, cfg.Logger)
	})
}

func (a *auth) queue(ctx context.Context, version uint64) (Queue, error) {
	items, err := a.cfg.Queue.ListQueue(ctx)
	if err != nil {
		return Queue{}, err
	}

	settings, err := a.cfg.Queue.GetQueueSettings(ctx)
	if err != nil {
		return Queue{}, err
	}

	available, err := a.availableCallTakers(ctx)
	if err != nil {
		return Queue{}, err
	}

	resp := Queue{
		Version: version, Now: formatTime(a.cfg.Now()), WarningAfterSeconds: settings.WarningAfterSeconds,
		Available: available, Items: []QueueItem{}, Abandoned: []QueueItem{},
	}

	for _, it := range items {
		out := QueueItem{
			Kind: it.Kind, IncidentID: it.IncidentURN, CallID: it.CallID, TextID: it.TextID, Number: it.Number,
			Service: it.Service, Text: truncate(it.Text, maxQueueText), Located: it.Located,
			WaitingSince: formatTime(it.WaitingSince),
		}

		if it.Kind == db.QueueAbandoned || it.Kind == db.QueueCutOff {
			resp.Abandoned = append(resp.Abandoned, out)
		} else {
			resp.Items = append(resp.Items, out)
		}
	}

	return resp, nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}

	return string(r[:n])
}

func getQueueSettings(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, err := cfg.Queue.GetQueueSettings(r.Context())
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to get the queue settings", err, cfg.Logger)
			return
		}

		writeResponse(r.Context(), w, QueueSettings{WarningAfterSeconds: s.WarningAfterSeconds}, http.StatusOK, cfg.Logger)
	})
}

// NENA 57-750 section 3.1
func updateQueueSettings(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p QueueSettings
		if !decodeBody(w, r, &p, cfg, maxSettingsBody) {
			return
		}

		if p.WarningAfterSeconds < 5 || p.WarningAfterSeconds > 300 {
			writeError(r.Context(), w, http.StatusBadRequest, "warning_after_seconds must be between 5 and 300", nil,
				cfg.Logger)

			return
		}

		if err := cfg.Queue.UpdateQueueSettings(r.Context(), db.QueueSettings{WarningAfterSeconds: p.WarningAfterSeconds}); err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to update the queue settings", err, cfg.Logger)
			return
		}

		a.audit(r, "update_queue_settings", principalEmail(r),
			fmt.Sprintf("Waiting too long after %d seconds", p.WarningAfterSeconds))
		cfg.notify()
		writeResponse(r.Context(), w, p, http.StatusOK, cfg.Logger)
	})
}

// NENA-REQ-001.1.2 section 2.6.1.4
func listCallTakers(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		users, err := cfg.Queue.ListAllUsers(r.Context())
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to list the call takers", err, cfg.Logger)
			return
		}

		live, err := cfg.Queue.ListLiveCalls(r.Context())
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to list the call takers", err, cfg.Logger)
			return
		}

		calls := map[string]*CallTakerCall{}

		for _, c := range live {
			taker := c.AnsweredBy
			if taker == "" {
				taker = c.PlacedBy
			}

			if taker != "" {
				calls[taker] = &CallTakerCall{ID: c.ID, IncidentID: c.IncidentURN, Number: c.Number}
			}
		}

		now := cfg.Now()
		resp := ListCallTakersResponse{Items: []CallTaker{}}

		for _, u := range users {
			if !allowed(u.Role, permHandleIncidents) {
				continue
			}

			resp.Items = append(resp.Items, CallTaker{
				Email: u.Email, RoleID: u.Role, Online: a.presence.online(u.ID, now), Available: u.Available,
				Call: calls[u.Email],
			})
		}

		writeResponse(r.Context(), w, resp, http.StatusOK, cfg.Logger)
	})
}

func updateMyAvailability(a *auth) http.Handler {
	return updateAvailability(a, myself(a.cfg))
}

func updateUserAvailability(a *auth) http.Handler {
	return updateAvailability(a, userOfPath(a.cfg))
}

// NENA 57-750 section 4.1
// NENA-STA-010.3f section 4.12.3.7
func updateAvailability(a *auth, owner tokenOwner) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p AvailabilityParams
		if !decodeBody(w, r, &p, cfg, maxSettingsBody) {
			return
		}

		if p.Available == nil {
			writeError(r.Context(), w, http.StatusBadRequest, "available is required", nil, cfg.Logger)
			return
		}

		u, ok := owner(w, r)
		if !ok {
			return
		}

		err := cfg.Queue.UpdateUserAvailability(r.Context(), u.ID, *p.Available)
		if errors.Is(err, db.ErrNotFound) {
			writeError(r.Context(), w, http.StatusNotFound, "User not found", nil, cfg.Logger)
			return
		}

		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to update the availability", err, cfg.Logger)
			return
		}

		state := "Not Available"
		if *p.Available {
			state = "Available"
		}

		a.audit(r, "update_availability", principalEmail(r), fmt.Sprintf("User %s set to %s", u.Email, state))
		cfg.notify()

		u.Available = *p.Available
		writeResponse(r.Context(), w, userResponse(u), http.StatusOK, cfg.Logger)
	})
}

func (a *auth) waiting(r *http.Request) []db.QueueItem {
	if a.cfg.Queue == nil {
		return nil
	}

	items, err := a.cfg.Queue.ListQueue(r.Context())
	if err != nil {
		a.cfg.Logger.WarnContext(r.Context(), "failed to list the queue", slog.Any("error", err))
		return nil
	}

	return items
}

// NENA 57-750 section 4.1
func (a *auth) auditOutOfOrder(r *http.Request, by string, items []db.QueueItem, taken func(db.QueueItem) bool, what string) {
	var took *db.QueueItem

	for i := range items {
		if taken(items[i]) {
			took = &items[i]
			break
		}
	}

	if took == nil {
		return
	}

	for _, it := range items {
		if (it.Kind == db.QueueCall || it.Kind == db.QueueText) && it.IncidentID != took.IncidentID &&
			it.WaitingSince.Before(took.WaitingSince) {
			a.audit(r, "answer_out_of_order", by, fmt.Sprintf("%s while incident %s waited longer", what, it.IncidentURN))
			return
		}
	}
}
