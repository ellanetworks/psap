package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/sms"
	"github.com/ellanetworks/psap/internal/texts"
)

type textStore interface {
	ListTexts(ctx context.Context, f db.TextFilter) ([]db.Text, error)
	GetText(ctx context.Context, id int64) (db.Text, error)
	CountTexts(ctx context.Context, since time.Time) (int, int, error)
}

type Messaging interface {
	Send(ctx context.Context, s texts.Send) (db.Text, error)
	Notifier() *texts.Notifier
}

const (
	maxWait       = 30 * time.Second
	maxTextLimit  = 500
	maxSendBody   = 64 << 10
	maxTextLength = 10000
)

type TextPart struct {
	Part      int    `json:"part"`
	MessageID string `json:"message_id"`
	Status    string `json:"status"`
	Error     string `json:"error"`
}

type Text struct {
	ID              int64       `json:"id"`
	IncidentID      string      `json:"incident_id"`
	Direction       string      `json:"direction"`
	Number          string      `json:"number"`
	EmergencyNumber string      `json:"emergency_number"`
	SMSC            string      `json:"smsc"`
	Encoding        string      `json:"encoding"`
	Text            string      `json:"text"`
	Status          string      `json:"status"`
	Error           string      `json:"error"`
	Parts           []TextPart  `json:"parts"`
	PDUs            []texts.PDU `json:"pdus"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
}

type ListTextsResponse struct {
	Items []Text `json:"items"`
}

type TextCounts struct {
	Since    time.Time `json:"since"`
	Received int       `json:"received"`
	Sent     int       `json:"sent"`
}

type SendTextParams struct {
	IncidentID string `json:"incident_id"`
	To         string `json:"to"`
	From       string `json:"from"`
	SMSC       string `json:"smsc"`
	Text       string `json:"text"`
}

func textResponse(t db.Text) Text {
	parts := make([]TextPart, 0, len(t.Parts))
	for _, p := range t.Parts {
		parts = append(parts, TextPart(p))
	}

	return Text{
		ID: t.ID, IncidentID: t.IncidentURN, Direction: t.Direction, Number: t.Number, EmergencyNumber: t.EmergencyNumber, SMSC: t.SMSC,
		Encoding: t.Encoding, Text: t.Body, Status: t.Status, Error: t.Error, Parts: parts, PDUs: texts.DecodePDUs(t.PDUs),
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
}

func textFilter(r *http.Request) (db.TextFilter, time.Duration, string) {
	q := r.URL.Query()
	f := db.TextFilter{
		Number: strings.TrimPrefix(q.Get("number"), "+"), Direction: q.Get("direction"), Limit: 100,
	}

	switch q.Get("order") {
	case "", "asc":
	case "desc":
		f.Newest = true
	default:
		return f, 0, "order must be asc or desc"
	}

	if v := q.Get("after"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			return f, 0, "after must be a text ID"
		}

		f.After = n
	}

	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxTextLimit {
			return f, 0, fmt.Sprintf("limit must be between 1 and %d", maxTextLimit)
		}

		f.Limit = n
	}

	switch f.Direction {
	case "", db.DirectionIn, db.DirectionOut:
	default:
		return f, 0, "direction must be in or out"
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

func listTexts(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, wait, msg := textFilter(r)
		if msg != "" {
			writeError(r.Context(), w, http.StatusBadRequest, msg, nil, cfg.Logger)
			return
		}

		var ok bool
		if f.IncidentID, ok = incidentParam(w, r, cfg); !ok {
			return
		}

		deadline := time.NewTimer(wait)
		defer deadline.Stop()

		for {
			var changed <-chan struct{}
			if cfg.Messaging != nil {
				changed = cfg.Messaging.Notifier().Changed()
			}

			list, err := cfg.Texts.ListTexts(r.Context(), f)
			if err != nil {
				writeError(r.Context(), w, http.StatusInternalServerError, "Failed to list the texts", err, cfg.Logger)
				return
			}

			if len(list) > 0 || wait == 0 || changed == nil {
				resp := ListTextsResponse{Items: make([]Text, 0, len(list))}
				for _, t := range list {
					resp.Items = append(resp.Items, textResponse(t))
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

func getText(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			writeError(r.Context(), w, http.StatusNotFound, "Text not found", err, cfg.Logger)
			return
		}

		t, err := cfg.Texts.GetText(r.Context(), id)
		if errors.Is(err, db.ErrNotFound) {
			writeError(r.Context(), w, http.StatusNotFound, "Text not found", err, cfg.Logger)
			return
		}

		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to get the text", err, cfg.Logger)
			return
		}

		writeResponse(r.Context(), w, textResponse(t), http.StatusOK, cfg.Logger)
	})
}

func sendText(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p SendTextParams
		if !decodeBody(w, r, &p, cfg, maxSendBody) {
			return
		}

		msg := firstOf(validDigits("to", p.To, true), validDigits("from", p.From, false))
		if msg == "" && (p.Text == "" || len([]rune(p.Text)) > maxTextLength) {
			msg = fmt.Sprintf("text must be 1 to %d characters", maxTextLength)
		}

		if msg != "" {
			writeError(r.Context(), w, http.StatusBadRequest, msg, nil, cfg.Logger)
			return
		}

		send := texts.Send{To: p.To, From: p.From, SMSC: p.SMSC, Text: p.Text}

		if p.IncidentID != "" {
			i, err := cfg.Incidents.GetIncidentByURN(r.Context(), p.IncidentID)
			if err != nil {
				incidentError(w, r, cfg, "get", err)
				return
			}

			send.IncidentID = i.ID
		}

		queue := a.waiting(r)

		t, err := cfg.Messaging.Send(r.Context(), send)

		switch {
		case errors.Is(err, db.ErrNotFound):
			writeError(r.Context(), w, http.StatusNotFound, "Incident not found", err, cfg.Logger)
		case errors.Is(err, db.ErrIncidentClosed):
			writeError(r.Context(), w, http.StatusConflict, "The incident is closed", err, cfg.Logger)
		case errors.Is(err, texts.ErrNoSource):
			writeError(r.Context(), w, http.StatusBadRequest, "from is required: no text from this number to reply to", err,
				cfg.Logger)
		case errors.Is(err, texts.ErrNoSMSC):
			writeError(r.Context(), w, http.StatusBadRequest,
				"smsc is required: no text or AML report from this number, and not exactly one connected SMSC", err,
				cfg.Logger)
		case errors.Is(err, sms.ErrTooLong):
			writeError(r.Context(), w, http.StatusBadRequest, "text is too long", err, cfg.Logger)
		case err != nil:
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to send the text", err, cfg.Logger)
		default:
			a.audit(r, "send_text", principalEmail(r), fmt.Sprintf("Text %d sent to %s in incident %s", t.ID, t.Number,
				t.IncidentURN))
			a.auditOutOfOrder(r, principalEmail(r), queue, func(it db.QueueItem) bool {
				return it.Kind == db.QueueText && it.IncidentID == t.IncidentID
			}, fmt.Sprintf("Text %d replied in incident %s", t.ID, t.IncidentURN))
			writeResponse(r.Context(), w, textResponse(t), http.StatusCreated, cfg.Logger)
		}
	})
}

func countTexts(cfg Config) http.Handler {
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

		received, sent, err := cfg.Texts.CountTexts(r.Context(), since)
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to count the texts", err, cfg.Logger)
			return
		}

		writeResponse(r.Context(), w, TextCounts{Since: since.UTC(), Received: received, Sent: sent}, http.StatusOK, cfg.Logger)
	})
}
