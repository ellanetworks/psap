package media

import (
	"errors"
	"math"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	amrnb "github.com/VoiceBlender/goamr-nb"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
)

// RFC 3551 section 4.5.14
func TestG711(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		pcm        int16
		ulaw, alaw byte
	}{
		{0, 0xFF, 0xD5},
		{-1, 0x7F, 0x55},
		{32767, 0x80, 0xAA},
		{-32768, 0x00, 0x2A},
		{1000, 0xCE, 0xFA},
	} {
		if got := ulawEncode(tc.pcm); got != tc.ulaw {
			t.Errorf("ulawEncode(%d) = %#x, want %#x", tc.pcm, got, tc.ulaw)
		}

		if got := alawEncode(tc.pcm); got != tc.alaw {
			t.Errorf("alawEncode(%d) = %#x, want %#x", tc.pcm, got, tc.alaw)
		}
	}

	for i := range 256 {
		b := byte(i)

		if b != 0x7F && ulawEncode(ulawTable[b]) != b {
			t.Errorf("µ-law %#x does not survive a round trip", b)
		}

		if alawEncode(alawTable[b]) != b {
			t.Errorf("A-law %#x does not survive a round trip", b)
		}
	}
}

const phoneOffer = "v=0\r\no=- 9 9 IN IP4 192.0.2.10\r\ns=-\r\nc=IN IP4 192.0.2.10\r\nt=0 0\r\n" +
	"m=audio 40000 RTP/AVP 104 102 105 100 101\r\nb=AS:41\r\n" +
	"a=rtpmap:104 AMR-WB/16000\r\na=fmtp:104 mode-change-capability=2;max-red=0\r\n" +
	"a=rtpmap:102 AMR/8000\r\na=fmtp:102 mode-set=0,2,4,7;octet-align=1;mode-change-capability=2;max-red=0;foo=bar\r\n" +
	"a=rtpmap:105 telephone-event/16000\r\na=rtpmap:100 telephone-event/8000\r\na=fmtp:100 0-15\r\n" +
	"a=rtpmap:101 AMR/8000\r\na=ptime:20\r\na=maxptime:240\r\na=sendrecv\r\n" +
	"m=text 40010 RTP/AVP 98\r\na=rtpmap:98 t140/1000\r\n"

// RFC 3264 section 6.1
// RFC 4867 section 8.3.1
func TestAnswer(t *testing.T) {
	t.Parallel()

	local := Local{Addr: netip.MustParseAddr("192.0.2.1"), Port: 20000, Session: 5, Version: 6}

	answer, n, err := Answer([]byte(phoneOffer), local)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"o=- 5 6 IN IP4 192.0.2.1\r\n", "c=IN IP4 192.0.2.1\r\n", "m=audio 20000 RTP/AVP 102 100\r\n",
		"a=rtpmap:102 AMR/8000\r\n", "a=fmtp:102 octet-align=1;mode-set=0,2,4,7;mode-change-capability=2;max-red=0\r\n",
		"a=rtpmap:100 telephone-event/8000\r\n", "a=sendrecv\r\n", "m=text 0 RTP/AVP 98\r\n",
	} {
		if !strings.Contains(string(answer), want) {
			t.Errorf("answer lacks %q:\n%s", want, answer)
		}
	}

	if strings.Contains(string(answer), "foo") {
		t.Errorf("answer keeps an unknown parameter:\n%s", answer)
	}

	if n.Format.Encoding != "AMR" || n.Format.PayloadType != 102 || n.Format.Events != 100 || !n.Send ||
		n.Remote != netip.MustParseAddrPort("192.0.2.10:40000") || !n.Format.amr.octetAlign ||
		n.Format.amr.mode() != amrnb.Mode1220 {
		t.Fatalf("negotiated = %+v", n)
	}
}

func TestAnswerChoices(t *testing.T) {
	t.Parallel()

	local := Local{Addr: netip.MustParseAddr("2001:db8::1"), Port: 20002}
	head := "v=0\r\no=- 1 1 IN IP6 2001:db8::2\r\ns=-\r\nc=IN IP6 2001:db8::2\r\nt=0 0\r\n"

	for name, tc := range map[string]struct {
		media    string
		encoding string
		pt       uint8
		send     bool
	}{
		"pcma only":    {"m=audio 4000 RTP/AVP 8\r\n", "PCMA", 8, true},
		"interleaving": {"m=audio 4000 RTP/AVP 96 0\r\na=rtpmap:96 AMR/8000\r\na=fmtp:96 octet-align=1;interleaving=4\r\n", "PCMU", 0, true},
		"two channels": {"m=audio 4000 RTP/AVP 96 0\r\na=rtpmap:96 AMR/8000/2\r\n", "PCMU", 0, true},
		"bad mode-set": {"m=audio 4000 RTP/AVP 96 8\r\na=rtpmap:96 AMR/8000\r\na=fmtp:96 mode-set=9\r\n", "PCMA", 8, true},
		"offer order":  {"m=audio 4000 RTP/AVP 0 97\r\na=rtpmap:97 AMR/8000\r\n", "PCMU", 0, true},
		"on hold":      {"m=audio 4000 RTP/AVP 0\r\na=sendonly\r\n", "PCMU", 0, false},
		"savp first":   {"m=audio 4000 RTP/SAVP 0\r\na=crypto:1 AES_CM_128_HMAC_SHA1_80 inline:x\r\nm=audio 4002 RTP/AVP 8\r\n", "PCMA", 8, true},
	} {
		_, n, err := Answer([]byte(head+tc.media), local)
		if err != nil || n.Format.Encoding != tc.encoding || n.Format.PayloadType != tc.pt || n.Send != tc.send {
			t.Errorf("%s: negotiated %+v, %v", name, n, err)
		}
	}

	answer, _, err := Answer([]byte(head+"m=audio 4000 RTP/AVP 0\r\na=sendonly\r\n"), local)
	if err != nil || !strings.Contains(string(answer), "a=recvonly\r\n") || !strings.Contains(string(answer), "c=IN IP6 2001:db8::1\r\n") {
		t.Fatalf("answer to a hold: %s, %v", answer, err)
	}

	for name, offer := range map[string]string{
		"g729":     "m=audio 4000 RTP/AVP 18\r\n",
		"disabled": "m=audio 0 RTP/AVP 0\r\n",
		"video":    "m=video 4000 RTP/AVP 96\r\na=rtpmap:96 H264/90000\r\n",
		"amr-wb":   "m=audio 4000 RTP/AVP 104\r\na=rtpmap:104 AMR-WB/16000\r\n",
		"srtp":     "m=audio 4000 RTP/SAVP 0\r\na=crypto:1 AES_CM_128_HMAC_SHA1_80 inline:x\r\n",
		"dtls":     "m=audio 4000 UDP/TLS/RTP/SAVPF 0\r\n",
	} {
		if _, _, err := Answer([]byte(head+offer), local); !errors.Is(err, ErrNoCodec) {
			t.Errorf("%s: err = %v, want ErrNoCodec", name, err)
		}
	}

	if _, _, err := Answer([]byte("nonsense"), local); err == nil {
		t.Error("a malformed offer was answered")
	}
}

// RFC 3264 section 5.1
func TestOfferAndAnswered(t *testing.T) {
	t.Parallel()

	offer := string(Offer(Local{Addr: netip.MustParseAddr("192.0.2.1"), Port: 20004, Session: 1, Version: 2}))
	if !strings.Contains(offer, "m=audio 20004 RTP/AVP 96 97 0 8 101\r\n") {
		t.Fatalf("offer: %s", offer)
	}

	head := "v=0\r\no=- 1 1 IN IP4 192.0.2.10\r\ns=-\r\nc=IN IP4 192.0.2.10\r\nt=0 0\r\n"

	for media, want := range map[string]Format{
		"m=audio 4000 RTP/AVP 96 101\r\na=rtpmap:96 AMR/8000\r\na=fmtp:96 octet-align=1;mode-set=7\r\n" +
			"a=rtpmap:101 telephone-event/8000\r\n": {Encoding: "AMR", PayloadType: 96, Events: 101},
		"m=audio 4000 RTP/AVP 97\r\na=rtpmap:97 AMR/8000\r\n": {Encoding: "AMR", PayloadType: 97, Events: -1},
		"m=audio 4000 RTP/AVP 8\r\n":                          {Encoding: "PCMA", PayloadType: 8, Events: -1},
	} {
		n, err := Answered([]byte(head + media))
		if err != nil || n.Format.Encoding != want.Encoding || n.Format.PayloadType != want.PayloadType ||
			n.Format.Events != want.Events || n.Remote != netip.MustParseAddrPort("192.0.2.10:4000") {
			t.Errorf("%q: negotiated %+v, %v", media, n, err)
		}
	}

	for _, media := range []string{
		"m=audio 0 RTP/AVP 0\r\n", "m=audio 4000 RTP/AVP 18\r\n", "m=audio 4000 RTP/AVP 96\r\n", "m=audio 4000 RTP/SAVP 0\r\n",
	} {
		if _, err := Answered([]byte(head + media)); err == nil {
			t.Errorf("%q was accepted", media)
		}
	}
}

// RFC 3550 section 11
func TestPorts(t *testing.T) {
	t.Parallel()

	p := Ports{Min: 41000, Max: 41003}
	loopback := netip.MustParseAddr("127.0.0.1")

	var conns []*net.UDPConn

	for range 2 {
		data, control, err := p.Listen(loopback)
		if err != nil {
			t.Fatal(err)
		}

		conns = append(conns, data, control)

		port := data.LocalAddr().(*net.UDPAddr).Port
		if port%2 != 0 || port < p.Min || port > p.Max || control.LocalAddr().(*net.UDPAddr).Port != port+1 {
			t.Errorf("ports %s and %s", data.LocalAddr(), control.LocalAddr())
		}
	}

	if _, _, err := p.Listen(loopback); !errors.Is(err, ErrNoPort) {
		t.Errorf("a third port in a range of two = %v", err)
	}

	for _, c := range conns {
		_ = c.Close()
	}
}

func tone(i int) []int16 {
	pcm := make([]int16, FrameSamples)
	for j := range pcm {
		pcm[j] = int16(8000 * math.Sin(2*math.Pi*440*float64(i*FrameSamples+j)/SampleRate))
	}

	return pcm
}

// RFC 4867 section 4.1
func TestLegsCarryAMR(t *testing.T) {
	t.Parallel()

	loopback := netip.MustParseAddr("127.0.0.1")
	ports := Ports{Min: 42000, Max: 42998}

	var legs [2]*Leg

	for i := range legs {
		data, control, err := ports.Listen(loopback)
		if err != nil {
			t.Fatal(err)
		}

		legs[i] = NewLeg(data, control)
		legs[i].Start(t.Context())
		t.Cleanup(legs[i].Close)
	}

	f := Format{Encoding: "AMR", PayloadType: 96, Events: -1, amr: amrParams{octetAlign: true}}
	for i, l := range legs {
		if err := l.Apply(Negotiated{Format: f, Remote: legs[1-i].Local(), Send: true, Frames: 1}); err != nil {
			t.Fatal(err)
		}
	}

	var (
		mu     sync.Mutex
		energy float64
		frames int
	)

	legs[1].SetSink(func(pcm []int16) {
		mu.Lock()
		defer mu.Unlock()

		frames++

		for _, s := range pcm {
			energy += float64(s) * float64(s)
		}
	})

	for i := range 50 {
		legs[0].Write(tone(i))
		time.Sleep(frameInterval)
	}

	mu.Lock()
	defer mu.Unlock()

	if frames < 25 || energy/float64(frames*FrameSamples) < 1e6 {
		t.Fatalf("heard %d frames with mean energy %.0f", frames, energy/float64(max(frames, 1)*FrameSamples))
	}
}

const sdpHead = "v=0\r\no=- 1 1 IN IP4 192.0.2.10\r\ns=-\r\nc=IN IP4 192.0.2.10\r\nt=0 0\r\n"

// RFC 3264 section 6.1
// RFC 4867 section 8.3.1
func TestAnswerPacketization(t *testing.T) {
	t.Parallel()

	local := Local{Addr: netip.MustParseAddr("192.0.2.1"), Port: 20000}

	for attrs, want := range map[string]int{
		"":                                1,
		"a=ptime:40\r\n":                  2,
		"a=ptime:30\r\n":                  2,
		"a=ptime:10\r\n":                  1,
		"a=ptime:60\r\na=maxptime:40\r\n": 2,
		"a=ptime:1000\r\n":                maxFrames,
	} {
		_, n, err := Answer([]byte(sdpHead+"m=audio 4000 RTP/AVP 0\r\n"+attrs), local)
		if err != nil || n.Frames != want {
			t.Errorf("%q: frames %d, %v, want %d", attrs, n.Frames, err, want)
		}
	}
}

// RFC 4867 section 8.3.1
func TestAnswerAMRParameters(t *testing.T) {
	t.Parallel()

	offer := sdpHead + "m=audio 4000 RTP/AVP 96\r\na=rtpmap:96 AMR/8000/1\r\n" +
		"a=fmtp:96 octet-align=1;channels=1;mode-change-period=2;mode-change-neighbor=1;mode-set=0,2,4\r\n"

	answer, n, err := Answer([]byte(offer), Local{Addr: netip.MustParseAddr("192.0.2.1"), Port: 20000})
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(answer), "a=fmtp:96 octet-align=1;mode-set=0,2,4;channels=1;mode-change-capability=2;max-red=0\r\n") {
		t.Errorf("answer:\n%s", answer)
	}

	if strings.Contains(string(answer), "mode-change-period") || strings.Contains(string(answer), "mode-change-neighbor") {
		t.Errorf("answer declares what the offerer requires:\n%s", answer)
	}

	if n.Format.amr.changePeriod != 2 || !n.Format.amr.changeNeighbor || len(n.Format.amr.modeSet) != 3 {
		t.Errorf("negotiated %+v", n.Format.amr)
	}
}

// RFC 3264 section 8.4
func TestHoldAddress(t *testing.T) {
	t.Parallel()

	held := strings.Replace(sdpHead, "c=IN IP4 192.0.2.10", "c=IN IP4 0.0.0.0", 1) + "m=audio 4000 RTP/AVP 0\r\n"

	if _, n, err := Answer([]byte(held), Local{Addr: netip.MustParseAddr("192.0.2.1"), Port: 20000}); err != nil || n.Send {
		t.Errorf("answer to 0.0.0.0: %+v, %v", n, err)
	}

	if n, err := Answered([]byte(held)); err != nil || n.Send {
		t.Errorf("answer with 0.0.0.0: %+v, %v", n, err)
	}

	if n, err := Answered([]byte(sdpHead + "m=audio 4000 RTP/AVP 0\r\n")); err != nil || !n.Send {
		t.Errorf("answer with an address: %+v, %v", n, err)
	}
}

// RFC 3264 section 7
// RFC 3605 section 2.1
// RFC 4867 section 8.3.1
func TestAnsweredReadsTheAnswer(t *testing.T) {
	t.Parallel()

	n, err := Answered([]byte(sdpHead + "m=video 0 RTP/AVP 31\r\nm=audio 4000 RTP/AVP 118 0 8\r\na=rtpmap:118 AMR/8000\r\n" +
		"a=fmtp:118 octet-align=1;mode-change-neighbor=1;mode-change-period=2\r\na=ptime:40\r\na=rtcp:5001 IN IP4 192.0.2.20\r\n"))
	if err != nil {
		t.Fatal(err)
	}

	if n.Format.Encoding != "AMR" || n.Format.PayloadType != 118 || !n.Format.amr.octetAlign || !n.Format.amr.changeNeighbor ||
		n.Format.amr.changePeriod != 2 || n.Frames != 2 || n.RTCP != netip.MustParseAddrPort("192.0.2.20:5001") {
		t.Fatalf("negotiated %+v", n)
	}

	var pts []uint8
	for _, f := range n.Receive {
		pts = append(pts, f.PayloadType)
	}

	if !slices.Equal(pts, []uint8{118, 0, 8}) {
		t.Errorf("receive %v", pts)
	}

	if n, err := Answered([]byte(sdpHead + "m=audio 4000 RTP/AVP 0\r\n")); err != nil || n.RTCP != netip.MustParseAddrPort("192.0.2.10:4001") {
		t.Errorf("default RTCP: %+v, %v", n, err)
	}
}

func newTestLeg(t *testing.T) *Leg {
	t.Helper()

	data, control, err := Ports{Min: 43000, Max: 43998}.Listen(netip.MustParseAddr("127.0.0.1"))
	if err != nil {
		t.Fatal(err)
	}

	l := NewLeg(data, control)
	l.Start(t.Context())
	t.Cleanup(l.Close)

	return l
}

func udp(t *testing.T) *net.UDPConn {
	t.Helper()

	c, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = c.Close() })

	return c
}

func addr(c *net.UDPConn) netip.AddrPort {
	return c.LocalAddr().(*net.UDPAddr).AddrPort()
}

func next(t *testing.T, c *net.UDPConn) *rtp.Packet {
	t.Helper()

	buf := make([]byte, maxPacket)

	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))

	n, err := c.Read(buf)
	if err != nil {
		t.Fatal(err)
	}

	var p rtp.Packet
	if err := p.Unmarshal(buf[:n]); err != nil {
		t.Fatal(err)
	}

	return &p
}

func sendG711(t *testing.T, to netip.AddrPort, from *net.UDPConn, pt uint8, seq uint16) {
	t.Helper()

	payload := make([]byte, FrameSamples)
	for i := range payload {
		payload[i] = ulawEncode(tone(int(seq))[i])
	}

	if pt == 8 {
		for i := range payload {
			payload[i] = alawEncode(tone(int(seq))[i])
		}
	}

	raw, _ := (&rtp.Packet{Header: rtp.Header{
		Version: 2, PayloadType: pt, SequenceNumber: seq, Timestamp: uint32(seq) * FrameSamples,
		SSRC: 7,
	}, Payload: payload}).Marshal()

	if _, err := from.WriteToUDPAddrPort(raw, to); err != nil {
		t.Fatal(err)
	}
}

// RFC 3264 section 5.1
// RFC 3264 section 7
// RFC 3550 section 11
func TestLegNeitherLatchesNorFiltersSources(t *testing.T) {
	t.Parallel()

	l := newTestLeg(t)
	target, other := udp(t), udp(t)

	heard := make(chan struct{}, 64)

	l.SetSink(func([]int16) { heard <- struct{}{} })

	pcmuF, pcmaF := Format{Encoding: "PCMU", PayloadType: 0, Events: -1}, Format{Encoding: "PCMA", PayloadType: 8, Events: -1}
	if err := l.Apply(Negotiated{Format: pcmuF, Receive: []Format{pcmuF, pcmaF}, Remote: addr(target), Send: true, Frames: 1}); err != nil {
		t.Fatal(err)
	}

	for seq := range uint16(5) {
		sendG711(t, l.Local(), other, 8, seq)
	}

	select {
	case <-heard:
	case <-time.After(2 * time.Second):
		t.Fatal("the leg did not play PCMA from a source other than the SDP address")
	}

	l.Write(tone(0))

	if p := next(t, target); p.PayloadType != 0 {
		t.Fatalf("sent payload type %d", p.PayloadType)
	}

	_ = other.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if _, err := other.Read(make([]byte, maxPacket)); err == nil {
		t.Fatal("the leg sent to the source port of the RTP it received")
	}
}

// RFC 3264 section 6.1
func TestLegPacketization(t *testing.T) {
	t.Parallel()

	l := newTestLeg(t)
	target := udp(t)

	f := Format{Encoding: "PCMU", PayloadType: 0, Events: -1}
	if err := l.Apply(Negotiated{Format: f, Receive: []Format{f}, Remote: addr(target), Send: true, Frames: 2}); err != nil {
		t.Fatal(err)
	}

	for i := range 4 {
		l.Write(tone(i))
	}

	a, b := next(t, target), next(t, target)
	if len(a.Payload) != 2*FrameSamples || b.Timestamp-a.Timestamp != 2*FrameSamples || b.SequenceNumber != a.SequenceNumber+1 {
		t.Fatalf("packets of %d bytes, %d samples apart", len(a.Payload), b.Timestamp-a.Timestamp)
	}
}

// RFC 3264 section 8.4
func TestLegOnHoldSendsNothing(t *testing.T) {
	t.Parallel()

	l := newTestLeg(t)
	target := udp(t)

	f := Format{Encoding: "PCMU", PayloadType: 0, Events: -1}
	if err := l.Apply(Negotiated{Format: f, Receive: []Format{f}, Remote: addr(target), Frames: 1}); err != nil {
		t.Fatal(err)
	}

	l.Write(tone(0))

	_ = target.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if _, err := target.Read(make([]byte, maxPacket)); err == nil {
		t.Fatal("a leg on hold sent RTP")
	}
}

// RFC 4867 section 8.1
// RFC 4867 section 8.3.1
func TestLegRebuildsAChangedAMRFormat(t *testing.T) {
	t.Parallel()

	l := newTestLeg(t)

	f := Format{Encoding: "AMR", PayloadType: 96, Events: -1, amr: amrParams{octetAlign: true}}
	apply := func(f Format) codec {
		if err := l.Apply(Negotiated{Format: f, Receive: []Format{f}, Frames: 1}); err != nil {
			t.Fatal(err)
		}

		return l.codecs[96]
	}

	first := apply(f)
	if apply(f) != first {
		t.Error("the same format rebuilt the codec")
	}

	f.amr.modeSet = []amrnb.Mode{amrnb.Mode0475}
	if limited := apply(f); limited == first || limited.(*amr).enc.Mode() != amrnb.Mode0475 {
		t.Error("a new mode-set kept the old encoder")
	}

	f.amr.crc = true
	if apply(f).(*amr).dec == nil {
		t.Error("no decoder")
	}
}

// RFC 3550 section 6.4.1
// RFC 3550 section 6.6
// RFC 3550 section A.3
func TestLegReportsAndSaysGoodbye(t *testing.T) {
	t.Parallel()

	l := newTestLeg(t)
	target, control, peer := udp(t), udp(t), udp(t)

	f := Format{Encoding: "PCMU", PayloadType: 0, Events: -1}
	if err := l.Apply(Negotiated{Format: f, Receive: []Format{f}, Remote: addr(target), RTCP: addr(control), Send: true, Frames: 1}); err != nil {
		t.Fatal(err)
	}

	for _, seq := range []uint16{10, 11, 13} {
		sendG711(t, l.Local(), peer, 0, seq)
	}

	l.Write(tone(0))
	next(t, target)

	deadline := time.Now().Add(time.Second)

	for {
		l.mu.Lock()
		count := l.stats.count
		l.mu.Unlock()

		if count == 3 || time.Now().After(deadline) {
			break
		}

		time.Sleep(10 * time.Millisecond)
	}

	l.Close()

	buf := make([]byte, maxPacket)

	_ = control.SetReadDeadline(time.Now().Add(2 * time.Second))

	n, err := control.Read(buf)
	if err != nil {
		t.Fatal(err)
	}

	packets, err := rtcp.Unmarshal(buf[:n])
	if err != nil || len(packets) != 3 {
		t.Fatalf("RTCP %v, %v", packets, err)
	}

	sr, ok := packets[0].(*rtcp.SenderReport)
	if !ok || sr.PacketCount != 1 || sr.OctetCount != FrameSamples || len(sr.Reports) != 1 {
		t.Fatalf("first packet %+v", packets[0])
	}

	if r := sr.Reports[0]; r.SSRC != 7 || r.TotalLost != 1 || r.LastSequenceNumber != 13 || r.FractionLost != 64 {
		t.Errorf("report %+v", r)
	}

	if _, ok := packets[1].(*rtcp.SourceDescription); !ok {
		t.Errorf("second packet %T", packets[1])
	}

	if bye, ok := packets[2].(*rtcp.Goodbye); !ok || len(bye.Sources) != 1 || bye.Sources[0] != sr.SSRC {
		t.Errorf("third packet %+v", packets[2])
	}
}
