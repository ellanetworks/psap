package sipua

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"github.com/ellanetworks/ims/sip"
	"github.com/ellanetworks/ims/sip/ua"
	"github.com/ellanetworks/psap/internal/db"
)

var (
	ErrNoCallbackTrunk = errors.New("sipua: the SIP trunk of the call is gone or disabled")
	ErrNoCallbackURI   = errors.New("sipua: the SIP trunk has no callback URI")
	ErrNotDialable     = errors.New("sipua: the callback number is not a global number")
)

type Dial struct {
	Trunk   string
	Number  string
	CallID  string
	Offer   func(local netip.Addr) ([]byte, error)
	Handler ua.Handler
}

func (a *Agent) trunk(name string) (db.SIPTrunk, bool) {
	for _, t := range *a.trunks.Load() {
		if t.Name == name {
			return t, true
		}
	}

	return db.SIPTrunk{}, false
}

func (a *Agent) Callable(trunk string) error {
	t, ok := a.trunk(trunk)

	switch {
	case !ok || !t.Enabled:
		return ErrNoCallbackTrunk
	case t.CallbackURI == "":
		return ErrNoCallbackURI
	}

	return nil
}

// RFC 3966 section 5.1.4
func GlobalNumber(s string) (string, bool) {
	n := strings.Map(func(r rune) rune {
		if strings.ContainsRune("-.()", r) {
			return -1
		}

		return r
	}, s)

	digits, ok := strings.CutPrefix(n, "+")
	if !ok || digits == "" || strings.Trim(digits, "0123456789") != "" {
		return "", false
	}

	return n, true
}

// TS 23.167 clause 7.5.2
// ETSI TS 103 479 clause 5.7.1
// ETSI TS 103 479 clause 6.1.2.5
// RFC 3261 section 8.1.1
// RFC 3325 section 9.1
func (a *Agent) Call(ctx context.Context, d Dial) (*ua.Outgoing, error) {
	if err := a.Callable(d.Trunk); err != nil {
		return nil, err
	}

	t, _ := a.trunk(d.Trunk)

	number, ok := GlobalNumber(d.Number)
	if !ok {
		return nil, ErrNotDialable
	}

	next, err := sip.ParseURI(t.CallbackURI)
	if err != nil {
		return nil, fmt.Errorf("sipua: callback URI of SIP trunk %s: %w", t.Name, err)
	}

	params := append(without(next.Params, "user", "lr"), sip.Param{Name: "user", Value: "phone"})
	target := sip.URI{Scheme: next.Scheme, User: number, Host: next.Host, Port: next.Port, Params: params}

	flow, err := a.flow(ctx, target)
	if err != nil {
		return nil, err
	}

	sdp, err := d.Offer(flow.Local.Addr())
	if err != nil {
		return nil, err
	}

	local := sip.FormatHost(flow.Local.Addr())

	req := sip.NewRequest("INVITE", target)
	req.Header.Set("Call-ID", d.CallID)
	req.Header.Set("To", sip.Address{URI: target}.String())
	req.Header.Set("Contact", a.contact(&sip.Request{Envelope: sip.Envelope{Flow: flow}}).String())
	req.Header.Set("Priority", "psap-callback")
	req.Header.Set("Resource-Priority", "esnet.0")

	if identity, ok := GlobalNumber(t.CallbackNumber); ok {
		req.Header.Set("From", sip.Address{URI: sip.URI{
			Scheme: "sip", User: identity, Host: local,
			Params: sip.Params{{Name: "user", Value: "phone"}},
		}}.String())
		req.Header.Set("P-Asserted-Identity", sip.Address{URI: sip.URI{Scheme: "tel", User: identity}}.String())
	} else {
		req.Header.Set("From", sip.Address{URI: sip.URI{Scheme: "sip", User: "psap", Host: local}}.String())
	}

	req.SetBody("application/sdp", sdp)

	return a.agent.Invite(ctx, req, d.Handler)
}

func without(ps sip.Params, names ...string) sip.Params {
	var out sip.Params

	for _, p := range ps {
		drop := false

		for _, n := range names {
			drop = drop || strings.EqualFold(p.Name, n)
		}

		if !drop {
			out = append(out, p)
		}
	}

	return out
}
