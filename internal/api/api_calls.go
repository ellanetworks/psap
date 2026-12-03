package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ellanetworks/psap/internal/calls"
	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/emergency"
	"github.com/ellanetworks/psap/internal/media"
	"github.com/ellanetworks/psap/internal/sipua"
)

const maxSDPBody = 64 << 10

type Voice interface {
	Answer(ctx context.Context, id int64, by, offer string) (string, error)
	HangUp(ctx context.Context, id int64, by string) error
	Callback(ctx context.Context, id int64, by, offer string) (int64, string, error)
}

type SessionDescription struct {
	SDP string `json:"sdp"`
}

type Callback struct {
	ID  int64  `json:"id"`
	SDP string `json:"sdp"`
}

type callStore interface {
	ListCalls(ctx context.Context, f db.CallFilter) ([]db.Call, error)
	GetCall(ctx context.Context, id int64) (db.Call, error)
	CountCalls(ctx context.Context, since time.Time) (db.CallCounts, error)
	GetCallRetention(ctx context.Context) (db.CallRetention, error)
	UpdateCallRetention(ctx context.Context, r db.CallRetention) error
}

type CallCounts struct {
	Since     time.Time `json:"since"`
	Received  int       `json:"received"`
	Ringing   int       `json:"ringing"`
	Abandoned int       `json:"abandoned"`
}

type Call struct {
	ID         int64                      `json:"id"`
	Direction  string                     `json:"direction"`
	CallbackOf *int64                     `json:"callback_of"`
	PlacedBy   *string                    `json:"placed_by"`
	EndCode    *int                       `json:"end_code"`
	Trunk      string                     `json:"trunk"`
	Service    string                     `json:"service"`
	Callback   string                     `json:"callback"`
	State      string                     `json:"state"`
	Locations  []emergency.LocationSource `json:"locations"`
	AnsweredBy *string                    `json:"answered_by"`
	AnsweredAt *time.Time                 `json:"answered_at"`
	CreatedAt  time.Time                  `json:"created_at"`
	UpdatedAt  time.Time                  `json:"updated_at"`
	EndedAt    *time.Time                 `json:"ended_at"`
}

type ListCallsResponse struct {
	Items []Call `json:"items"`
}

func callResponse(c db.Call) Call {
	locations := []emergency.LocationSource{}
	_ = json.Unmarshal([]byte(c.Locations), &locations)

	out := Call{
		ID: c.ID, Direction: c.Direction, CallbackOf: c.CallbackOf, Trunk: c.Trunk, Service: c.Service, Callback: c.Callback, State: c.State, Locations: locations,
		AnsweredAt: c.AnsweredAt, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt, EndedAt: c.EndedAt,
	}

	if c.AnsweredBy != "" {
		out.AnsweredBy = &c.AnsweredBy
	}

	if c.PlacedBy != "" {
		out.PlacedBy = &c.PlacedBy
	}

	if c.EndCode > 0 {
		out.EndCode = &c.EndCode
	}

	return out
}

func listCalls(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		f := db.CallFilter{Limit: 100}

		var (
			wait time.Duration
			msg  string
		)

		switch q.Get("order") {
		case "", "asc":
		case "desc":
			f.Newest = true
		default:
			msg = "order must be asc or desc"
		}

		if v := q.Get("after"); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 0 {
				msg = "after must be a call ID"
			}

			f.After = n
		}

		if v := q.Get("limit"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > maxTextLimit {
				msg = fmt.Sprintf("limit must be between 1 and %d", maxTextLimit)
			}

			f.Limit = n
		}

		if v := q.Get("wait"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || time.Duration(n)*time.Second > maxWait {
				msg = fmt.Sprintf("wait must be between 0 and %d seconds", int(maxWait.Seconds()))
			}

			wait = time.Duration(n) * time.Second
		}

		if msg != "" {
			writeError(r.Context(), w, http.StatusBadRequest, msg, nil, cfg.Logger)
			return
		}

		deadline := time.NewTimer(wait)
		defer deadline.Stop()

		for {
			var changed <-chan struct{}
			if cfg.Messaging != nil {
				changed = cfg.Messaging.Notifier().Changed()
			}

			list, err := cfg.Calls.ListCalls(r.Context(), f)
			if err != nil {
				writeError(r.Context(), w, http.StatusInternalServerError, "Failed to list the calls", err, cfg.Logger)
				return
			}

			if len(list) > 0 || wait == 0 || changed == nil {
				resp := ListCallsResponse{Items: make([]Call, 0, len(list))}
				for _, c := range list {
					resp.Items = append(resp.Items, callResponse(c))
				}

				writeResponse(r.Context(), w, resp, http.StatusOK, cfg.Logger)

				return
			}

			select {
			case <-changed:
			case <-deadline.C:
				wait = 0
			case <-r.Context().Done():
				return
			}
		}
	})
}

func countCalls(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		since := cfg.Now().Add(-24 * time.Hour)

		if v := r.URL.Query().Get("since"); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				writeError(r.Context(), w, http.StatusBadRequest, "since must be an RFC 3339 time", err, cfg.Logger)
				return
			}

			since = t
		}

		c, err := cfg.Calls.CountCalls(r.Context(), since)
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to count the calls", err, cfg.Logger)
			return
		}

		writeResponse(r.Context(), w, CallCounts{
			Since: since.UTC(), Received: c.Received, Ringing: c.Ringing,
			Abandoned: c.Abandoned,
		}, http.StatusOK, cfg.Logger)
	})
}

func getCallRetention(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ret, err := cfg.Calls.GetCallRetention(r.Context())
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to get the call retention", err, cfg.Logger)
			return
		}

		writeResponse(r.Context(), w, Retention(ret), http.StatusOK, cfg.Logger)
	})
}

func updateCallRetention(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p Retention
		if !decodeBody(w, r, &p, cfg, maxSettingsBody) {
			return
		}

		if msg := p.invalid(); msg != "" {
			writeError(r.Context(), w, http.StatusBadRequest, msg, nil, cfg.Logger)
			return
		}

		if err := cfg.Calls.UpdateCallRetention(r.Context(), db.CallRetention(p)); err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to update the call retention", err, cfg.Logger)
			return
		}

		a.audit(r, "update_call_retention", principalEmail(r), fmt.Sprintf("Call retention set to %d days", p.MaxAgeDays))
		writeResponse(r.Context(), w, p, http.StatusOK, cfg.Logger)
	})
}

func getCall(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			writeError(r.Context(), w, http.StatusNotFound, "Call not found", err, cfg.Logger)
			return
		}

		c, err := cfg.Calls.GetCall(r.Context(), id)
		if errors.Is(err, db.ErrNotFound) {
			writeError(r.Context(), w, http.StatusNotFound, "Call not found", err, cfg.Logger)
			return
		}

		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to get the call", err, cfg.Logger)
			return
		}

		writeResponse(r.Context(), w, callResponse(c), http.StatusOK, cfg.Logger)
	})
}

func callOf(w http.ResponseWriter, r *http.Request, cfg Config) (db.Call, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(r.Context(), w, http.StatusNotFound, "Call not found", err, cfg.Logger)
		return db.Call{}, false
	}

	c, err := cfg.Calls.GetCall(r.Context(), id)
	if errors.Is(err, db.ErrNotFound) {
		writeError(r.Context(), w, http.StatusNotFound, "Call not found", err, cfg.Logger)
		return db.Call{}, false
	}

	if err != nil {
		writeError(r.Context(), w, http.StatusInternalServerError, "Failed to get the call", err, cfg.Logger)
		return db.Call{}, false
	}

	return c, true
}

func voiceError(w http.ResponseWriter, r *http.Request, cfg Config, err error) {
	status, msg := http.StatusInternalServerError, "Failed to connect the call"

	switch {
	case errors.Is(err, calls.ErrNotActive):
		status, msg = http.StatusConflict, "The call is not in progress"
	case errors.Is(err, calls.ErrAnswered):
		status, msg = http.StatusConflict, "Another call taker answered the call"
	case errors.Is(err, calls.ErrNotAnswered):
		status, msg = http.StatusConflict, "The call is not answered"
	case errors.Is(err, calls.ErrNoVoice):
		status, msg = http.StatusConflict, "The call has no audio stream the PSAP supports"
	case errors.Is(err, calls.ErrNotOver):
		status, msg = http.StatusConflict, "The call is still in progress"
	case errors.Is(err, calls.ErrNoCallback):
		status, msg = http.StatusConflict, "The call has no number to call back"
	case errors.Is(err, sipua.ErrNoCallbackTrunk):
		status, msg = http.StatusConflict, "The SIP trunk of the call is gone or disabled"
	case errors.Is(err, sipua.ErrNoCallbackURI):
		status, msg = http.StatusConflict, "The SIP trunk of the call has no callback URI"
	case errors.Is(err, db.ErrNotFound):
		status, msg = http.StatusNotFound, "Call not found"
	case errors.Is(err, media.ErrBrowserOffer):
		status, msg = http.StatusBadRequest, "sdp must be a WebRTC audio offer with PCMU"
	}

	writeError(r.Context(), w, status, msg, err, cfg.Logger)
}

func answerCall(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, ok := callOf(w, r, cfg)
		if !ok {
			return
		}

		var p SessionDescription
		if !decodeBody(w, r, &p, cfg, maxSDPBody) {
			return
		}

		if p.SDP == "" {
			writeError(r.Context(), w, http.StatusBadRequest, "sdp is required", nil, cfg.Logger)
			return
		}

		if cfg.Voice == nil {
			voiceError(w, r, cfg, calls.ErrNotActive)
			return
		}

		by := principalEmail(r)

		answer, err := cfg.Voice.Answer(r.Context(), c.ID, by, p.SDP)
		if err != nil {
			voiceError(w, r, cfg, err)
			return
		}

		a.audit(r, "answer_call", by, fmt.Sprintf("Call %d answered", c.ID))
		writeResponse(r.Context(), w, SessionDescription{SDP: answer}, http.StatusOK, cfg.Logger)
	})
}

func hangUpCall(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, ok := callOf(w, r, cfg)
		if !ok {
			return
		}

		if cfg.Voice == nil {
			voiceError(w, r, cfg, calls.ErrNotActive)
			return
		}

		by := principalEmail(r)

		if err := cfg.Voice.HangUp(r.Context(), c.ID, by); err != nil {
			voiceError(w, r, cfg, err)
			return
		}

		a.audit(r, "hang_up_call", by, fmt.Sprintf("Call %d hung up", c.ID))
		w.WriteHeader(http.StatusNoContent)
	})
}

const amlMargin = time.Minute

// RFC 3966 section 5.1.1
func callerMSISDN(callback string) string {
	n := strings.TrimPrefix(callback, "+")

	n = strings.Map(func(r rune) rune {
		if strings.ContainsRune("-.()", r) {
			return -1
		}

		return r
	}, n)

	if n == "" || strings.Trim(n, "0123456789") != "" {
		return ""
	}

	return n
}

// ETSI TS 103 625 clause 5.3
func listCallAML(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, ok := callOf(w, r, cfg)
		if !ok {
			return
		}

		items := []AMLReport{}

		msisdn := callerMSISDN(c.Callback)
		if msisdn == "" {
			writeResponse(r.Context(), w, ListAMLReportsResponse{Items: items}, http.StatusOK, cfg.Logger)
			return
		}

		until := time.Now()
		if c.EndedAt != nil {
			until = *c.EndedAt
		}

		reports, err := cfg.AML.ListAMLReports(r.Context(), db.AMLFilter{
			MSISDN: msisdn, Since: c.CreatedAt.Add(-amlMargin), Until: until.Add(amlMargin), Limit: maxTextLimit,
		})
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to list the call's AML reports", err, cfg.Logger)
			return
		}

		for _, rep := range reports {
			items = append(items, amlResponse(rep))
		}

		writeResponse(r.Context(), w, ListAMLReportsResponse{Items: items}, http.StatusOK, cfg.Logger)
	})
}

func callBack(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, ok := callOf(w, r, cfg)
		if !ok {
			return
		}

		var p SessionDescription
		if !decodeBody(w, r, &p, cfg, maxSDPBody) {
			return
		}

		if p.SDP == "" {
			writeError(r.Context(), w, http.StatusBadRequest, "sdp is required", nil, cfg.Logger)
			return
		}

		if cfg.Voice == nil {
			voiceError(w, r, cfg, calls.ErrNoVoice)
			return
		}

		by := principalEmail(r)

		id, answer, err := cfg.Voice.Callback(r.Context(), c.ID, by, p.SDP)
		if err != nil {
			voiceError(w, r, cfg, err)
			return
		}

		a.audit(r, "call_back", by, fmt.Sprintf("Call %d called back as call %d", c.ID, id))
		writeResponse(r.Context(), w, Callback{ID: id, SDP: answer}, http.StatusCreated, cfg.Logger)
	})
}
