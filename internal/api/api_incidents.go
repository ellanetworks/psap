package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ellanetworks/psap/internal/calls"
	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/emergency"
	"github.com/ellanetworks/psap/internal/sipua"
)

const (
	MaxRetentionDays = 3650
	maxSettingsBody  = 4 << 10
	maxIncidentBody  = 4 << 10
	maxQueryLength   = 200
)

type incidentStore interface {
	CreateIncident(ctx context.Context, urn, number string) (db.Incident, error)
	GetIncident(ctx context.Context, id int64) (db.Incident, error)
	GetIncidentTrunk(ctx context.Context, id int64) (db.IncidentTrunk, error)
	GetIncidentByURN(ctx context.Context, urn string) (db.Incident, error)
	ListIncidents(ctx context.Context, f db.IncidentFilter) ([]db.Incident, error)
	CloseIncident(ctx context.Context, id int64, by, disposition, note string) error
	ReopenIncident(ctx context.Context, id int64, by string) error
	SetIncidentType(ctx context.Context, id int64, code, by string) error
	ListIncidentEntries(ctx context.Context, id int64) ([]db.Entry, error)
	MergeIncident(ctx context.Context, id, with int64, by string) (int64, error)
	AddIncidentNote(ctx context.Context, incident int64, author, text string) (db.Note, error)
	SetIncidentLocation(ctx context.Context, id int64, location json.RawMessage, by string) error
	ListIncidentNotes(ctx context.Context, incident int64) ([]db.Note, error)
	CountIncidents(ctx context.Context) (db.IncidentCounts, error)
	DeleteIncidents(ctx context.Context, before time.Time) (int64, error)
	GetRetention(ctx context.Context) (db.Retention, error)
	UpdateRetention(ctx context.Context, r db.Retention) error
}

type Incident struct {
	ID             string             `json:"id"`
	State          string             `json:"state"`
	MergedInto     *string            `json:"merged_into"`
	ClosedBy       *string            `json:"closed_by"`
	Numbers        []string           `json:"numbers"`
	Calls          int                `json:"calls"`
	Texts          int                `json:"texts"`
	Ringing        bool               `json:"ringing"`
	Live           bool               `json:"live"`
	LastCall       *string            `json:"last_call"`
	CreatedAt      time.Time          `json:"created_at"`
	UpdatedAt      time.Time          `json:"updated_at"`
	LastActivityAt time.Time          `json:"last_activity_at"`
	ClosedAt       *time.Time         `json:"closed_at"`
	Location       *EmergencyLocation `json:"location"`
	CallerLocation *CallerLocation    `json:"caller_location"`
	Type           *string            `json:"type"`
	TypeLabel      *string            `json:"type_label"`
	Disposition    *string            `json:"disposition"`
	DispLabel      *string            `json:"disposition_label"`
}

type ListIncidentsResponse struct {
	Items []Incident `json:"items"`
}

type IncidentCounts struct {
	Open   int `json:"open"`
	Active int `json:"active"`
}

type CreateIncidentParams struct {
	Number string `json:"number"`
}

type CallParams struct {
	Number string `json:"number"`
	SDP    string `json:"sdp"`
}

type MergeIncidentParams struct {
	With string `json:"with"`
}

type Retention struct {
	MaxAgeDays int `json:"max_age_days"`
}

func (p Retention) invalid() string {
	if p.MaxAgeDays < 1 || p.MaxAgeDays > MaxRetentionDays {
		return fmt.Sprintf("max_age_days must be between 1 and %d", MaxRetentionDays)
	}

	return ""
}

func incidentResponse(i db.Incident) Incident {
	out := Incident{
		ID: i.URN, State: i.State, Numbers: i.Numbers, Calls: i.Calls, Texts: i.Texts,
		Ringing: i.Ringing, Live: i.Live, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt, LastActivityAt: i.LastAt,
		ClosedAt: i.ClosedAt, Location: emergencyLocationResponse(i.Location), CallerLocation: callerLocationResponse(i.Caller),
	}

	if i.ClosedBy != "" {
		out.ClosedBy = &i.ClosedBy
	}

	if i.MergedURN != "" {
		out.MergedInto = &i.MergedURN
	}

	if i.LastCall != "" {
		out.LastCall = &i.LastCall
	}

	if label, ok := emergency.TypeLabel(i.Type); ok {
		out.Type, out.TypeLabel = &i.Type, &label
	}

	if label, ok := emergency.DispositionLabel(i.Dispose); ok {
		out.Disposition, out.DispLabel = &i.Dispose, &label
	}

	return out
}

func incidentParam(w http.ResponseWriter, r *http.Request, cfg Config) (int64, bool) {
	urn := r.URL.Query().Get("incident")
	if urn == "" {
		return 0, true
	}

	i, err := cfg.Incidents.GetIncidentByURN(r.Context(), urn)
	if errors.Is(err, db.ErrNotFound) {
		return -1, true
	}

	if err != nil {
		writeError(r.Context(), w, http.StatusInternalServerError, "Failed to get the incident", err, cfg.Logger)
		return 0, false
	}

	return i.ID, true
}

func incidentFilter(r *http.Request) (db.IncidentFilter, time.Duration, string) {
	q := r.URL.Query()
	f := db.IncidentFilter{State: q.Get("state"), Number: q.Get("number"), Query: q.Get("q"), Limit: 100}

	switch f.State {
	case "", db.IncidentOpen, db.IncidentClosed, db.IncidentMerged:
	default:
		return f, 0, "state must be open, closed or merged"
	}

	if len(f.Query) > maxQueryLength {
		return f, 0, fmt.Sprintf("q must be at most %d characters", maxQueryLength)
	}

	for _, b := range []struct {
		name string
		at   *time.Time
	}{{"start", &f.Start}, {"end", &f.End}} {
		if v := q.Get(b.name); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				return f, 0, b.name + " must be an RFC 3339 time"
			}

			*b.at = t
		}
	}

	if !f.Start.IsZero() && !f.End.IsZero() && f.End.Before(f.Start) {
		return f, 0, "end must not be before start"
	}

	switch q.Get("order") {
	case "", "asc":
	case "desc":
		f.Newest = true
	default:
		return f, 0, "order must be asc or desc"
	}

	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxTextLimit {
			return f, 0, fmt.Sprintf("limit must be between 1 and %d", maxTextLimit)
		}

		f.Limit = n
	}

	var wait time.Duration

	if v := q.Get("wait"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || time.Duration(n)*time.Second > maxWait {
			return f, 0, fmt.Sprintf("wait must be between 0 and %d seconds", int(maxWait.Seconds()))
		}

		wait = time.Duration(n) * time.Second
	}

	return f, wait, ""
}

func listIncidents(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, wait, msg := incidentFilter(r)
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

			list, err := cfg.Incidents.ListIncidents(r.Context(), f)
			if err != nil {
				writeError(r.Context(), w, http.StatusInternalServerError, "Failed to list the incidents", err, cfg.Logger)
				return
			}

			if len(list) > 0 || wait == 0 || changed == nil {
				resp := ListIncidentsResponse{Items: make([]Incident, 0, len(list))}
				for _, i := range list {
					resp.Items = append(resp.Items, incidentResponse(i))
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

func incidentOf(w http.ResponseWriter, r *http.Request, cfg Config) (db.Incident, bool) {
	i, err := cfg.Incidents.GetIncidentByURN(r.Context(), r.PathValue("id"))
	if errors.Is(err, db.ErrNotFound) {
		writeError(r.Context(), w, http.StatusNotFound, "Incident not found", err, cfg.Logger)
		return db.Incident{}, false
	}

	if err != nil {
		writeError(r.Context(), w, http.StatusInternalServerError, "Failed to get the incident", err, cfg.Logger)
		return db.Incident{}, false
	}

	return i, true
}

func getIncident(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if i, ok := incidentOf(w, r, cfg); ok {
			writeResponse(r.Context(), w, incidentResponse(i), http.StatusOK, cfg.Logger)
		}
	})
}

func incidentError(w http.ResponseWriter, r *http.Request, cfg Config, what string, err error) {
	status, msg := http.StatusInternalServerError, "Failed to "+what+" the incident"

	switch {
	case errors.Is(err, db.ErrNotFound):
		status, msg = http.StatusNotFound, "Incident not found"
	case errors.Is(err, db.ErrIncidentClosed):
		status, msg = http.StatusConflict, "The incident is closed"
	case errors.Is(err, db.ErrIncidentLive):
		status, msg = http.StatusConflict, "The incident has a call in progress"
	case errors.Is(err, db.ErrIncidentOpen):
		status, msg = http.StatusConflict, "The incident is open"
	case errors.Is(err, db.ErrIncidentMerged):
		status, msg = http.StatusConflict, "The incident was merged into another"
	case errors.Is(err, db.ErrSameIncident):
		status, msg = http.StatusBadRequest, "into must be another incident"
	}

	writeError(r.Context(), w, status, msg, err, cfg.Logger)
}

func closeIncident(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i, ok := incidentOf(w, r, cfg)
		if !ok {
			return
		}

		var p CloseIncidentParams
		if !decodeBody(w, r, &p, cfg, maxNoteBody) {
			return
		}

		note := strings.TrimSpace(p.Note)

		if msg := p.invalid(note); msg != "" {
			writeError(r.Context(), w, http.StatusBadRequest, msg, nil, cfg.Logger)
			return
		}

		by := principalEmail(r)

		if err := cfg.Incidents.CloseIncident(r.Context(), i.ID, by, p.Disposition, note); err != nil {
			incidentError(w, r, cfg, "close", err)
			return
		}

		a.audit(r, "close_incident", by, fmt.Sprintf("Incident %s closed: %s", i.URN, p.Disposition))
		cfg.notify()

		if i, ok = incidentOf(w, r, cfg); ok {
			writeResponse(r.Context(), w, incidentResponse(i), http.StatusOK, cfg.Logger)
		}
	})
}

func createIncident(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p CreateIncidentParams
		if !decodeBody(w, r, &p, cfg, maxIncidentBody) {
			return
		}

		number := ""

		if p.Number != "" {
			n, ok := sipua.GlobalNumber(p.Number)
			if !ok {
				writeError(r.Context(), w, http.StatusBadRequest,
					"number must be a number in international format, such as +16135550100", nil, cfg.Logger)

				return
			}

			number = n
		}

		i, err := cfg.Incidents.CreateIncident(r.Context(), emergency.NewIncidentURN(cfg.ElementID, cfg.Now()), number)
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to create the incident", err, cfg.Logger)
			return
		}

		a.audit(r, "create_incident", principalEmail(r), fmt.Sprintf("Incident %s created", i.URN))
		cfg.notify()
		writeResponse(r.Context(), w, incidentResponse(i), http.StatusCreated, cfg.Logger)
	})
}

// ETSI TS 103 479 clause 6.1.2.5
func callFromIncident(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i, ok := incidentOf(w, r, cfg)
		if !ok {
			return
		}

		var p CallParams
		if !decodeBody(w, r, &p, cfg, maxSDPBody) {
			return
		}

		if p.SDP == "" {
			writeError(r.Context(), w, http.StatusBadRequest, "sdp is required", nil, cfg.Logger)
			return
		}

		if _, ok := sipua.GlobalNumber(p.Number); !ok {
			writeError(r.Context(), w, http.StatusBadRequest,
				"number must be a number in international format, such as +16135550100", nil, cfg.Logger)

			return
		}

		if cfg.Voice == nil {
			voiceError(w, r, cfg, calls.ErrNoVoice)
			return
		}

		trunk, err := cfg.Incidents.GetIncidentTrunk(r.Context(), i.ID)
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to find a SIP trunk", err, cfg.Logger)
			return
		}

		if trunk.Name == "" {
			voiceError(w, r, cfg, sipua.ErrNoCallbackTrunk)
			return
		}

		by := principalEmail(r)

		id, answer, err := cfg.Voice.Call(r.Context(), i.ID, trunk.Name, p.Number, by, p.SDP)
		if err != nil {
			voiceError(w, r, cfg, err)
			return
		}

		a.audit(r, "place_call", by, fmt.Sprintf("Call %d placed to %s in incident %s", id, p.Number, i.URN))
		writeResponse(r.Context(), w, Callback{ID: id, SDP: answer}, http.StatusCreated, cfg.Logger)
	})
}

func reopenIncident(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i, ok := incidentOf(w, r, cfg)
		if !ok {
			return
		}

		by := principalEmail(r)

		if err := cfg.Incidents.ReopenIncident(r.Context(), i.ID, by); err != nil {
			incidentError(w, r, cfg, "reopen", err)
			return
		}

		a.audit(r, "reopen_incident", by, fmt.Sprintf("Incident %s reopened", i.URN))
		cfg.notify()

		if i, ok = incidentOf(w, r, cfg); ok {
			writeResponse(r.Context(), w, incidentResponse(i), http.StatusOK, cfg.Logger)
		}
	})
}

func mergeIncident(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i, ok := incidentOf(w, r, cfg)
		if !ok {
			return
		}

		var p MergeIncidentParams
		if !decodeBody(w, r, &p, cfg, maxIncidentBody) {
			return
		}

		if p.With == "" {
			writeError(r.Context(), w, http.StatusBadRequest, "with must be an incident ID", nil, cfg.Logger)
			return
		}

		other, err := cfg.Incidents.GetIncidentByURN(r.Context(), p.With)
		if errors.Is(err, db.ErrNotFound) {
			writeError(r.Context(), w, http.StatusBadRequest, "with must be an incident ID", err, cfg.Logger)
			return
		}

		if err != nil {
			incidentError(w, r, cfg, "get", err)
			return
		}

		by := principalEmail(r)

		kept, err := cfg.Incidents.MergeIncident(r.Context(), i.ID, other.ID, by)
		if err != nil {
			incidentError(w, r, cfg, "merge", err)
			return
		}

		from, to := i, other
		if kept == i.ID {
			from, to = other, i
		}

		a.audit(r, "merge_incident", by, fmt.Sprintf("Incident %s merged into incident %s", from.URN, to.URN))
		cfg.notify()

		into, err := cfg.Incidents.GetIncident(r.Context(), kept)
		if err != nil {
			incidentError(w, r, cfg, "get", err)
			return
		}

		writeResponse(r.Context(), w, incidentResponse(into), http.StatusOK, cfg.Logger)
	})
}

func countIncidents(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := cfg.Incidents.CountIncidents(r.Context())
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to count the incidents", err, cfg.Logger)
			return
		}

		writeResponse(r.Context(), w, IncidentCounts{Open: c.Open, Active: c.Active}, http.StatusOK, cfg.Logger)
	})
}

func deleteIncidents(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, err := cfg.Incidents.DeleteIncidents(r.Context(), time.Time{})
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to delete the incidents", err, cfg.Logger)
			return
		}

		a.audit(r, "delete_incidents", principalEmail(r),
			fmt.Sprintf("All incidents without a call in progress, and all AML reports, deleted (%d incidents)", n))
		cfg.notify()

		writeResponse(r.Context(), w, MessageResponse{Message: "Incidents deleted"}, http.StatusOK, cfg.Logger)
	})
}

const amlMargin = time.Minute

// ETSI TS 103 625 clause 5.3
func incidentAML(ctx context.Context, cfg Config, i db.Incident) ([]db.AMLReport, error) {
	until := time.Now()
	if i.ClosedAt != nil {
		until = *i.ClosedAt
	}

	var reports []db.AMLReport

	seen := map[string]bool{}

	for _, n := range i.Numbers {
		msisdn := callerMSISDN(n)
		if msisdn == "" || seen[msisdn] {
			continue
		}

		seen[msisdn] = true

		list, err := cfg.AML.ListAMLReports(ctx, db.AMLFilter{
			MSISDN: msisdn, Since: i.CreatedAt.Add(-amlMargin), Until: until.Add(amlMargin), Limit: maxTextLimit,
		})
		if err != nil {
			return nil, err
		}

		reports = append(reports, list...)
	}

	slices.SortFunc(reports, func(a, b db.AMLReport) int { return int(a.ID - b.ID) })

	return reports, nil
}

func listIncidentAML(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i, ok := incidentOf(w, r, cfg)
		if !ok {
			return
		}

		reports, err := incidentAML(r.Context(), cfg, i)
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to list the incident's AML reports", err,
				cfg.Logger)

			return
		}

		items := make([]AMLReport, 0, len(reports))
		for _, rep := range reports {
			items = append(items, amlResponse(rep))
		}

		writeResponse(r.Context(), w, ListAMLReportsResponse{Items: items}, http.StatusOK, cfg.Logger)
	})
}

// RFC 3966 section 5.1.1
func callerMSISDN(number string) string {
	n := strings.TrimPrefix(number, "+")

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

func getRetention(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ret, err := cfg.Incidents.GetRetention(r.Context())
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to get the retention", err, cfg.Logger)
			return
		}

		writeResponse(r.Context(), w, Retention(ret), http.StatusOK, cfg.Logger)
	})
}

func updateRetention(a *auth) http.Handler {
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

		if err := cfg.Incidents.UpdateRetention(r.Context(), db.Retention(p)); err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, db.ErrConstraintCheck) {
				status = http.StatusBadRequest
			}

			writeError(r.Context(), w, status, "Failed to update the retention", err, cfg.Logger)

			return
		}

		a.audit(r, "update_retention", principalEmail(r), fmt.Sprintf("Retention set to %d days", p.MaxAgeDays))
		writeResponse(r.Context(), w, p, http.StatusOK, cfg.Logger)
	})
}

func (cfg Config) notify() {
	if cfg.Messaging != nil {
		cfg.Messaging.Notifier().Notify()
	}
}
