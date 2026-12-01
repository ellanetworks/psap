package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/emergency"
)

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
	ID        int64                      `json:"id"`
	Trunk     string                     `json:"trunk"`
	Service   string                     `json:"service"`
	Callback  string                     `json:"callback"`
	State     string                     `json:"state"`
	Locations []emergency.LocationSource `json:"locations"`
	CreatedAt time.Time                  `json:"created_at"`
	UpdatedAt time.Time                  `json:"updated_at"`
	EndedAt   *time.Time                 `json:"ended_at"`
}

type ListCallsResponse struct {
	Items []Call `json:"items"`
}

func callResponse(c db.Call) Call {
	locations := []emergency.LocationSource{}
	_ = json.Unmarshal([]byte(c.Locations), &locations)

	return Call{
		ID: c.ID, Trunk: c.Trunk, Service: c.Service, Callback: c.Callback, State: c.State, Locations: locations,
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt, EndedAt: c.EndedAt,
	}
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
