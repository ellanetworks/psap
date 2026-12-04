package calls_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ellanetworks/psap/internal/calls"
	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/emergency"
	"github.com/ellanetworks/psap/internal/media"
	"github.com/ellanetworks/psap/internal/sipua"
)

var errCancellable = errors.New("the store got a context that the SIP transaction can cancel")

func outlives(ctx context.Context) error {
	if ctx.Done() != nil {
		return errCancellable
	}

	return nil
}

type store struct {
	mu    sync.Mutex
	calls map[int64]db.Call
	urns  [][]string
}

func (s *store) InsertCall(ctx context.Context, c db.Call, urns ...string) (db.Call, error) {
	if err := outlives(ctx); err != nil {
		return db.Call{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	c.ID = int64(len(s.calls) + 1)

	if c.IncidentID == 0 {
		c.IncidentID = c.ID

		s.urns = append(s.urns, urns)
	}

	c.State = db.CallRinging
	if c.Direction == db.DirectionOut {
		c.State = db.CallCalling
	}

	s.calls[c.ID] = c

	return c, nil
}

func (s *store) UpdateCallLocations(ctx context.Context, id int64, locations string) error {
	if err := outlives(ctx); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.calls[id]
	c.Locations = locations
	s.calls[id] = c

	return nil
}

func (s *store) AnswerCall(ctx context.Context, id int64, by string) error {
	if err := outlives(ctx); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.calls[id]
	if c.State != db.CallRinging {
		return db.ErrNotFound
	}

	c.State, c.AnsweredBy = db.CallAnswered, by
	s.calls[id] = c

	return nil
}

func (s *store) ConnectCall(ctx context.Context, id int64) error {
	if err := outlives(ctx); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.calls[id]
	if c.State != db.CallCalling {
		return db.ErrNotFound
	}

	c.State, c.AnsweredBy = db.CallAnswered, c.PlacedBy
	s.calls[id] = c

	return nil
}

func (s *store) EndCall(ctx context.Context, id int64, state string, code int) error {
	if err := outlives(ctx); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.calls[id]
	c.State, c.EndCode = state, code
	s.calls[id] = c

	return nil
}

func (s *store) GetCall(_ context.Context, id int64) (db.Call, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c, ok := s.calls[id]
	if !ok {
		return db.Call{}, db.ErrNotFound
	}

	return c, nil
}

func (s *store) get(id int64) db.Call {
	c, _ := s.GetCall(context.Background(), id)

	return c
}

func (s *store) first() db.Call {
	return s.get(1)
}

type notifier struct{}

func (notifier) Notify() {}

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
	t      *testing.T
	conn   *net.UDPConn
	psap   string
	callID string
}

func start(t *testing.T) (*phone, *store) {
	t.Helper()

	p, st, _ := startWith(t, nil)

	return p, st
}

func startWith(t *testing.T, browsers *media.Browsers) (*phone, *store, *calls.Service) {
	t.Helper()

	p, st, svc, _ := startAgent(t, browsers)

	return p, st, svc
}

func startAgent(t *testing.T, browsers *media.Browsers) (*phone, *store, *calls.Service, *sipua.Agent) {
	t.Helper()

	st := &store{calls: map[int64]db.Call{}}
	svc := calls.New(calls.Config{
		ElementID: "psap.test", Store: st, Notifier: notifier{}, RingInterval: 200 * time.Millisecond, CallbackTimeout: 2 * time.Second, Browsers: browsers,
		Ports: media.Ports{Min: 40000, Max: 49998}, Logger: slog.New(slog.DiscardHandler),
	})
	port := freePort(t)

	agent, err := sipua.New(sipua.Config{
		Addresses: []netip.Addr{netip.MustParseAddr("127.0.0.1")}, Port: port, OnInvite: svc.OnInvite, Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}

	agent.SetTrunks([]db.SIPTrunk{{Name: "ims", Enabled: true, InboundCIDRs: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}}})
	svc.SetDialer(agent)

	if err := agent.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		_ = agent.Shutdown(ctx)
	})

	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	return &phone{t: t, conn: conn, psap: "127.0.0.1:" + strconv.Itoa(port), callID: t.Name() + "@ims.example.com"}, st, svc,
		agent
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

func (p *phone) request(method, uri, to, branch, cseq, extra, body string) string {
	local := p.conn.LocalAddr().String()

	return method + " " + uri + " SIP/2.0\r\n" +
		"Via: SIP/2.0/UDP " + local + ";branch=" + branch + ";rport\r\n" +
		"Max-Forwards: 70\r\n" +
		"From: <sip:ue@ims.example.com>;tag=ue1\r\n" +
		"To: " + to + "\r\n" +
		"Call-ID: " + p.callID + "\r\n" +
		"CSeq: " + cseq + " " + method + "\r\n" +
		"Contact: <sip:ue@" + local + ">\r\n" +
		extra +
		"Content-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n" + body
}

const sdp = "v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=-\r\nc=IN IP4 127.0.0.1\r\nt=0 0\r\nm=audio 4000 RTP/AVP 0\r\n"

const pidf = `<presence xmlns="urn:ietf:params:xml:ns:pidf" xmlns:gp="urn:ietf:params:xml:ns:pidf:geopriv10" xmlns:gml="http://www.opengis.net/gml" entity="pres:ue@ims.example.com"><tuple id="t"><status><gp:geopriv><gp:location-info><gml:Point><gml:pos>45.4 -75.7</gml:pos></gml:Point></gp:location-info><gp:usage-rules/><gp:method>GPS</gp:method></gp:geopriv></status></tuple></presence>`

func TestRingingRepeats(t *testing.T) {
	t.Parallel()

	p, _ := start(t)

	p.send(p.request("INVITE", "urn:service:sos", "<urn:service:sos>", "z9hG4bK-r", "1", "Content-Type: application/sdp\r\n", sdp))
	p.expect(180)
	p.expect(180)
	p.expect(180)
}

func TestCallsOpenIncidents(t *testing.T) {
	t.Parallel()

	p, st := start(t)
	network := "urn:emergency:uid:incidentid:56f3a91bc2:bcf.example.org"

	p.send(p.request("INVITE", "urn:service:sos", "<urn:service:sos>", "z9hG4bK-i", "1",
		"Call-Info: <"+network+">;purpose=emergency-IncidentId, "+
			"<urn:emergency:uid:callid:a56e556d871:bcf.example.org>;purpose=emergency-CallId\r\n"+
			"Content-Type: application/sdp\r\n", sdp))
	p.expect(180)

	p.callID = "second@ims.example.com"
	p.send(p.request("INVITE", "urn:service:sos", "<urn:service:sos>", "z9hG4bK-j", "1", "Content-Type: application/sdp\r\n", sdp))

	deadline := time.Now().Add(5 * time.Second)

	for {
		st.mu.Lock()
		stored := len(st.urns)
		st.mu.Unlock()

		if stored == 2 || time.Now().After(deadline) {
			break
		}

		time.Sleep(10 * time.Millisecond)
	}

	st.mu.Lock()
	defer st.mu.Unlock()

	if len(st.urns) != 2 || len(st.urns[0]) != 2 || st.urns[0][0] != network || st.urns[1][0] != "" ||
		!emergency.ValidIncidentURN(st.urns[0][1]) || !strings.HasSuffix(st.urns[1][1], ":psap.test") {
		t.Fatalf("incident URNs = %v", st.urns)
	}

	if got := st.calls[1].EmergencyID; got != "urn:emergency:uid:callid:a56e556d871:bcf.example.org" {
		t.Fatalf("the network's call identifier = %q", got)
	}
}

func TestOptionsFromATrunk(t *testing.T) {
	t.Parallel()

	p, _ := start(t)

	p.send(p.request("OPTIONS", "sip:psap@"+p.psap, "<sip:psap@"+p.psap+">", "z9hG4bK-o", "1", "", ""))

	if res := p.expect(200); !strings.Contains(header(res, "Allow"), "UPDATE") {
		t.Fatalf("OPTIONS answer without UPDATE in Allow: %s", res)
	}
}

// RFC 3262 section 3
// TS 24.229 clause 5.1.6.10
func TestReliableRingingAndLocationUpdate(t *testing.T) {
	t.Parallel()

	p, st := start(t)

	first := "--f\r\nContent-Type: application/sdp\r\n\r\n" + sdp + "--f\r\nContent-Type: application/pidf+xml\r\n\r\n" +
		strings.Replace(strings.Replace(pidf, "<gml:Point><gml:pos>45.4 -75.7</gml:pos></gml:Point>",
			`<gs:Circle xmlns:gs="http://www.opengis.net/pidflo/1.0"><gml:pos>45.4 -75.7</gml:pos><gs:radius uom="urn:ogc:def:uom:EPSG::9001">50</gs:radius></gs:Circle>`, 1), "GPS", "Cell", 1) +
		"\r\n--f--\r\n"
	p.send(p.request("INVITE", "urn:service:sos", "<urn:service:sos>", "z9hG4bK-u", "1",
		"Require: 100rel\r\nSupported: 100rel\r\nContent-Type: multipart/mixed;boundary=f\r\n", first))

	ringing := p.expect(180)
	rseq := header(ringing, "RSeq")

	if !strings.Contains(header(ringing, "Require"), "100rel") || rseq == "" {
		t.Fatalf("180 is not reliable: %s", ringing)
	}

	to := header(ringing, "To")
	contact := strings.Trim(header(ringing, "Contact"), "<>")

	p.send(p.request("PRACK", contact, to, "z9hG4bK-p", "2", "RAck: "+rseq+" 1 INVITE\r\n", ""))
	p.expect(200)

	body := "--b\r\nContent-Type: application/pidf+xml\r\nContent-ID: <l@ue>\r\n\r\n" + pidf + "\r\n--b--\r\n"
	p.send(p.request("UPDATE", contact, to, "z9hG4bK-v", "3",
		"Geolocation: <cid:l@ue>\r\nContent-Type: multipart/mixed;boundary=b\r\n", body))

	if res := p.expect(200); header(res, "CSeq") != "3 UPDATE" {
		t.Fatalf("UPDATE answer: %s", res)
	}

	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(st.first().Locations, `"Point"`) || !strings.Contains(st.first().Locations, "Circle") {
		if time.Now().After(deadline) {
			t.Fatalf("locations after UPDATE = %s", st.first().Locations)
		}

		time.Sleep(20 * time.Millisecond)
	}
}

// RFC 6881 section 15
func TestTestCallsAreRefused(t *testing.T) {
	t.Parallel()

	p, st := start(t)

	p.send(p.request("INVITE", "urn:service:test.sos", "<urn:service:test.sos>", "z9hG4bK-t", "1",
		"Content-Type: application/sdp\r\n", sdp))
	p.expect(404)

	if len(st.calls) != 0 {
		t.Fatalf("a test call was stored: %+v", st.calls)
	}
}

// RFC 3262 section 5
func TestReliableRingingWithoutOffer(t *testing.T) {
	t.Parallel()

	p, _ := start(t)

	p.send(p.request("INVITE", "urn:service:sos", "<urn:service:sos>", "z9hG4bK-n", "1", "Require: 100rel\r\n", ""))

	ringing := p.expect(180)
	if !strings.Contains(ringing, "m=audio 0 ") || header(ringing, "RSeq") == "" {
		t.Fatalf("reliable 180 without an offer: %s", ringing)
	}

	if c := header(ringing, "Contact"); c != "<sip:"+p.psap+">" {
		t.Fatalf("Contact = %q", c)
	}
}

func TestByeBeforeAnswerIsAbandoned(t *testing.T) {
	t.Parallel()

	p, st := start(t)

	p.send(p.request("INVITE", "urn:service:sos", "<urn:service:sos>", "z9hG4bK-y", "1", "Content-Type: application/sdp\r\n", sdp))

	ringing := p.expect(180)
	contact := strings.Trim(header(ringing, "Contact"), "<>")

	p.send(p.request("BYE", contact, header(ringing, "To"), "z9hG4bK-z", "2", "", ""))
	p.expect(200)

	deadline := time.Now().Add(5 * time.Second)
	for st.first().State != db.CallAbandoned {
		if time.Now().After(deadline) {
			t.Fatalf("state after BYE = %q", st.first().State)
		}

		time.Sleep(20 * time.Millisecond)
	}
}

// RFC 3261 section 9.2
func TestCancelAbandonsTheCall(t *testing.T) {
	t.Parallel()

	p, st := start(t)

	p.send(p.request("INVITE", "urn:service:sos", "<urn:service:sos>", "z9hG4bK-c", "1", "Content-Type: application/sdp\r\n", sdp))
	p.expect(180)

	p.send(p.request("CANCEL", "urn:service:sos", "<urn:service:sos>", "z9hG4bK-c", "1", "", ""))
	p.expect(200)
	p.expect(487)

	deadline := time.Now().Add(5 * time.Second)
	for st.first().State != db.CallAbandoned {
		if time.Now().After(deadline) {
			t.Fatalf("state after CANCEL = %q", st.first().State)
		}

		time.Sleep(20 * time.Millisecond)
	}
}
