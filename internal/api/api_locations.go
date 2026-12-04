package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/emergency"
)

const (
	maxLocationBody = 16 << 10

	SourceManual = "manual"
	SourceCall   = "call"
	SourceAML    = "aml"
)

type LocationSource struct {
	Kind   string `json:"kind"`
	CallID *int64 `json:"call_id,omitempty"`
	Index  *int   `json:"index,omitempty"`
	AMLID  *int64 `json:"aml_id,omitempty"`
}

type SetLocationParams struct {
	Shape    *emergency.Shape         `json:"shape"`
	Civic    []emergency.CivicElement `json:"civic"`
	Verified bool                     `json:"verified"`
	Source   LocationSource           `json:"source"`
}

type storedLocation struct {
	Shape    *emergency.Shape         `json:"shape,omitempty"`
	Civic    []emergency.CivicElement `json:"civic,omitempty"`
	Method   string                   `json:"method"`
	Verified bool                     `json:"verified"`
	Source   LocationSource           `json:"source"`
}

type EmergencyLocation struct {
	Shape    *emergency.Shape         `json:"shape"`
	Civic    []emergency.CivicElement `json:"civic"`
	Method   string                   `json:"method"`
	Verified bool                     `json:"verified"`
	Source   LocationSource           `json:"source"`
	SetBy    string                   `json:"set_by"`
	SetAt    time.Time                `json:"set_at"`
}

type CallerLocation struct {
	Source   string             `json:"source"`
	ID       int64              `json:"id"`
	At       time.Time          `json:"at"`
	Location emergency.Location `json:"location"`
}

func emergencyLocationResponse(l *db.EmergencyLocation) *EmergencyLocation {
	if l == nil {
		return nil
	}

	var s storedLocation
	if err := json.Unmarshal(l.Location, &s); err != nil {
		return nil
	}

	if s.Civic == nil {
		s.Civic = []emergency.CivicElement{}
	}

	return &EmergencyLocation{
		Shape: s.Shape, Civic: s.Civic, Method: s.Method, Verified: s.Verified, Source: s.Source, SetBy: l.SetBy,
		SetAt: l.SetAt,
	}
}

func callerLocationResponse(c *db.CallerLocation) *CallerLocation {
	if c == nil {
		return nil
	}

	out := &CallerLocation{Source: c.Source, ID: c.ID, At: c.At}
	if err := json.Unmarshal(c.Location, &out.Location); err != nil {
		return nil
	}

	return out
}

// NENA 57-750 section 4.4
func (a *auth) locationMethod(r *http.Request, i db.Incident, src LocationSource) (string, string) {
	switch src.Kind {
	case SourceManual:
		if src.CallID != nil || src.Index != nil || src.AMLID != nil {
			return "", "a manual source has no call_id, index or aml_id"
		}

		return emergency.MethodManual, ""
	case SourceCall:
		if src.CallID == nil || src.Index == nil || src.AMLID != nil {
			return "", "a call source needs call_id and index"
		}

		c, err := a.cfg.Calls.GetCall(r.Context(), *src.CallID)
		if err != nil || c.IncidentID != i.ID {
			return "", "call_id must be a call of the incident"
		}

		var locations []emergency.LocationSource
		if err := json.Unmarshal([]byte(c.Locations), &locations); err != nil || *src.Index < 0 ||
			*src.Index >= len(locations) {
			return "", "index must be a location of the call"
		}

		return locations[*src.Index].Method, ""
	case SourceAML:
		if src.AMLID == nil || src.CallID != nil || src.Index != nil {
			return "", "an AML source needs aml_id"
		}

		rep, err := a.cfg.AML.GetAMLReport(r.Context(), *src.AMLID)
		if err != nil || !amlOfIncident(rep, i, time.Now()) {
			return "", "aml_id must be an AML report of the incident"
		}

		return rep.Method, ""
	}

	return "", "source.kind must be manual, call or aml"
}

func amlOfIncident(rep db.AMLReport, i db.Incident, now time.Time) bool {
	until := now
	if i.ClosedAt != nil {
		until = *i.ClosedAt
	}

	if rep.CreatedAt.Before(i.CreatedAt.Add(-amlMargin)) || rep.CreatedAt.After(until.Add(amlMargin)) {
		return false
	}

	return slices.ContainsFunc(i.Numbers, func(n string) bool { return callerMSISDN(n) == rep.MSISDN })
}

// NENA-STA-020.2 section 5.2.1
// NENA 57-750 section 4.4
func setIncidentLocation(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i, ok := incidentOf(w, r, cfg)
		if !ok {
			return
		}

		var p SetLocationParams
		if !decodeBody(w, r, &p, cfg, maxLocationBody) {
			return
		}

		loc := emergency.Location{Shape: p.Shape, Civic: p.Civic}
		if err := emergency.ValidateLocation(loc); err != nil {
			writeError(r.Context(), w, http.StatusBadRequest, err.Error(), nil, cfg.Logger)
			return
		}

		method, msg := a.locationMethod(r, i, p.Source)
		if msg != "" {
			writeError(r.Context(), w, http.StatusBadRequest, msg, nil, cfg.Logger)
			return
		}

		stored, err := json.Marshal(storedLocation{
			Shape: p.Shape, Civic: p.Civic, Method: method, Verified: p.Verified, Source: p.Source,
		})
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to set the emergency location", err,
				cfg.Logger)

			return
		}

		by := principalEmail(r)

		if err := cfg.Incidents.SetIncidentLocation(r.Context(), i.ID, stored, by); err != nil {
			incidentError(w, r, cfg, "set the emergency location of", err)
			return
		}

		a.audit(r, "set_incident_location", by, fmt.Sprintf("Emergency location of incident %s set", i.URN))
		cfg.notify()
		respondIncident(w, r, cfg, i.ID)
	})
}

func clearIncidentLocation(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i, ok := incidentOf(w, r, cfg)
		if !ok {
			return
		}

		by := principalEmail(r)

		if err := cfg.Incidents.SetIncidentLocation(r.Context(), i.ID, nil, by); err != nil {
			incidentError(w, r, cfg, "clear the emergency location of", err)
			return
		}

		a.audit(r, "clear_incident_location", by, fmt.Sprintf("Emergency location of incident %s cleared", i.URN))
		cfg.notify()
		respondIncident(w, r, cfg, i.ID)
	})
}

func respondIncident(w http.ResponseWriter, r *http.Request, cfg Config, id int64) {
	i, err := cfg.Incidents.GetIncident(r.Context(), id)
	if errors.Is(err, db.ErrNotFound) {
		writeError(r.Context(), w, http.StatusNotFound, "Incident not found", err, cfg.Logger)
		return
	}

	if err != nil {
		writeError(r.Context(), w, http.StatusInternalServerError, "Failed to get the incident", err, cfg.Logger)
		return
	}

	writeResponse(r.Context(), w, incidentResponse(i), http.StatusOK, cfg.Logger)
}
