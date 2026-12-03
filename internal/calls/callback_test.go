package calls_test

import (
	"errors"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ellanetworks/psap/internal/calls"
	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/sipua"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
	pmedia "github.com/pion/webrtc/v4/pkg/media"
)

type callee struct {
	t    *testing.T
	conn *net.UDPConn
	from *net.UDPAddr
}

func newCallee(t *testing.T) *callee {
	t.Helper()

	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	return &callee{t: t, conn: conn}
}

func (c *callee) uri() string {
	return "sip:127.0.0.1:" + strconv.Itoa(c.conn.LocalAddr().(*net.UDPAddr).Port)
}

func (c *callee) next(method string) string {
	c.t.Helper()

	buf := make([]byte, 65535)

	for {
		_ = c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))

		n, from, err := c.conn.ReadFromUDP(buf)
		if err != nil {
			c.t.Fatalf("waiting for %s: %v", method, err)
		}

		if msg := string(buf[:n]); strings.HasPrefix(msg, method+" ") {
			c.from = from

			return msg
		}
	}
}

func (c *callee) reply(req string, code int, reason, body string) {
	c.t.Helper()

	var b strings.Builder

	b.WriteString("SIP/2.0 " + strconv.Itoa(code) + " " + reason + "\r\n")

	for _, name := range []string{"Via", "From", "Call-ID", "CSeq"} {
		b.WriteString(name + ": " + header(req, name) + "\r\n")
	}

	to := header(req, "To")
	if !strings.Contains(to, "tag=") {
		to += ";tag=callee"
	}

	b.WriteString("To: " + to + "\r\nContact: <" + c.uri() + ">\r\n")

	if body != "" {
		b.WriteString("Content-Type: application/sdp\r\n")
	}

	b.WriteString("Content-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n" + body)

	if _, err := c.conn.WriteToUDP([]byte(b.String()), c.from); err != nil {
		c.t.Fatal(err)
	}
}

type callbackSetup struct {
	store  *store
	svc    *calls.Service
	callee *callee
}

func setUpCallback(t *testing.T, trunk db.SIPTrunk) callbackSetup {
	t.Helper()

	_, st, svc, agent := startAgent(t, browsers(t))
	c := newCallee(t)

	if trunk.Name == "" {
		trunk = db.SIPTrunk{Name: "ims", Enabled: true, CallbackURI: c.uri(), CallbackNumber: "+16135550911"}
	}

	trunk.InboundCIDRs = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	agent.SetTrunks([]db.SIPTrunk{trunk})

	st.mu.Lock()
	st.calls[1] = db.Call{
		ID: 1, IncidentID: 7, Direction: db.DirectionIn, Trunk: "ims", Service: "urn:service:sos", Number: "+1-555-555-0100",
		State: db.CallAbandoned,
	}
	st.mu.Unlock()

	return callbackSetup{store: st, svc: svc, callee: c}
}

func waitState(t *testing.T, st *store, id int64, state string) db.Call {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)

	for {
		c := st.get(id)
		if c.State == state {
			return c
		}

		if time.Now().After(deadline) {
			t.Fatalf("call %d is %q, want %q", id, c.State, state)
		}

		time.Sleep(10 * time.Millisecond)
	}
}

var invitePort = regexp.MustCompile(`m=audio (\d+) RTP/AVP 96 97 0 8 101\r\n`)

// TS 23.167 clause 7.5.2
// ETSI TS 103 479 clause 6.1.2.5
func TestCallbackReachesTheCaller(t *testing.T) {
	t.Parallel()

	s := setUpCallback(t, db.SIPTrunk{})
	b, offer := newBrowser(t)

	id, answer, err := s.svc.Callback(t.Context(), 1, "taker@example.com", offer)
	if err != nil {
		t.Fatal(err)
	}

	invite := s.callee.next("INVITE")

	line, _, _ := strings.Cut(invite, "\r\n")
	if want := "INVITE sip:+15555550100@" + strings.TrimPrefix(s.callee.uri(), "sip:") + ";user=phone SIP/2.0"; line != want {
		t.Fatalf("request line %q, want %q", line, want)
	}

	for name, want := range map[string]string{
		"Priority":            "psap-callback",
		"Resource-Priority":   "esnet.0",
		"P-Asserted-Identity": "<tel:+16135550911>",
	} {
		if got := header(invite, name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}

	if from := header(invite, "From"); !strings.HasPrefix(from, "<sip:+16135550911@127.0.0.1;user=phone>") {
		t.Errorf("From = %q", from)
	}

	m := invitePort.FindStringSubmatch(invite)
	if m == nil {
		t.Fatalf("offer: %s", invite)
	}

	psapPort, _ := strconv.Atoi(m[1])

	if c := s.store.get(id); c.State != db.CallCalling || c.Direction != db.DirectionOut || c.IncidentID != 7 || c.CallbackOf == nil || *c.CallbackOf != 1 || c.Service != "" ||
		c.PlacedBy != "taker@example.com" || c.Number != "+15555550100" {
		t.Fatalf("callback record %+v", c)
	}

	media := newCallee(t)
	mediaPort := media.conn.LocalAddr().(*net.UDPAddr).Port

	s.callee.reply(invite, 180, "Ringing", "")
	s.callee.reply(invite, 200, "OK", "v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=-\r\nc=IN IP4 127.0.0.1\r\nt=0 0\r\nm=audio "+
		strconv.Itoa(mediaPort)+" RTP/AVP 0\r\n")
	s.callee.next("ACK")

	if c := waitState(t, s.store, id, db.CallAnswered); c.AnsweredBy != "taker@example.com" {
		t.Fatalf("answered callback %+v", c)
	}

	if err := b.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: answer}); err != nil {
		t.Fatal(err)
	}

	psap := netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), uint16(psapPort))

	every(t, func(i int) {
		raw, _ := (&rtp.Packet{Header: rtp.Header{
			Version: 2, PayloadType: 0, SequenceNumber: uint16(i),
			Timestamp: uint32(i * 160), SSRC: 9,
		}, Payload: fill(0x10)}).Marshal()
		_, _ = media.conn.WriteToUDPAddrPort(raw, psap)

		_ = b.track.WriteSample(pmedia.Sample{Data: fill(0x20), Duration: 20 * time.Millisecond})
	})

	timeout := time.After(10 * time.Second)

	for heard := false; !heard; {
		select {
		case payload := <-b.heard:
			heard = len(payload) == 160 && payload[0] == 0x10
		case <-timeout:
			t.Fatal("the call taker heard no caller audio")
		}
	}

	buf := make([]byte, 1500)

	for {
		_ = media.conn.SetReadDeadline(time.Now().Add(10 * time.Second))

		n, err := media.conn.Read(buf)
		if err != nil {
			t.Fatalf("the caller heard no call taker audio: %v", err)
		}

		var p rtp.Packet
		if p.Unmarshal(buf[:n]) == nil && p.PayloadType == 0 && p.Payload[0] == 0x20 {
			break
		}
	}

	if err := s.svc.HangUp(t.Context(), id, "taker@example.com"); err != nil {
		t.Fatal(err)
	}

	s.callee.reply(s.callee.next("BYE"), 200, "OK", "")
	waitState(t, s.store, id, db.CallEnded)
}

// RFC 3261 section 13.2.2.3
func TestBusyCallbackIsUnanswered(t *testing.T) {
	t.Parallel()

	s := setUpCallback(t, db.SIPTrunk{})
	_, offer := newBrowser(t)

	id, _, err := s.svc.Callback(t.Context(), 1, "taker@example.com", offer)
	if err != nil {
		t.Fatal(err)
	}

	s.callee.reply(s.callee.next("INVITE"), 486, "Busy Here", "")
	s.callee.next("ACK")

	if c := waitState(t, s.store, id, db.CallUnanswered); c.EndCode != 486 {
		t.Fatalf("busy callback %+v", c)
	}
}

// RFC 3261 section 9.1
func TestUnansweredCallbackIsCancelled(t *testing.T) {
	t.Parallel()

	s := setUpCallback(t, db.SIPTrunk{})
	_, offer := newBrowser(t)

	id, _, err := s.svc.Callback(t.Context(), 1, "taker@example.com", offer)
	if err != nil {
		t.Fatal(err)
	}

	invite := s.callee.next("INVITE")
	s.callee.reply(invite, 180, "Ringing", "")

	cancel := s.callee.next("CANCEL")
	s.callee.reply(cancel, 200, "OK", "")
	s.callee.reply(invite, 487, "Request Terminated", "")
	s.callee.next("ACK")

	if c := waitState(t, s.store, id, db.CallUnanswered); c.EndCode != 487 {
		t.Fatalf("cancelled callback %+v", c)
	}
}

// RFC 3261 section 9.1
func TestHangUpCancelsARingingCallback(t *testing.T) {
	t.Parallel()

	s := setUpCallback(t, db.SIPTrunk{})
	_, offer := newBrowser(t)

	id, _, err := s.svc.Callback(t.Context(), 1, "taker@example.com", offer)
	if err != nil {
		t.Fatal(err)
	}

	invite := s.callee.next("INVITE")
	s.callee.reply(invite, 180, "Ringing", "")

	if err := s.svc.HangUp(t.Context(), id, "taker@example.com"); err != nil {
		t.Fatal(err)
	}

	s.callee.reply(s.callee.next("CANCEL"), 200, "OK", "")
	s.callee.reply(invite, 487, "Request Terminated", "")
	waitState(t, s.store, id, db.CallUnanswered)
}

// TS 23.167 clause 7.5.2
func TestCallbackRefusals(t *testing.T) {
	t.Parallel()

	s := setUpCallback(t, db.SIPTrunk{})
	_, offer := newBrowser(t)

	for name, tc := range map[string]struct {
		call db.Call
		want error
	}{
		"ringing":      {db.Call{State: db.CallRinging, Number: "+15555550100"}, calls.ErrNotOver},
		"no number":    {db.Call{State: db.CallEnded}, calls.ErrNoCallback},
		"non-dialable": {db.Call{State: db.CallEnded, Number: "9111234567"}, calls.ErrNoCallback},
		"sip uri":      {db.Call{State: db.CallEnded, Number: "sip:ue@ims.example.com"}, calls.ErrNoCallback},
		"other trunk":  {db.Call{State: db.CallEnded, Number: "+15555550100", Trunk: "gone"}, sipua.ErrNoCallbackTrunk},
	} {
		tc.call.ID, tc.call.Direction = 2, db.DirectionIn
		if tc.call.Trunk == "" {
			tc.call.Trunk = "ims"
		}

		s.store.mu.Lock()
		s.store.calls[2] = tc.call
		s.store.mu.Unlock()

		if _, _, err := s.svc.Callback(t.Context(), 2, "taker@example.com", offer); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}

	if _, _, err := s.svc.Callback(t.Context(), 99, "taker@example.com", offer); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("unknown call: %v", err)
	}

	noURI := setUpCallback(t, db.SIPTrunk{Name: "ims", Enabled: true})
	if _, _, err := noURI.svc.Callback(t.Context(), 1, "taker@example.com", offer); !errors.Is(err, sipua.ErrNoCallbackURI) {
		t.Errorf("trunk without a callback URI: %v", err)
	}

	if len(noURI.store.calls) != 1 {
		t.Errorf("a refused callback was stored: %+v", noURI.store.calls)
	}
}

func TestCallANumberFromAnIncident(t *testing.T) {
	t.Parallel()

	s := setUpCallback(t, db.SIPTrunk{})
	_, offer := newBrowser(t)

	if _, _, err := s.svc.Call(t.Context(), 7, "ims", "6135550100", "taker@example.com", offer); !errors.Is(err, calls.ErrNoCallback) {
		t.Fatalf("a national number = %v, want %v", err, calls.ErrNoCallback)
	}

	if _, _, err := s.svc.Call(t.Context(), 7, "", "+16135550199", "taker@example.com", offer); !errors.Is(err, sipua.ErrNoCallbackTrunk) {
		t.Fatalf("no trunk = %v, want %v", err, sipua.ErrNoCallbackTrunk)
	}

	id, _, err := s.svc.Call(t.Context(), 7, "ims", "+1-613-555-0199", "taker@example.com", offer)
	if err != nil {
		t.Fatal(err)
	}

	invite := s.callee.next("INVITE")
	if !strings.HasPrefix(invite, "INVITE sip:+16135550199@") {
		t.Fatalf("INVITE %s", invite)
	}

	s.callee.reply(invite, 486, "Busy Here", "")
	s.callee.next("ACK")

	if c := waitState(t, s.store, id, db.CallUnanswered); c.IncidentID != 7 || c.Number != "+16135550199" ||
		c.Direction != db.DirectionOut || c.Service != "" || c.CallbackOf != nil {
		t.Fatalf("call %+v", c)
	}
}
