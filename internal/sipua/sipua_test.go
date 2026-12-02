package sipua

import (
	"crypto/tls"
	"net/netip"
	"testing"

	"github.com/ellanetworks/ims/sip"
)

func parse(t *testing.T, uri, extra string, tr sip.Transport, local string) *sip.Request {
	t.Helper()

	m, err := sip.Parse([]byte("INVITE " + uri + " SIP/2.0\r\nVia: SIP/2.0/UDP 10.0.0.1;branch=z9hG4bK1\r\n" +
		"Max-Forwards: 70\r\nFrom: <sip:a@b>;tag=1\r\nTo: <urn:service:sos>\r\nCall-ID: c\r\nCSeq: 1 INVITE\r\n" +
		"Contact: <sip:a@10.0.0.1>\r\n" + extra + "Content-Length: 0\r\n\r\n"))
	if err != nil {
		t.Fatal(err)
	}

	req := m.(*sip.Request)
	req.Flow = sip.Flow{Transport: tr, Local: netip.MustParseAddrPort(local)}

	return req
}

// RFC 3261 section 12.1.1
func TestContact(t *testing.T) {
	t.Parallel()

	a := &Agent{cfg: Config{
		Addresses: []netip.Addr{netip.MustParseAddr("10.0.0.5")}, Port: 5060, TLSPort: 5061, TLS: &tls.Config{},
	}}

	for name, tc := range map[string]struct {
		req  *sip.Request
		want string
	}{
		"udp":               {parse(t, "urn:service:sos", "", sip.UDP, "10.0.0.6:5060"), "<sip:10.0.0.6:5060>"},
		"tcp":               {parse(t, "urn:service:sos", "", sip.TCP, "10.0.0.5:5060"), "<sip:10.0.0.5:5060;transport=tcp>"},
		"tls":               {parse(t, "urn:service:sos", "", sip.TLS, "10.0.0.5:5061"), "<sips:10.0.0.5:5061>"},
		"ipv6":              {parse(t, "urn:service:sos", "", sip.UDP, "[2001:db8::5]:5060"), "<sip:[2001:db8::5]:5060>"},
		"sips record-route": {parse(t, "urn:service:sos", "Record-Route: <sips:p.example.com;lr>\r\n", sip.TCP, "10.0.0.5:5060"), "<sips:10.0.0.5:5061>"},
		"sips request-uri":  {parse(t, "sips:psap@10.0.0.5", "", sip.TCP, "10.0.0.5:5060"), "<sips:10.0.0.5:5061>"},
		"sip record-route":  {parse(t, "urn:service:sos", "Record-Route: <sip:p.example.com;lr>\r\n", sip.UDP, "10.0.0.5:5060"), "<sip:10.0.0.5:5060>"},
	} {
		if got := a.contact(tc.req).String(); got != tc.want {
			t.Errorf("%s: Contact = %s, want %s", name, got, tc.want)
		}
	}
}

// RFC 3261 section 8.1.2
// RFC 3263 section 4
func TestPrepare(t *testing.T) {
	t.Parallel()

	a := &Agent{cfg: Config{Addresses: []netip.Addr{netip.MustParseAddr("10.0.0.5")}, Port: 5060, TLSPort: 5061}}

	for name, tc := range map[string]struct {
		uri, extra string
		want       sip.Flow
	}{
		"remote target": {"sip:ue@10.0.0.1:5070", "", sip.Flow{
			Transport: sip.UDP, Local: netip.MustParseAddrPort("10.0.0.5:5060"), Remote: netip.MustParseAddrPort("10.0.0.1:5070"),
		}},
		"route set": {"sip:ue@10.0.0.1:5070", "Route: <sip:10.0.0.2;lr;transport=tcp>\r\n", sip.Flow{
			Transport: sip.TCP, Local: netip.MustParseAddrPort("10.0.0.5:5060"), Remote: netip.MustParseAddrPort("10.0.0.2:5060"),
		}},
		"strict router": {"sip:10.0.0.3:5080", "Route: <sip:ue@10.0.0.1:5070>\r\n", sip.Flow{
			Transport: sip.UDP, Local: netip.MustParseAddrPort("10.0.0.5:5060"), Remote: netip.MustParseAddrPort("10.0.0.3:5080"),
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			req := parse(t, tc.uri, tc.extra, sip.UDP, "10.0.0.5:5060")
			if err := a.prepare(t.Context(), req); err != nil {
				t.Fatal(err)
			}

			if req.Flow != tc.want {
				t.Fatalf("flow = %+v, want %+v", req.Flow, tc.want)
			}

			if via := req.Header.Values("Via"); len(via) != 2 {
				t.Fatalf("Via = %q", via)
			}
		})
	}

	for name, uri := range map[string]string{
		"other family": "sip:ue@[2001:db8::1]:5070",
		"tls off":      "sips:ue@10.0.0.1:5071",
	} {
		if err := a.prepare(t.Context(), parse(t, uri, "", sip.UDP, "10.0.0.5:5060")); err == nil {
			t.Errorf("%s: prepare accepted %s", name, uri)
		}
	}
}

// RFC 3261 section 8.1.2
func TestPrepareKeepsSIPS(t *testing.T) {
	t.Parallel()

	a := &Agent{cfg: Config{Addresses: []netip.Addr{netip.MustParseAddr("10.0.0.5")}, Port: 5060, TLSPort: 5061}}

	req := parse(t, "sips:ue@10.0.0.1:5071", "Route: <sip:10.0.0.2;lr>\r\n", sip.UDP, "10.0.0.5:5060")
	if err := a.prepare(t.Context(), req); err == nil {
		t.Fatalf("prepare sent a sips request over %s without TLS", req.Flow.Transport)
	}

	a.cfg.TLS = &tls.Config{MinVersion: tls.VersionTLS12}

	req = parse(t, "sips:ue@10.0.0.1:5071", "Route: <sip:10.0.0.2;lr>\r\n", sip.UDP, "10.0.0.5:5060")
	if err := a.prepare(t.Context(), req); err != nil {
		t.Fatal(err)
	}

	want := sip.Flow{Transport: sip.TLS, Local: netip.MustParseAddrPort("10.0.0.5:5061"), Remote: netip.MustParseAddrPort("10.0.0.2:5061")}
	if req.Flow != want {
		t.Fatalf("flow = %+v, want %+v", req.Flow, want)
	}
}
