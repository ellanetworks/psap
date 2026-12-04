package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ellanetworks/psap/internal/db"
)

const maxNoteBody = 32 << 10

type Note struct {
	ID        int64     `json:"id"`
	Author    string    `json:"author"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}

type ListNotesResponse struct {
	Items []Note `json:"items"`
}

type AddNoteParams struct {
	Text string `json:"text"`
}

func noteResponse(n db.Note) Note {
	return Note{ID: n.ID, Author: n.Author, Text: n.Text, CreatedAt: n.CreatedAt}
}

func listIncidentNotes(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i, ok := incidentOf(w, r, cfg)
		if !ok {
			return
		}

		notes, err := cfg.Incidents.ListIncidentNotes(r.Context(), i.ID)
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to list the notes", err, cfg.Logger)
			return
		}

		resp := ListNotesResponse{Items: make([]Note, 0, len(notes))}
		for _, n := range notes {
			resp.Items = append(resp.Items, noteResponse(n))
		}

		writeResponse(r.Context(), w, resp, http.StatusOK, cfg.Logger)
	})
}

// NENA 57-750 section 4.3
// NENA-REQ-001.1.2 section 2.7.7
func addIncidentNote(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i, ok := incidentOf(w, r, cfg)
		if !ok {
			return
		}

		var p AddNoteParams
		if !decodeBody(w, r, &p, cfg, maxNoteBody) {
			return
		}

		text := strings.TrimSpace(p.Text)
		if text == "" || utf8.RuneCountInString(text) > db.MaxNoteLength {
			writeError(r.Context(), w, http.StatusBadRequest,
				fmt.Sprintf("text must have between 1 and %d characters", db.MaxNoteLength), nil, cfg.Logger)

			return
		}

		by := principalEmail(r)

		n, err := cfg.Incidents.AddIncidentNote(r.Context(), i.ID, by, text)
		if err != nil {
			incidentError(w, r, cfg, "add a note to", err)
			return
		}

		a.audit(r, "add_incident_note", by, fmt.Sprintf("Note added to incident %s", i.URN))
		cfg.notify()
		writeResponse(r.Context(), w, noteResponse(n), http.StatusCreated, cfg.Logger)
	})
}
