package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/ellanetworks/psap/internal/db"
)

const maxActionLength = 64

type auditStore interface {
	InsertAuditEvent(ctx context.Context, e db.AuditEvent) error
	ListAuditEvents(ctx context.Context, f db.AuditFilter, page, perPage int) ([]db.AuditEvent, int, error)
	ListAuditValues(ctx context.Context) ([]string, []string, error)
	GetAuditRetention(ctx context.Context) (int, error)
	UpdateAuditRetention(ctx context.Context, days int) error
}

type AuditLog struct {
	ID        int64     `json:"id"`
	Timestamp time.Time `json:"timestamp"`
	User      string    `json:"user"`
	Action    string    `json:"action"`
	IP        string    `json:"ip"`
	Details   string    `json:"details"`
}

type ListAuditLogsResponse struct {
	Items      []AuditLog `json:"items"`
	Page       int        `json:"page"`
	PerPage    int        `json:"per_page"`
	TotalCount int        `json:"total_count"`
}

type AuditFilters struct {
	Users   []string `json:"users"`
	Actions []string `json:"actions"`
}

type AuditRetention struct {
	Days int `json:"days"`
}

func (a *auth) audit(r *http.Request, action, actor, details string) {
	if len(actor) > maxActorLength {
		actor = actor[:maxActorLength]
	}

	ip := clientIP(r)

	a.cfg.Logger.InfoContext(r.Context(), "audit event", slog.String("action", action), slog.String("actor", actor),
		slog.String("ip", ip), slog.String("details", details))

	if a.cfg.Audit == nil {
		return
	}

	if err := a.cfg.Audit.InsertAuditEvent(context.WithoutCancel(r.Context()), db.AuditEvent{
		CreatedAt: a.cfg.Now(), Actor: actor, Action: action, IP: ip, Details: details,
	}); err != nil {
		a.cfg.Logger.ErrorContext(r.Context(), "failed to store an audit event", slog.String("action", action),
			slog.Any("error", err))
	}
}

func auditFilter(r *http.Request) (db.AuditFilter, string) {
	q := r.URL.Query()
	f := db.AuditFilter{Actor: q.Get("user"), Action: q.Get("action")}

	if len(f.Actor) > maxActorLength || len(f.Action) > maxActionLength {
		return f, "user or action is too long"
	}

	for _, p := range []struct {
		name string
		dst  *time.Time
	}{{"start", &f.Start}, {"end", &f.End}} {
		if v := q.Get(p.name); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				return f, p.name + " must be an RFC 3339 time"
			}

			*p.dst = t
		}
	}

	if !f.Start.IsZero() && !f.End.IsZero() && f.End.Before(f.Start) {
		return f, "end must not be before start"
	}

	return f, ""
}

func listAuditLogs(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, perPage, ok := pagination(w, r, cfg)
		if !ok {
			return
		}

		f, msg := auditFilter(r)
		if msg != "" {
			writeError(r.Context(), w, http.StatusBadRequest, msg, nil, cfg.Logger)
			return
		}

		events, total, err := cfg.Audit.ListAuditEvents(r.Context(), f, page, perPage)
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to list the audit logs", err, cfg.Logger)
			return
		}

		resp := ListAuditLogsResponse{Items: make([]AuditLog, 0, len(events)), Page: page, PerPage: perPage, TotalCount: total}
		for _, e := range events {
			resp.Items = append(resp.Items, AuditLog{
				ID: e.ID, Timestamp: e.CreatedAt, User: e.Actor, Action: e.Action, IP: e.IP, Details: e.Details,
			})
		}

		writeResponse(r.Context(), w, resp, http.StatusOK, cfg.Logger)
	})
}

func listAuditFilters(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		users, actions, err := cfg.Audit.ListAuditValues(r.Context())
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to list the audit log filters", err, cfg.Logger)
			return
		}

		writeResponse(r.Context(), w, AuditFilters{Users: users, Actions: actions}, http.StatusOK, cfg.Logger)
	})
}

func getAuditRetention(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		days, err := cfg.Audit.GetAuditRetention(r.Context())
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to get the audit log retention", err, cfg.Logger)
			return
		}

		writeResponse(r.Context(), w, AuditRetention{Days: days}, http.StatusOK, cfg.Logger)
	})
}

func updateAuditRetention(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p AuditRetention
		if !decodeBody(w, r, &p, cfg, maxSettingsBody) {
			return
		}

		if p.Days < 1 || p.Days > MaxRetentionDays {
			writeError(r.Context(), w, http.StatusBadRequest, fmt.Sprintf("days must be between 1 and %d", MaxRetentionDays), nil,
				cfg.Logger)

			return
		}

		if err := cfg.Audit.UpdateAuditRetention(r.Context(), p.Days); err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to update the audit log retention", err, cfg.Logger)
			return
		}

		a.audit(r, "update_audit_retention", principalEmail(r), fmt.Sprintf("Audit log retention set to %d days", p.Days))
		writeResponse(r.Context(), w, p, http.StatusOK, cfg.Logger)
	})
}
