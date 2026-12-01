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
