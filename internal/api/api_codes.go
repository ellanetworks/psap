package api

import (
	"fmt"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/emergency"
)

type IncidentCode struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

type IncidentCodes struct {
	Types        []IncidentCode `json:"types"`
	Dispositions []IncidentCode `json:"dispositions"`
}

type SetTypeParams struct {
	Type string `json:"type"`
}

type CloseIncidentParams struct {
	Disposition string `json:"disposition"`
	Note        string `json:"note"`
}

type Entry struct {
	Kind      string             `json:"kind"`
	Actor     *string            `json:"actor"`
	Code      *string            `json:"code"`
	Label     *string            `json:"label"`
	Incident  *string            `json:"incident"`
	Location  *EmergencyLocation `json:"location"`
	CreatedAt time.Time          `json:"created_at"`
}

type ListEntriesResponse struct {
	Items []Entry `json:"items"`
}

func (p CloseIncidentParams) invalid(note string) string {
	if _, ok := emergency.DispositionLabel(p.Disposition); !ok {
		return "disposition must be one of the incident codes"
	}

	if utf8.RuneCountInString(note) > db.MaxNoteLength {
		return fmt.Sprintf("note must have at most %d characters", db.MaxNoteLength)
	}

	return ""
}

func incidentCodes() IncidentCodes {
	out := IncidentCodes{
		Types:        make([]IncidentCode, 0, len(emergency.IncidentTypes)),
		Dispositions: make([]IncidentCode, 0, len(emergency.Dispositions)),
	}

	for _, c := range emergency.IncidentTypes {
		out.Types = append(out.Types, IncidentCode{Code: c.Code, Label: c.Label})
	}

	for _, d := range emergency.Dispositions {
		out.Dispositions = append(out.Dispositions, IncidentCode{Code: d.Code.Code, Label: d.Label})
	}

	return out
}

func getIncidentCodes(cfg Config) http.Handler {
	codes := incidentCodes()

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeResponse(r.Context(), w, codes, http.StatusOK, cfg.Logger)
	})
}

// NENA-STA-020.2 section 3.2
// NENA 57-750 section 4.3
func setIncidentType(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i, ok := incidentOf(w, r, cfg)
		if !ok {
			return
		}

		var p SetTypeParams
		if !decodeBody(w, r, &p, cfg, maxIncidentBody) {
			return
		}

		if _, ok := emergency.TypeLabel(p.Type); !ok {
			writeError(r.Context(), w, http.StatusBadRequest, "type must be one of the incident codes", nil, cfg.Logger)
			return
		}

		by := principalEmail(r)

		if err := cfg.Incidents.SetIncidentType(r.Context(), i.ID, p.Type, by); err != nil {
			incidentError(w, r, cfg, "set the type of", err)
			return
		}

		a.audit(r, "set_incident_type", by, fmt.Sprintf("Type of incident %s set to %s", i.URN, p.Type))
		cfg.notify()
		respondIncident(w, r, cfg, i.ID)
	})
}

func entryResponse(e db.Entry) Entry {
	out := Entry{Kind: e.Kind, CreatedAt: e.CreatedAt}

	if e.Actor != "" {
		out.Actor = &e.Actor
	}

	switch e.Kind {
	case db.EntryType:
		if label, ok := emergency.TypeLabel(e.Value); ok {
			out.Code, out.Label = &e.Value, &label
		}
	case db.EntryClosed:
		if label, ok := emergency.DispositionLabel(e.Value); ok {
			out.Code, out.Label = &e.Value, &label
		}
	case db.EntryMerged:
		out.Incident = &e.Value
	case db.EntryLocation:
		if e.Location != nil {
			out.Location = emergencyLocationResponse(&db.EmergencyLocation{
				Location: e.Location, SetBy: e.Actor, SetAt: e.CreatedAt,
			})
		}
	}

	return out
}

// NENA 57-750 section 4.3
// NENA 57-750 section 5.1
func listIncidentEntries(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i, ok := incidentOf(w, r, cfg)
		if !ok {
			return
		}

		entries, err := cfg.Incidents.ListIncidentEntries(r.Context(), i.ID)
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to list the history", err, cfg.Logger)
			return
		}

		resp := ListEntriesResponse{Items: make([]Entry, 0, len(entries))}
		for _, e := range entries {
			resp.Items = append(resp.Items, entryResponse(e))
		}

		writeResponse(r.Context(), w, resp, http.StatusOK, cfg.Logger)
	})
}
