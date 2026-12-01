package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/ellanetworks/psap/internal/db"
)

const (
	MaxRetentionDays  = 3650
	MaxRetentionCalls = 1000000
	maxSettingsBody   = 4 << 10
)

type settingsStore interface {
	GetRetention(ctx context.Context) (db.Retention, error)
	UpdateRetention(ctx context.Context, r db.Retention) error
}

type Retention struct {
	MaxAgeDays int `json:"max_age_days"`
	MaxCalls   int `json:"max_calls"`
}

func getRetention(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ret, err := cfg.Settings.GetRetention(r.Context())
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to get the retention settings", err, cfg.Logger)
			return
		}

		writeResponse(r.Context(), w, Retention(ret), http.StatusOK, cfg.Logger)
	})
}

func updateRetention(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p Retention
		if !decodeBody(w, r, &p, cfg, maxSettingsBody) {
			return
		}

		if msg := p.invalid(); msg != "" {
			writeError(r.Context(), w, http.StatusBadRequest, msg, nil, cfg.Logger)
			return
		}

		if err := cfg.Settings.UpdateRetention(r.Context(), db.Retention(p)); err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, db.ErrConstraintCheck) {
				status = http.StatusBadRequest
			}

			writeError(r.Context(), w, status, "Failed to update the retention settings", err, cfg.Logger)

			return
		}

		writeResponse(r.Context(), w, p, http.StatusOK, cfg.Logger)
	})
}

func (p Retention) invalid() string {
	switch {
	case p.MaxAgeDays < 1 || p.MaxAgeDays > MaxRetentionDays:
		return fmt.Sprintf("max_age_days must be between 1 and %d", MaxRetentionDays)
	case p.MaxCalls < 1 || p.MaxCalls > MaxRetentionCalls:
		return fmt.Sprintf("max_calls must be between 1 and %d", MaxRetentionCalls)
	}

	return ""
}
