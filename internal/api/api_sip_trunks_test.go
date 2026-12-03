package api_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/ellanetworks/psap/internal/api"
)

func TestSIPTrunks(t *testing.T) {
	t.Parallel()

	a := newTestAPI(t)

	code, raw, msg := a.do(t, http.MethodPost, "/api/v1/sip-trunks",
		`{"name": "ims", "inbound_cidrs": ["10.0.0.7/24", "::ffff:10.1.0.0/112"]}`)
	if code != http.StatusCreated {
		t.Fatalf("create = %d %q", code, msg)
	}

	got := decode[api.SIPTrunk](t, raw)
	if !got.Enabled || !slices.Equal(got.InboundCIDRs, []string{"10.0.0.0/24", "10.1.0.0/16"}) {
		t.Fatalf("created = %+v", got)
	}

	if code, raw, _ := a.do(t, http.MethodPut, "/api/v1/sip-trunks/ims", `{"enabled": false, "inbound_cidrs": ["2001:db8::/32"]}`); code != http.StatusOK ||
		decode[api.SIPTrunk](t, raw).Enabled {
		t.Fatalf("disable = %d %s", code, raw)
	}

	if code, raw, _ := a.do(t, http.MethodPut, "/api/v1/sip-trunks/ims", `{"inbound_cidrs": ["2001:db8::/32"]}`); code != http.StatusOK ||
		!decode[api.SIPTrunk](t, raw).Enabled {
		t.Fatalf("update without enabled = %d %s", code, raw)
	}

	code, raw, msg = a.do(t, http.MethodPut, "/api/v1/sip-trunks/ims",
		`{"inbound_cidrs": ["10.0.0.0/8"], "callback_uri": "sip:ibcf.example.com:5060;transport=tcp", "callback_number": "+1-613-555-0100"}`)
	if got := decode[api.SIPTrunk](t, raw); code != http.StatusOK || got.CallbackURI != "sip:ibcf.example.com:5060;transport=tcp" ||
		got.CallbackNumber != "+16135550100" {
		t.Fatalf("callback settings = %d %q %s", code, msg, raw)
	}

	if code, _, msg := a.do(t, http.MethodPost, "/api/v1/smscs",
		`{"name": "ella-smsc", "addresses": ["127.0.0.1:2775"], "texts": {"system_id": "tcc", "password": "secret"}}`); code >= 300 {
		t.Fatalf("create SMSC = %d %q", code, msg)
	}

	code, raw, msg = a.do(t, http.MethodPut, "/api/v1/sip-trunks/ims", `{"inbound_cidrs": ["10.0.0.0/8"], "smsc": "ella-smsc"}`)
	if got := decode[api.SIPTrunk](t, raw); code != http.StatusOK || got.SMSC != "ella-smsc" {
		t.Fatalf("SMSC = %d %q %s", code, msg, raw)
	}

	if code, raw, _ := a.do(t, http.MethodGet, "/api/v1/sip-trunks", ""); code != http.StatusOK ||
		len(decode[api.ListSIPTrunksResponse](t, raw).Items) != 1 {
		t.Fatalf("list = %d %s", code, raw)
	}

	for name, tc := range map[string]struct {
		method, path, body string
		want               int
	}{
		"duplicate":    {http.MethodPost, "/api/v1/sip-trunks", `{"name": "ims", "inbound_cidrs": ["10.0.0.0/8"]}`, http.StatusConflict},
		"bad name":     {http.MethodPost, "/api/v1/sip-trunks", `{"name": "IMS", "inbound_cidrs": ["10.0.0.0/8"]}`, http.StatusBadRequest},
		"no network":   {http.MethodPost, "/api/v1/sip-trunks", `{"name": "x", "inbound_cidrs": []}`, http.StatusBadRequest},
		"bad network":  {http.MethodPost, "/api/v1/sip-trunks", `{"name": "x", "inbound_cidrs": ["10.0.0.0"]}`, http.StatusBadRequest},
		"twice":        {http.MethodPost, "/api/v1/sip-trunks", `{"name": "x", "inbound_cidrs": ["10.0.0.1/8", "10.0.0.0/8"]}`, http.StatusBadRequest},
		"rename":       {http.MethodPut, "/api/v1/sip-trunks/ims", `{"name": "other", "inbound_cidrs": ["10.0.0.0/8"]}`, http.StatusBadRequest},
		"tel callback": {http.MethodPut, "/api/v1/sip-trunks/ims", `{"inbound_cidrs": ["10.0.0.0/8"], "callback_uri": "tel:+16135550100"}`, http.StatusBadRequest},
		"user callback": {
			http.MethodPut, "/api/v1/sip-trunks/ims", `{"inbound_cidrs": ["10.0.0.0/8"], "callback_uri": "sip:psap@ibcf.example.com"}`,
			http.StatusBadRequest,
		},
		"national number": {
			http.MethodPut, "/api/v1/sip-trunks/ims", `{"inbound_cidrs": ["10.0.0.0/8"], "callback_number": "6135550100"}`,
			http.StatusBadRequest,
		},
		"unknown smsc": {http.MethodPut, "/api/v1/sip-trunks/ims", `{"inbound_cidrs": ["10.0.0.0/8"], "smsc": "nope"}`, http.StatusBadRequest},
		"unknown":      {http.MethodGet, "/api/v1/sip-trunks/nope", "", http.StatusNotFound},
		"delete twice": {http.MethodDelete, "/api/v1/sip-trunks/nope", "", http.StatusNotFound},
	} {
		if code, _, msg := a.do(t, tc.method, tc.path, tc.body); code != tc.want {
			t.Errorf("%s: %d %q, want %d", name, code, msg, tc.want)
		}
	}

	if code, _, _ := a.do(t, http.MethodDelete, "/api/v1/sip-trunks/ims", ""); code != http.StatusOK {
		t.Fatalf("delete = %d", code)
	}

	if got := a.auditEvents(t, "create_sip_trunk"); !slices.Contains(got, testAdmin+": SIP trunk ims added") {
		t.Fatalf("audit = %q", got)
	}
}
