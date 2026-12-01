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

	"github.com/ellanetworks/psap/internal/db"
)

type amlStore interface {
	ListAMLReports(ctx context.Context, f db.AMLFilter) ([]db.AMLReport, error)
	GetAMLReport(ctx context.Context, id int64) (db.AMLReport, error)
}

type AMLFinding struct {
	Rule      string `json:"rule"`
	Severity  string `json:"severity"`
	Attribute string `json:"attribute"`
	Value     string `json:"value"`
	Message   string `json:"message"`
	Citation  string `json:"citation"`
}

type AMLReport struct {
	ID                int64        `json:"id"`
	MSISDN            string       `json:"msisdn"`
	SMSC              string       `json:"smsc"`
	Raw               string       `json:"raw"`
	Encoding          string       `json:"encoding"`
	Version           string       `json:"version"`
	Latitude          *float64     `json:"latitude"`
	Longitude         *float64     `json:"longitude"`
	Radius            *int         `json:"radius"`
	TimeOfPositioning *time.Time   `json:"time_of_positioning"`
	Confidence        *int         `json:"confidence"`
	Method            string       `json:"method"`
	IMSI              string       `json:"imsi"`
	IMEI              string       `json:"imei"`
	MCC               string       `json:"mcc"`
	MNC               string       `json:"mnc"`
	Findings          []AMLFinding `json:"findings"`
	CreatedAt         time.Time    `json:"created_at"`
}

type ListAMLReportsResponse struct {
	Items []AMLReport `json:"items"`
}

func amlResponse(r db.AMLReport) AMLReport {
	findings := []AMLFinding{}
	_ = json.Unmarshal([]byte(r.Findings), &findings)

	return AMLReport{
		ID: r.ID, MSISDN: r.MSISDN, SMSC: r.SMSC, Raw: r.Raw, Encoding: r.Encoding, Version: r.Version,
		Latitude: r.Latitude, Longitude: r.Longitude, Radius: r.Radius, TimeOfPositioning: r.TimeOfPositioning,
		Confidence: r.Confidence, Method: r.Method, IMSI: r.IMSI, IMEI: r.IMEI, MCC: r.MCC, MNC: r.MNC,
		Findings: findings, CreatedAt: r.CreatedAt,
	}
}

func listAMLReports(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		f := db.AMLFilter{MSISDN: strings.TrimPrefix(q.Get("msisdn"), "+"), Limit: 100}

		var (
			wait time.Duration
			msg  string
		)

		if v := q.Get("after"); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 0 {
				msg = "after must be a report ID"
			}

			f.After = n
		}

		switch q.Get("order") {
		case "", "asc":
		case "desc":
			f.Newest = true
		default:
			msg = "order must be asc or desc"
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

			list, err := cfg.AML.ListAMLReports(r.Context(), f)
			if err != nil {
				writeError(r.Context(), w, http.StatusInternalServerError, "Failed to list the AML reports", err, cfg.Logger)
				return
			}

			if len(list) > 0 || wait == 0 || changed == nil {
				resp := ListAMLReportsResponse{Items: make([]AMLReport, 0, len(list))}
				for _, a := range list {
					resp.Items = append(resp.Items, amlResponse(a))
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

func getAMLReport(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			writeError(r.Context(), w, http.StatusNotFound, "AML report not found", err, cfg.Logger)
			return
		}

		a, err := cfg.AML.GetAMLReport(r.Context(), id)
		if errors.Is(err, db.ErrNotFound) {
			writeError(r.Context(), w, http.StatusNotFound, "AML report not found", err, cfg.Logger)
			return
		}

		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to get the AML report", err, cfg.Logger)
			return
		}

		writeResponse(r.Context(), w, amlResponse(a), http.StatusOK, cfg.Logger)
	})
}
