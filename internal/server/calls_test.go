package server_test

import (
	"bufio"
	"bytes"
	"net"
	"net/http"
	"net/netip"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ellanetworks/psap/internal/config"
)

const pidf = `<?xml version="1.0"?>
<presence xmlns="urn:ietf:params:xml:ns:pidf" xmlns:gp="urn:ietf:params:xml:ns:pidf:geopriv10"
  xmlns:gml="http://www.opengis.net/gml" xmlns:gs="http://www.opengis.net/pidflo/1.0" entity="pres:ue@ims.example.com">
  <tuple id="n"><status><gp:geopriv><gp:location-info>
    <gs:Circle srsName="urn:ogc:def:crs:EPSG::4326"><gml:pos>45.42153 -75.69719</gml:pos>
      <gs:radius uom="urn:ogc:def:uom:EPSG::9001">120</gs:radius></gs:Circle>
  </gp:location-info><gp:usage-rules/><gp:method>Cell</gp:method></gp:geopriv></status></tuple>
</presence>`

func freePort(t *testing.T) int {
	t.Helper()

	for range 20 {
		var lc net.ListenConfig

		u, err := lc.ListenPacket(t.Context(), "udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}

		port := u.LocalAddr().(*net.UDPAddr).Port
		_ = u.Close()

		if l, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:"+strconv.Itoa(port)); err == nil {
			_ = l.Close()
			return port
		}
	}

	t.Fatal("no free port")

	return 0
}

type phone struct {
	t    *testing.T
	conn *net.UDPConn
	psap string
}

func (p *phone) send(msg string) {
	p.t.Helper()

	if _, err := p.conn.WriteToUDP([]byte(msg), net.UDPAddrFromAddrPort(netip.MustParseAddrPort(p.psap))); err != nil {
		p.t.Fatal(err)
	}
}

func (p *phone) expect(code int) string {
	p.t.Helper()

	buf := make([]byte, 65535)

	for {
		_ = p.conn.SetReadDeadline(time.Now().Add(5 * time.Second))

		n, _, err := p.conn.ReadFromUDP(buf)
		if err != nil {
			p.t.Fatalf("waiting for %d: %v", code, err)
		}

		msg := string(buf[:n])
		if line, _, _ := strings.Cut(msg, "\r\n"); strings.HasPrefix(line, "SIP/2.0 "+strconv.Itoa(code)+" ") {
			return msg
		}
	}
}

func header(msg, name string) string {
	r := bufio.NewScanner(bytes.NewReader([]byte(msg)))
	for r.Scan() {
		if k, v, ok := strings.Cut(r.Text(), ":"); ok && strings.EqualFold(k, name) {
			return strings.TrimSpace(v)
		}
	}

	return ""
}

func (p *phone) request(method, branch, cseq, extra, body string) string {
	local := p.conn.LocalAddr().String()

	return method + " urn:service:sos SIP/2.0\r\n" +
		"Via: SIP/2.0/UDP " + local + ";branch=" + branch + ";rport\r\n" +
		"Max-Forwards: 70\r\n" +
		"From: <sip:ue@ims.example.com>;tag=ue1\r\n" +
		"To: <urn:service:sos>\r\n" +
		"Call-ID: call-1@ims.example.com\r\n" +
		"CSeq: " + cseq + " " + method + "\r\n" +
		"Contact: <sip:ue@" + local + ">\r\n" +
		extra +
		"Content-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n" + body
}

type listedCalls struct {
	Items []struct {
		ID        int64  `json:"id"`
		Trunk     string `json:"trunk"`
		Callback  string `json:"callback"`
		State     string `json:"state"`
		Locations []struct {
			Shape struct {
				Type   string  `json:"type"`
				Radius float64 `json:"radius"`
			} `json:"shape"`
		} `json:"locations"`
	} `json:"items"`
}

func waitReady(t *testing.T, r *running, client *http.Client) {
	t.Helper()

	for range 100 {
		if code, _ := r.call(t, client, http.MethodGet, "/api/v1/status", nil); code == http.StatusOK {
			return
		}

		time.Sleep(50 * time.Millisecond)
	}

	t.Fatal("Ella PSAP did not start")
}

func TestEmergencyCallRingsAndIsAbandoned(t *testing.T) {
	t.Parallel()

	port := freePort(t)
	r := startWith(t, nil, filepath.Join(t.TempDir(), "psap.db"),
		&config.SIP{Addresses: []netip.Addr{netip.MustParseAddr("127.0.0.1")}, Port: port})

	client := &http.Client{Timeout: 10 * time.Second}
	waitReady(t, r, client)

	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	p := &phone{t: t, conn: conn, psap: "127.0.0.1:" + strconv.Itoa(port)}

	boundary := "b1"
	body := "--" + boundary + "\r\nContent-Type: application/sdp\r\n\r\nv=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=-\r\nc=IN IP4 127.0.0.1\r\nt=0 0\r\nm=audio 4000 RTP/AVP 0\r\n" +
		"--" + boundary + "\r\nContent-Type: application/pidf+xml\r\nContent-ID: <loc@ims.example.com>\r\n\r\n" + pidf + "\r\n" +
		"--" + boundary + "--\r\n"
	headers := "P-Asserted-Identity: <tel:+15555550100>\r\n" +
		"Geolocation: <cid:loc@ims.example.com>\r\nGeolocation-Routing: yes\r\n" +
		"Content-Type: multipart/mixed;boundary=" + boundary + "\r\n"

	p.send(p.request("INVITE", "z9hG4bK-a", "1", headers, body))
	p.expect(403)

	if code, raw := r.call(t, client, http.MethodPost, "/api/v1/sip-trunks",
		map[string]any{"name": "ims", "enabled": true, "inbound_cidrs": []string{"127.0.0.0/8"}}); code != http.StatusCreated {
		t.Fatalf("add trunk = %d %s", code, raw)
	}

	p.send(p.request("INVITE", "z9hG4bK-b", "1", headers, body))
	p.expect(100)
	ringing := p.expect(180)

	code, raw := r.call(t, client, http.MethodGet, "/api/v1/calls?wait=5", nil)
	if code != http.StatusOK {
		t.Fatalf("calls = %d %s", code, raw)
	}

	calls := decode[listedCalls](t, raw)

	if len(calls.Items) != 1 {
		t.Fatalf("calls = %s", raw)
	}

	c := calls.Items[0]
	if c.Trunk != "ims" || c.Callback != "+15555550100" || c.State != "ringing" || len(c.Locations) != 1 ||
		c.Locations[0].Shape.Type != "Circle" || c.Locations[0].Shape.Radius != 120 {
		t.Fatalf("call = %+v", c)
	}

	if header(ringing, "Contact") == "" {
		t.Fatalf("180 without Contact: %s", ringing)
	}

	p.send(p.request("CANCEL", "z9hG4bK-b", "1", "", ""))
	p.expect(200)
	p.expect(487)

	deadline := time.Now().Add(5 * time.Second)

	for {
		code, raw = r.call(t, client, http.MethodGet, "/api/v1/calls/"+strconv.FormatInt(c.ID, 10), nil)
		if code == http.StatusOK && strings.Contains(string(raw), `"state":"abandoned"`) {
			break
		}

		if time.Now().After(deadline) {
			t.Fatalf("call after CANCEL = %d %s", code, raw)
		}

		time.Sleep(50 * time.Millisecond)
	}
}
