package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"

	"github.com/ellanetworks/ims/sip"
	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/sipua"
)

const maxInboundCIDRs = 16

type sipTrunkStore interface {
	ListSIPTrunks(ctx context.Context) ([]db.SIPTrunk, error)
	GetSIPTrunk(ctx context.Context, name string) (db.SIPTrunk, error)
	CreateSIPTrunk(ctx context.Context, t db.SIPTrunk) (db.SIPTrunk, error)
	UpdateSIPTrunk(ctx context.Context, t db.SIPTrunk) error
	DeleteSIPTrunk(ctx context.Context, name string) error
}

type SIPTrunk struct {
	Name           string   `json:"name"`
	Enabled        bool     `json:"enabled"`
	InboundCIDRs   []string `json:"inbound_cidrs"`
	CallbackURI    string   `json:"callback_uri"`
	CallbackNumber string   `json:"callback_number"`
	SMSC           string   `json:"smsc"`
}

type SIPTrunkParams struct {
	Name           string   `json:"name"`
	Enabled        *bool    `json:"enabled"`
	InboundCIDRs   []string `json:"inbound_cidrs"`
	CallbackURI    string   `json:"callback_uri"`
	CallbackNumber string   `json:"callback_number"`
	SMSC           string   `json:"smsc"`
}

type ListSIPTrunksResponse struct {
	Items []SIPTrunk `json:"items"`
}

func (p SIPTrunkParams) trunk() (db.SIPTrunk, string) {
	if msg := validName(p.Name); msg != "" {
		return db.SIPTrunk{}, msg
	}

	if len(p.InboundCIDRs) == 0 || len(p.InboundCIDRs) > maxInboundCIDRs {
		return db.SIPTrunk{}, fmt.Sprintf("inbound_cidrs must have 1 to %d networks", maxInboundCIDRs)
	}

	t := db.SIPTrunk{Name: p.Name, Enabled: p.Enabled == nil || *p.Enabled, SMSC: p.SMSC}

	if p.CallbackURI != "" {
		u, err := sip.ParseURI(p.CallbackURI)
		if err != nil || !u.IsSIP() || u.Host == "" || u.User != "" || u.Headers != "" {
			return db.SIPTrunk{}, "callback_uri must be a SIP URI of the network, such as sip:ibcf.example.com:5060"
		}

		t.CallbackURI = p.CallbackURI
	}

	if p.CallbackNumber != "" {
		n, ok := sipua.GlobalNumber(p.CallbackNumber)
		if !ok {
			return db.SIPTrunk{}, "callback_number must be a number in international format, such as +16135550100"
		}

		t.CallbackNumber = n
	}

	seen := map[netip.Prefix]bool{}

	for _, c := range p.InboundCIDRs {
		prefix, err := netip.ParsePrefix(c)
		if err != nil {
			return db.SIPTrunk{}, fmt.Sprintf("inbound_cidrs: %q is not a network, such as 10.0.0.0/24", c)
		}

		if prefix.Addr().Is4In6() {
			if prefix.Bits() < 96 {
				return db.SIPTrunk{}, fmt.Sprintf("inbound_cidrs: %q mixes IPv4 and IPv6", c)
			}

			prefix = netip.PrefixFrom(prefix.Addr().Unmap(), prefix.Bits()-96)
		}

		prefix = prefix.Masked()
		if seen[prefix] {
			return db.SIPTrunk{}, fmt.Sprintf("inbound_cidrs: %s appears twice", prefix)
		}

		seen[prefix] = true
		t.InboundCIDRs = append(t.InboundCIDRs, prefix)
	}

	return t, ""
}

func sipTrunkResponse(t db.SIPTrunk) SIPTrunk {
	out := SIPTrunk{
		Name: t.Name, Enabled: t.Enabled, InboundCIDRs: make([]string, 0, len(t.InboundCIDRs)), CallbackURI: t.CallbackURI,
		CallbackNumber: t.CallbackNumber, SMSC: t.SMSC,
	}
	for _, c := range t.InboundCIDRs {
		out.InboundCIDRs = append(out.InboundCIDRs, c.String())
	}

	return out
}

func listSIPTrunks(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		list, err := cfg.SIPTrunks.ListSIPTrunks(r.Context())
		if err != nil {
			writeError(r.Context(), w, http.StatusInternalServerError, "Failed to list the SIP trunks", err, cfg.Logger)
			return
		}

		resp := ListSIPTrunksResponse{Items: make([]SIPTrunk, 0, len(list))}
		for _, t := range list {
			resp.Items = append(resp.Items, sipTrunkResponse(t))
		}

		writeResponse(r.Context(), w, resp, http.StatusOK, cfg.Logger)
	})
}

func getSIPTrunk(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t, err := cfg.SIPTrunks.GetSIPTrunk(r.Context(), r.PathValue("name"))
		if writeSIPTrunkError(cfg, w, r, err, "Failed to get the SIP trunk") {
			return
		}

		writeResponse(r.Context(), w, sipTrunkResponse(t), http.StatusOK, cfg.Logger)
	})
}

func createSIPTrunk(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var params SIPTrunkParams
		if !decodeBody(w, r, &params, cfg, maxConfigBody) {
			return
		}

		t, msg := params.trunk()
		if msg == "" {
			msg = knownSMSC(r, cfg, t.SMSC)
		}

		if msg != "" {
			writeError(r.Context(), w, http.StatusBadRequest, msg, nil, cfg.Logger)
			return
		}

		t, err := cfg.SIPTrunks.CreateSIPTrunk(r.Context(), t)
		if writeSIPTrunkError(cfg, w, r, err, "Failed to add the SIP trunk") {
			return
		}

		a.audit(r, "create_sip_trunk", principalEmail(r), "SIP trunk "+t.Name+" added")
		writeResponse(r.Context(), w, sipTrunkResponse(t), http.StatusCreated, cfg.Logger)
	})
}

func updateSIPTrunk(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var params SIPTrunkParams
		if !decodeBody(w, r, &params, cfg, maxConfigBody) {
			return
		}

		name := r.PathValue("name")
		if params.Name != "" && params.Name != name {
			writeError(r.Context(), w, http.StatusBadRequest, "name cannot change", nil, cfg.Logger)
			return
		}

		params.Name = name

		t, msg := params.trunk()
		if msg == "" {
			msg = knownSMSC(r, cfg, t.SMSC)
		}

		if msg != "" {
			writeError(r.Context(), w, http.StatusBadRequest, msg, nil, cfg.Logger)
			return
		}

		if writeSIPTrunkError(cfg, w, r, cfg.SIPTrunks.UpdateSIPTrunk(r.Context(), t), "Failed to update the SIP trunk") {
			return
		}

		a.audit(r, "update_sip_trunk", principalEmail(r), "SIP trunk "+name+" updated")
		writeResponse(r.Context(), w, sipTrunkResponse(t), http.StatusOK, cfg.Logger)
	})
}

func deleteSIPTrunk(a *auth) http.Handler {
	cfg := a.cfg

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if writeSIPTrunkError(cfg, w, r, cfg.SIPTrunks.DeleteSIPTrunk(r.Context(), name), "Failed to delete the SIP trunk") {
			return
		}

		a.audit(r, "delete_sip_trunk", principalEmail(r), "SIP trunk "+name+" deleted")
		writeResponse(r.Context(), w, MessageResponse{Message: "SIP trunk deleted"}, http.StatusOK, cfg.Logger)
	})
}

func writeSIPTrunkError(cfg Config, w http.ResponseWriter, r *http.Request, err error, failed string) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, db.ErrNotFound):
		writeError(r.Context(), w, http.StatusNotFound, "SIP trunk not found", err, cfg.Logger)
	case errors.Is(err, db.ErrDuplicate):
		writeError(r.Context(), w, http.StatusConflict, "A SIP trunk with this name already exists", err, cfg.Logger)
	case errors.Is(err, db.ErrTooMany):
		writeError(r.Context(), w, http.StatusConflict, fmt.Sprintf("At most %d SIP trunks", db.MaxSIPTrunks), err, cfg.Logger)
	default:
		writeError(r.Context(), w, http.StatusInternalServerError, failed, err, cfg.Logger)
	}

	return true
}

func knownSMSC(r *http.Request, cfg Config, name string) string {
	if name == "" {
		return ""
	}

	if _, err := cfg.SMSCs.GetSMSC(r.Context(), name); err != nil {
		return fmt.Sprintf("smsc: no SMSC is named %q", name)
	}

	return ""
}
