package api

import (
	"context"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"strings"

	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/eido"
	"github.com/ellanetworks/psap/version"
)

const (
	eidoMajor = 1
	pageSize  = 500
)

type ServiceVersion struct {
	Major int `json:"major"`
	Minor int `json:"minor"`
}

type ServiceVersions struct {
	Fingerprint string           `json:"fingerprint"`
	Versions    []ServiceVersion `json:"versions"`
}

// NENA-STA-024.1.1 section 3.10.1
// NENA-STA-024.1.1 section 3.11
func acceptsEIDO(header string) bool {
	if strings.TrimSpace(header) == "" {
		return true
	}

	for _, part := range splitUnquoted(header) {
		media, params, err := mime.ParseMediaType(strings.TrimSpace(part))
		if err != nil {
			continue
		}

		switch media {
		case "*/*", "application/*", "application/json":
			return true
		case eido.MediaType:
			v, ok := params["version"]
			if !ok {
				return true
			}

			for major := range strings.SplitSeq(v, ",") {
				if strings.TrimSpace(major) == fmt.Sprint(eidoMajor) {
					return true
				}
			}
		}
	}

	return false
}

func splitUnquoted(s string) []string {
	var (
		out    []string
		quoted bool
		start  int
	)

	for i, c := range s {
		switch {
		case c == '"':
			quoted = !quoted
		case c == ',' && !quoted:
			out = append(out, s[start:i])
			start = i + 1
		}
	}

	return append(out, s[start:])
}

func acceptHeader(r *http.Request) string {
	return strings.Join(r.Header.Values("Accept"), ",")
}

func allCalls(ctx context.Context, cfg Config, incident int64) ([]db.Call, error) {
	var out []db.Call

	for after := int64(0); ; {
		page, err := cfg.Calls.ListCalls(ctx, db.CallFilter{IncidentID: incident, After: after, Limit: pageSize})
		if err != nil {
			return nil, err
		}

		out = append(out, page...)
		if len(page) < pageSize {
			return out, nil
		}

		after = page[len(page)-1].ID
	}
}

func allTexts(ctx context.Context, cfg Config, incident int64) ([]db.Text, error) {
	var out []db.Text

	for after := int64(0); ; {
		page, err := cfg.Texts.ListTexts(ctx, db.TextFilter{IncidentID: incident, After: after, Limit: pageSize})
		if err != nil {
			return nil, err
		}

		out = append(out, page...)
		if len(page) < pageSize {
			return out, nil
		}

		after = page[len(page)-1].ID
	}
}

func eidoInput(ctx context.Context, cfg Config, i db.Incident) (eido.Input, error) {
	in := eido.Input{AgencyID: cfg.AgencyID, ElementID: cfg.ElementID, Incident: i}

	var err error

	if in.Calls, err = allCalls(ctx, cfg, i.ID); err != nil {
		return in, err
	}

	if in.Texts, err = allTexts(ctx, cfg, i.ID); err != nil {
		return in, err
	}

	if in.Notes, err = cfg.Incidents.ListIncidentNotes(ctx, i.ID); err != nil {
		return in, err
	}

	if in.Entries, err = cfg.Incidents.ListIncidentEntries(ctx, i.ID); err != nil {
		return in, err
	}

	in.AML, err = incidentAML(ctx, cfg, i)

	return in, err
}

// NENA-STA-024.1.1 section 3.11
// NENA-STA-024.1.1 section 3.14.1
// NENA-STA-021.1b section 2
func retrieveEIDO(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !acceptsEIDO(acceptHeader(r)) {
			writeError(r.Context(), w, http.StatusNotAcceptable, fmt.Sprintf("Only EIDO version %d is supported", eidoMajor),
				nil, cfg.Logger)

			return
		}

		i, ok := incidentOf(w, r, cfg)
		if !ok {
			return
		}

		in, err := eidoInput(r.Context(), cfg, i)
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to get the incident data", err, cfg.Logger)
			return
		}

		doc, err := eido.Build(in)
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to build the EIDO", err, cfg.Logger)
			return
		}

		body, err := json.Marshal(doc)
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to build the EIDO", err, cfg.Logger)
			return
		}

		by := principalEmail(r)
		a.audit(r, "retrieve_eido", by, fmt.Sprintf("EIDO of incident %s sent to %s", i.URN, by))

		w.Header().Set("Content-Type", fmt.Sprintf("%s; version=\"%d\"", eido.MediaType, eidoMajor))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	})
}

// NENA-STA-010.3f section 2.8.3
func incidentDataVersions() http.Handler {
	versions := ServiceVersions{
		Fingerprint: "ella-psap-" + version.Get().Version,
		Versions:    []ServiceVersion{{Major: eidoMajor, Minor: 0}},
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := json.Marshal(versions)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	})
}
