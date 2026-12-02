package calls_test

import (
	"errors"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ellanetworks/psap/internal/calls"
	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/media"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
	pmedia "github.com/pion/webrtc/v4/pkg/media"
)

func browsers(t *testing.T) *media.Browsers {
	t.Helper()

	b, err := media.NewBrowsers(media.BrowsersConfig{})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = b.Close() })

	return b
}

type browser struct {
	pc    *webrtc.PeerConnection
	track *webrtc.TrackLocalStaticSample
	heard chan []byte
}

func newBrowser(t *testing.T) (*browser, string) {
	t.Helper()

	me := &webrtc.MediaEngine{}
	if err := me.RegisterDefaultCodecs(); err != nil {
		t.Fatal(err)
	}

	pc, err := webrtc.NewAPI(webrtc.WithMediaEngine(me)).NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = pc.Close() })

	track, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypePCMU, ClockRate: 8000},
		"mic", "browser")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := pc.AddTrack(track); err != nil {
		t.Fatal(err)
	}

	b := &browser{pc: pc, track: track, heard: make(chan []byte, 64)}

	pc.OnTrack(func(tr *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		for {
			pkt, _, err := tr.ReadRTP()
			if err != nil {
				return
			}

			select {
			case b.heard <- pkt.Payload:
			default:
			}
		}
	})

	offer, err := pc.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}

	gathered := webrtc.GatheringCompletePromise(pc)

	if err := pc.SetLocalDescription(offer); err != nil {
		t.Fatal(err)
	}

	<-gathered

	return b, pc.LocalDescription().SDP
}

func (p *phone) next(match func(string) bool) string {
	p.t.Helper()

	buf := make([]byte, 65535)

	for {
		_ = p.conn.SetReadDeadline(time.Now().Add(5 * time.Second))

		n, _, err := p.conn.ReadFromUDP(buf)
		if err != nil {
			p.t.Fatalf("waiting for a message: %v", err)
		}

		if msg := string(buf[:n]); match(msg) {
			return msg
		}
	}
}

func (p *phone) respond(req string, code int) {
	p.t.Helper()

	var b strings.Builder

	b.WriteString("SIP/2.0 " + strconv.Itoa(code) + " OK\r\n")

	for _, name := range []string{"Via", "From", "To", "Call-ID", "CSeq"} {
		b.WriteString(name + ": " + header(req, name) + "\r\n")
	}

	b.WriteString("Content-Length: 0\r\n\r\n")
	p.send(b.String())
}

type call struct {
	ok      string
	psapRTP netip.AddrPort
	rtp     *net.UDPConn
	browser *browser
}

var mAudio = regexp.MustCompile(`m=audio (\d+) RTP/AVP ([0-9 ]+)\r\n`)

func answered(t *testing.T, p *phone, st *store, svc *calls.Service) call {
	t.Helper()

	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	offer := "v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=-\r\nc=IN IP4 127.0.0.1\r\nt=0 0\r\nm=audio " +
		strconv.Itoa(conn.LocalAddr().(*net.UDPAddr).Port) + " RTP/AVP 0 101\r\na=rtpmap:101 telephone-event/8000\r\n" +
		"m=text 5000 RTP/AVP 98\r\na=rtpmap:98 t140/1000\r\n"

	p.send(p.request("INVITE", "urn:service:sos", "<urn:service:sos>", "z9hG4bK-a", "1", "Content-Type: application/sdp\r\n", offer))
	p.expect(180)

	deadline := time.Now().Add(5 * time.Second)
	for st.first().ID == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the call was not stored")
		}

		time.Sleep(10 * time.Millisecond)
	}

	b, browserOffer := newBrowser(t)

	answer, err := svc.Answer(t.Context(), 1, "taker@example.com", browserOffer)
	if err != nil {
		t.Fatal(err)
	}

	ok := p.expect(200)

	m := mAudio.FindStringSubmatch(ok)
	if m == nil || m[2] != "0 101" || !strings.Contains(ok, "m=text 0 RTP/AVP 98\r\n") {
		t.Fatalf("200 OK SDP: %s", ok)
	}

	port, _ := strconv.Atoi(m[1])

	p.send(p.request("ACK", strings.Trim(header(ok, "Contact"), "<>"), header(ok, "To"), "z9hG4bK-ack", "1", "", ""))

	if err := b.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: answer}); err != nil {
		t.Fatal(err)
	}

	return call{ok: ok, psapRTP: netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), uint16(port)), rtp: conn, browser: b}
}

func every(t *testing.T, f func(i int)) {
	t.Helper()

	stop := make(chan struct{})

	var wg sync.WaitGroup

	wg.Go(func() {
		tk := time.NewTicker(20 * time.Millisecond)
		defer tk.Stop()

		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			case <-tk.C:
				f(i)
			}
		}
	})

	t.Cleanup(func() {
		close(stop)
		wg.Wait()
	})
}

func fill(b byte) []byte {
	return []byte(strings.Repeat(string([]byte{b}), 160))
}

// RFC 3264 section 6.1
// RFC 3551 section 4.5.14
func TestAnswerConnectsTheBrowser(t *testing.T) {
	t.Parallel()

	p, st, svc := startWith(t, browsers(t))
	c := answered(t, p, st, svc)

	if got := st.first(); got.State != db.CallAnswered || got.AnsweredBy != "taker@example.com" {
		t.Fatalf("stored call = %+v", got)
	}

	if _, err := svc.Answer(t.Context(), 1, "other@example.com", "v=0"); !errors.Is(err, calls.ErrAnswered) {
		t.Fatalf("a second call taker answering = %v", err)
	}

	every(t, func(i int) {
		pkt := rtp.Packet{Header: rtp.Header{
			Version: 2, PayloadType: 0, SequenceNumber: uint16(i), Timestamp: uint32(i * 160),
			SSRC: 7,
		}, Payload: fill(0x10)}

		raw, _ := pkt.Marshal()
		_, _ = c.rtp.WriteToUDPAddrPort(raw, c.psapRTP)

		_ = c.browser.track.WriteSample(pmedia.Sample{Data: fill(0x20), Duration: 20 * time.Millisecond})
	})

	timeout := time.After(10 * time.Second)

	for heard := false; !heard; {
		select {
		case payload := <-c.browser.heard:
			heard = len(payload) == 160 && payload[0] == 0x10 && payload[159] == 0x10
		case <-timeout:
			t.Fatal("the browser heard no caller audio")
		}
	}

	buf := make([]byte, 1500)

	for {
		_ = c.rtp.SetReadDeadline(time.Now().Add(10 * time.Second))

		n, err := c.rtp.Read(buf)
		if err != nil {
			t.Fatalf("the caller heard no call taker audio: %v", err)
		}

		var pkt rtp.Packet
		if pkt.Unmarshal(buf[:n]) == nil && pkt.PayloadType == 0 && len(pkt.Payload) == 160 && pkt.Payload[0] == 0x20 {
			break
		}
	}

	if err := svc.HangUp(t.Context(), 1, "taker@example.com"); err != nil {
		t.Fatal(err)
	}

	bye := p.next(func(m string) bool { return strings.HasPrefix(m, "BYE ") })
	p.respond(bye, 200)

	deadline := time.Now().Add(5 * time.Second)
	for st.first().State != db.CallEnded {
		if time.Now().After(deadline) {
			t.Fatalf("state after hang up = %q", st.first().State)
		}

		time.Sleep(20 * time.Millisecond)
	}

	if err := svc.HangUp(t.Context(), 1, "taker@example.com"); !errors.Is(err, calls.ErrNotActive) {
		t.Fatalf("hanging up an ended call = %v", err)
	}
}

// RFC 3261 section 15.1.2
func TestCallerByeAfterAnswerEndsTheCall(t *testing.T) {
	t.Parallel()

	p, st, svc := startWith(t, browsers(t))
	c := answered(t, p, st, svc)

	p.send(p.request("BYE", strings.Trim(header(c.ok, "Contact"), "<>"), header(c.ok, "To"), "z9hG4bK-b", "2", "", ""))
	p.expect(200)

	deadline := time.Now().Add(5 * time.Second)
	for st.first().State != db.CallEnded {
		if time.Now().After(deadline) {
			t.Fatalf("state after the caller's BYE = %q", st.first().State)
		}

		time.Sleep(20 * time.Millisecond)
	}
}

// RFC 3264 section 8
func TestReofferIsAnswered(t *testing.T) {
	t.Parallel()

	p, st, svc := startWith(t, browsers(t))
	c := answered(t, p, st, svc)

	offer := "v=0\r\no=- 1 2 IN IP4 127.0.0.1\r\ns=-\r\nc=IN IP4 127.0.0.1\r\nt=0 0\r\nm=audio " +
		strconv.Itoa(c.rtp.LocalAddr().(*net.UDPAddr).Port) + " RTP/AVP 8\r\na=sendonly\r\n"

	p.send(p.request("INVITE", strings.Trim(header(c.ok, "Contact"), "<>"), header(c.ok, "To"), "z9hG4bK-re", "3",
		"Content-Type: application/sdp\r\n", offer))

	ok := p.expect(200)
	if m := mAudio.FindStringSubmatch(ok); m == nil || m[2] != "8" || !strings.Contains(ok, "a=recvonly\r\n") ||
		!strings.Contains(ok, "o=- ") {
		t.Fatalf("answer to the re-INVITE: %s", ok)
	}
}

func TestHangUpBeforeAnswerIsRefused(t *testing.T) {
	t.Parallel()

	p, _, svc := startWith(t, browsers(t))

	p.send(p.request("INVITE", "urn:service:sos", "<urn:service:sos>", "z9hG4bK-h", "1", "Content-Type: application/sdp\r\n", sdp))
	p.expect(180)

	deadline := time.Now().Add(5 * time.Second)
	for !errors.Is(svc.HangUp(t.Context(), 1, "taker@example.com"), calls.ErrNotAnswered) {
		if time.Now().After(deadline) {
			t.Fatal("hanging up a ringing call was not refused")
		}

		time.Sleep(10 * time.Millisecond)
	}
}

func TestCallWithoutUsableAudio(t *testing.T) {
	t.Parallel()

	p, st, svc := startWith(t, browsers(t))

	offer := "v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=-\r\nc=IN IP4 127.0.0.1\r\nt=0 0\r\nm=audio 4000 RTP/AVP 18\r\n"
	p.send(p.request("INVITE", "urn:service:sos", "<urn:service:sos>", "z9hG4bK-g", "1", "Content-Type: application/sdp\r\n", offer))
	p.expect(180)

	deadline := time.Now().Add(5 * time.Second)
	for st.first().ID == 0 {
		if time.Now().After(deadline) {
			t.Fatal("a call without usable audio was not stored")
		}

		time.Sleep(10 * time.Millisecond)
	}

	if _, err := svc.Answer(t.Context(), 1, "taker@example.com", "v=0"); !errors.Is(err, calls.ErrNoVoice) {
		t.Fatalf("answering a call without usable audio = %v", err)
	}
}

// RFC 3262 section 5
func TestReliableRingingOffersAudio(t *testing.T) {
	t.Parallel()

	p, _, _ := startWith(t, browsers(t))

	p.send(p.request("INVITE", "urn:service:sos", "<urn:service:sos>", "z9hG4bK-o", "1", "Require: 100rel\r\n", ""))

	ringing := p.expect(180)
	if m := mAudio.FindStringSubmatch(ringing); m == nil || m[1] == "0" || m[2] != "96 97 0 8 101" {
		t.Fatalf("reliable 180 offer: %s", ringing)
	}
}

func prack(p *phone, ringing, branch, cseq, body string) {
	extra := "RAck: " + header(ringing, "RSeq") + " 1 INVITE\r\n"
	if body != "" {
		extra += "Content-Type: application/sdp\r\n"
	}

	p.send(p.request("PRACK", strings.Trim(header(ringing, "Contact"), "<>"), header(ringing, "To"), branch, cseq, extra, body))
}

func phoneAnswer(port int) string {
	return "v=0\r\no=- 7 7 IN IP4 127.0.0.1\r\ns=-\r\nc=IN IP4 127.0.0.1\r\nt=0 0\r\nm=audio " + strconv.Itoa(port) +
		" RTP/AVP 0\r\n"
}

// RFC 3262 section 5
// RFC 3264 section 5.1
// RFC 6337 section 3.1.2
func TestReliableRingingOffersOnce(t *testing.T) {
	t.Parallel()

	p, _, _ := startWith(t, browsers(t))

	p.send(p.request("INVITE", "urn:service:sos", "<urn:service:sos>", "z9hG4bK-once", "1", "Require: 100rel\r\n", ""))

	first := p.expect(180)
	if mAudio.FindStringSubmatch(first) == nil {
		t.Fatalf("first reliable 180 without an offer: %s", first)
	}

	prack(p, first, "z9hG4bK-once-p", "2", phoneAnswer(4000))
	p.expect(200)

	next := p.next(func(m string) bool {
		return strings.HasPrefix(m, "SIP/2.0 180 ") && header(m, "RSeq") != header(first, "RSeq")
	})
	if strings.Contains(next, "m=audio") {
		t.Fatalf("a later 180 repeats the offer: %s", next)
	}
}

// RFC 3261 section 13.3.1.4
// RFC 3262 section 5
func TestOKAfterReliableOfferCarriesNoOffer(t *testing.T) {
	t.Parallel()

	p, st, svc := startWith(t, browsers(t))

	p.send(p.request("INVITE", "urn:service:sos", "<urn:service:sos>", "z9hG4bK-ok", "1", "Require: 100rel\r\n", ""))

	ringing := p.expect(180)

	deadline := time.Now().Add(5 * time.Second)
	for st.first().ID == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the call was not stored")
		}

		time.Sleep(10 * time.Millisecond)
	}

	_, browserOffer := newBrowser(t)

	done := make(chan error, 1)

	go func() {
		_, err := svc.Answer(t.Context(), 1, "taker@example.com", browserOffer)
		done <- err
	}()

	time.Sleep(200 * time.Millisecond)
	prack(p, ringing, "z9hG4bK-ok-p", "2", phoneAnswer(4000))

	ok := p.next(func(m string) bool {
		return strings.HasPrefix(m, "SIP/2.0 200 ") && strings.HasSuffix(header(m, "CSeq"), "INVITE")
	})
	if strings.Contains(ok, "m=audio") {
		t.Fatalf("the 200 OK carries a second offer: %s", ok)
	}

	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// RFC 3261 section 14.2
// RFC 3261 section 20.43
func TestUnacceptableReofferIsRefusedWithAWarning(t *testing.T) {
	t.Parallel()

	p, st, svc := startWith(t, browsers(t))
	c := answered(t, p, st, svc)

	offer := "v=0\r\no=- 1 2 IN IP4 127.0.0.1\r\ns=-\r\nc=IN IP4 127.0.0.1\r\nt=0 0\r\nm=audio 4000 RTP/AVP 18\r\n"
	p.send(p.request("INVITE", strings.Trim(header(c.ok, "Contact"), "<>"), header(c.ok, "To"), "z9hG4bK-g729", "3",
		"Content-Type: application/sdp\r\n", offer))

	refused := p.expect(488)
	if w := header(refused, "Warning"); !strings.HasPrefix(w, "305 ") || !strings.Contains(w, `"Incompatible media format"`) {
		t.Fatalf("Warning = %q", w)
	}
}

// RFC 3264 section 7
// RFC 3311 section 5.2
func TestOfferlessReinviteMovesTheMedia(t *testing.T) {
	t.Parallel()

	p, st, svc := startWith(t, browsers(t))
	c := answered(t, p, st, svc)

	moved, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = moved.Close() })

	p.send(p.request("INVITE", strings.Trim(header(c.ok, "Contact"), "<>"), header(c.ok, "To"), "z9hG4bK-3pcc", "3", "", ""))

	ok := p.expect(200)
	if m := mAudio.FindStringSubmatch(ok); m == nil || m[2] != "0 101" {
		t.Fatalf("offer in the 200 OK: %s", ok)
	}

	p.send(p.request("ACK", strings.Trim(header(ok, "Contact"), "<>"), header(ok, "To"), "z9hG4bK-3pcc-ack", "3",
		"Content-Type: application/sdp\r\n", phoneAnswer(moved.LocalAddr().(*net.UDPAddr).Port)))

	every(t, func(int) {
		_ = c.browser.track.WriteSample(pmedia.Sample{Data: fill(0x20), Duration: 20 * time.Millisecond})
	})

	buf := make([]byte, 1500)

	for {
		_ = moved.SetReadDeadline(time.Now().Add(10 * time.Second))

		n, err := moved.Read(buf)
		if err != nil {
			t.Fatalf("no call taker audio at the new address: %v", err)
		}

		var pkt rtp.Packet
		if pkt.Unmarshal(buf[:n]) == nil && pkt.PayloadType == 0 && len(pkt.Payload) == 160 {
			return
		}
	}
}
