package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/ellanetworks/psap/internal/db"
)

const (
	MaxRetentionDays = 3650
	maxSettingsBody  = 4 << 10
)

type textStore interface {
	GetTextRetention(ctx context.Context) (db.TextRetention, error)
	UpdateTextRetention(ctx context.Context, r db.TextRetention) error
}

type Retention struct {
	MaxAgeDays int `json:"max_age_days"`
}

func getTextRetention(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ret, err := cfg.Texts.GetTextRetention(r.Context())
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to get the text retention", err, cfg.Logger)
			return
		}

		writeResponse(r.Context(), w, Retention(ret), http.StatusOK, cfg.Logger)
	})
}

func updateTextRetention(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p Retention
		if !decodeBody(w, r, &p, cfg, maxSettingsBody) {
			return
		}

		if msg := p.invalid(); msg != "" {
			writeError(r.Context(), w, http.StatusBadRequest, msg, nil, cfg.Logger)
			return
		}

		if err := cfg.Texts.UpdateTextRetention(r.Context(), db.TextRetention(p)); err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, db.ErrConstraintCheck) {
				status = http.StatusBadRequest
			}

			writeError(r.Context(), w, status, "Failed to update the text retention", err, cfg.Logger)

			return
		}

		writeResponse(r.Context(), w, p, http.StatusOK, cfg.Logger)
	})
}

func (p Retention) invalid() string {
	if p.MaxAgeDays < 1 || p.MaxAgeDays > MaxRetentionDays {
		return fmt.Sprintf("max_age_days must be between 1 and %d", MaxRetentionDays)
	}

	return ""
}
