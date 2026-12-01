package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/esme"
)

const maxConfigBody = 64 << 10

type smscStore interface {
	ListSMSCs(ctx context.Context) ([]db.SMSC, error)
	GetSMSC(ctx context.Context, name string) (db.SMSC, error)
	CreateSMSC(ctx context.Context, s db.SMSC) (db.SMSC, error)
	UpdateSMSC(ctx context.Context, s db.SMSC) error
	DeleteSMSC(ctx context.Context, name string) error
}

type SessionView interface {
	Sessions(name string) ([]esme.Session, bool)
}

type Account struct {
	SystemID string `json:"system_id"`
	Password string `json:"password"`
}

type TLS struct {
	Enabled            bool   `json:"enabled"`
	ServerName         string `json:"server_name"`
	CACertificate      string `json:"ca_certificate"`
	Certificate        string `json:"certificate"`
	Key                string `json:"key"`
	InsecureSkipVerify bool   `json:"insecure_skip_verify"`
}

type Session struct {
	Account      string     `json:"account"`
	Address      string     `json:"address"`
	Status       string     `json:"status"`
	Since        time.Time  `json:"since"`
	SMSCSystemID string     `json:"smsc_system_id"`
	LastError    string     `json:"last_error"`
	LastErrorAt  *time.Time `json:"last_error_at"`
	NextAttempt  *time.Time `json:"next_attempt"`
}

type SMSC struct {
	Name      string    `json:"name"`
	Enabled   bool      `json:"enabled"`
	Addresses []string  `json:"addresses"`
	Texts     Account   `json:"texts"`
	AML       *Account  `json:"aml"`
	TLS       TLS       `json:"tls"`
	Sessions  []Session `json:"sessions"`
	CreatedAt time.Time `json:"created_at"`
}

type ListSMSCsResponse struct {
	Items []SMSC `json:"items"`
}

type SMSCParams struct {
	Name      string   `json:"name"`
	Enabled   *bool    `json:"enabled"`
	Addresses []string `json:"addresses"`
	Texts     Account  `json:"texts"`
	AML       *Account `json:"aml"`
	TLS       *TLS     `json:"tls"`
}

type MessageResponse struct {
	Message string `json:"message"`
}

func (p SMSCParams) smsc() db.SMSC {
	s := db.SMSC{
		Name: p.Name, Enabled: p.Enabled == nil || *p.Enabled, Addresses: p.Addresses, Texts: db.Account(p.Texts),
	}

	if p.AML != nil {
		s.AML = new(db.Account(*p.AML))
	}

	if p.TLS != nil {
		s.TLS = db.TLS(*p.TLS)
	}

	return s
}

func (p SMSCParams) invalid(withName bool) string {
	var name string
	if withName {
		name = validName(p.Name)
	}

	s := p.smsc()

	msg := firstOf(
		name,
		validAddresses(s.Addresses),
		validSMPPField("texts.system_id", s.Texts.SystemID, 1, maxSystemID),
		validSMPPField("texts.password", s.Texts.Password, 0, maxPassword),
	)
	if msg != "" {
		return msg
	}

	if s.AML != nil {
		if msg := firstOf(
			validSMPPField("aml.system_id", s.AML.SystemID, 1, maxSystemID),
			validSMPPField("aml.password", s.AML.Password, 0, maxPassword),
		); msg != "" {
			return msg
		}
	}

	if _, err := esme.TLSConfig(s.TLS); err != nil {
		return err.Error()
	}

	return ""
}

func smscResponse(cfg Config, s db.SMSC) SMSC {
	out := SMSC{
		Name: s.Name, Enabled: s.Enabled, Addresses: s.Addresses, Texts: Account(s.Texts), TLS: TLS(s.TLS), Sessions: sessions(cfg, s.Name), CreatedAt: s.CreatedAt,
	}

	if s.AML != nil {
		out.AML = new(Account(*s.AML))
	}

	return out
}

func sessions(cfg Config, name string) []Session {
	out := []Session{}

	if cfg.Sessions == nil {
		return out
	}

	list, _ := cfg.Sessions.Sessions(name)

	for _, s := range list {
		out = append(out, Session{
			Account: s.Account, Address: s.Address, Status: s.Status, Since: s.Since.UTC(),
			SMSCSystemID: s.SMSCSystemID, LastError: s.LastError, LastErrorAt: optionalTime(s.LastErrorAt),
			NextAttempt: optionalTime(s.NextAttempt),
		})
	}

	return out
}

func optionalTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}

	return new(t.UTC())
}

func listSMSCs(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		list, err := cfg.SMSCs.ListSMSCs(r.Context())
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to list the SMSCs", err, cfg.Logger)
			return
		}

		resp := ListSMSCsResponse{Items: make([]SMSC, 0, len(list))}
		for _, s := range list {
			resp.Items = append(resp.Items, smscResponse(cfg, s))
		}

		writeResponse(r.Context(), w, resp, http.StatusOK, cfg.Logger)
	})
}

func getSMSC(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, err := cfg.SMSCs.GetSMSC(r.Context(), r.PathValue("name"))
		if writeSMSCError(cfg, w, r, err, "Failed to get the SMSC") {
			return
		}

		writeResponse(r.Context(), w, smscResponse(cfg, s), http.StatusOK, cfg.Logger)
	})
}

func createSMSC(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var params SMSCParams
		if !decodeBody(w, r, &params, cfg, maxConfigBody) {
			return
		}

		if msg := params.invalid(true); msg != "" {
			writeError(r.Context(), w, http.StatusBadRequest, msg, nil, cfg.Logger)
			return
		}

		s, err := cfg.SMSCs.CreateSMSC(r.Context(), params.smsc())
		if writeSMSCError(cfg, w, r, err, "Failed to add the SMSC") {
			return
		}

		a.audit(r, "create_smsc", principalEmail(r), "SMSC "+s.Name+" added")
		writeResponse(r.Context(), w, smscResponse(cfg, s), http.StatusCreated, cfg.Logger)
	})
}

func updateSMSC(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var params SMSCParams
		if !decodeBody(w, r, &params, cfg, maxConfigBody) {
			return
		}

		name := r.PathValue("name")
		if params.Name != "" && params.Name != name {
			writeError(r.Context(), w, http.StatusBadRequest, "name cannot change", nil, cfg.Logger)
			return
		}

		params.Name = name

		if msg := params.invalid(false); msg != "" {
			writeError(r.Context(), w, http.StatusBadRequest, msg, nil, cfg.Logger)
			return
		}

		err := cfg.SMSCs.UpdateSMSC(r.Context(), params.smsc())
		if writeSMSCError(cfg, w, r, err, "Failed to update the SMSC") {
			return
		}

		a.audit(r, "update_smsc", principalEmail(r), "SMSC "+name+" updated")

		getSMSC(cfg).ServeHTTP(w, r)
	})
}

func deleteSMSC(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err := cfg.SMSCs.DeleteSMSC(r.Context(), r.PathValue("name"))
		if writeSMSCError(cfg, w, r, err, "Failed to delete the SMSC") {
			return
		}

		a.audit(r, "delete_smsc", principalEmail(r), "SMSC "+r.PathValue("name")+" deleted")
		writeResponse(r.Context(), w, MessageResponse{Message: "SMSC deleted"}, http.StatusOK, cfg.Logger)
	})
}

func writeSMSCError(cfg Config, w http.ResponseWriter, r *http.Request, err error, failed string) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, db.ErrNotFound):
		writeError(r.Context(), w, http.StatusNotFound, "SMSC not found", err, cfg.Logger)
	case errors.Is(err, db.ErrDuplicate):
		writeError(r.Context(), w, http.StatusConflict, "An SMSC with this name already exists", err, cfg.Logger)
	case errors.Is(err, db.ErrTooMany):
		writeError(r.Context(), w, http.StatusConflict, fmt.Sprintf("At most %d SMSCs", db.MaxSMSCs), err, cfg.Logger)
	default:
		writeError(r.Context(), w, http.StatusInternalServerError, failed, err, cfg.Logger)
	}

	return true
}

func firstOf(msgs ...string) string {
	for _, m := range msgs {
		if m != "" {
			return m
		}
	}

	return ""
}
