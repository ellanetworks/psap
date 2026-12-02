package media

import (
	"errors"
	"math"
	"net"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	amrnb "github.com/VoiceBlender/goamr-nb"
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
		"pcma only":     {"m=audio 4000 RTP/AVP 8\r\n", "PCMA", 8, true},
		"interleaving":  {"m=audio 4000 RTP/AVP 96 0\r\na=rtpmap:96 AMR/8000\r\na=fmtp:96 octet-align=1;interleaving=4\r\n", "PCMU", 0, true},
		"two channels":  {"m=audio 4000 RTP/AVP 96 0\r\na=rtpmap:96 AMR/8000/2\r\n", "PCMU", 0, true},
		"bad mode-set":  {"m=audio 4000 RTP/AVP 96 8\r\na=rtpmap:96 AMR/8000\r\na=fmtp:96 mode-set=9\r\n", "PCMA", 8, true},
		"amr preferred": {"m=audio 4000 RTP/AVP 0 97\r\na=rtpmap:97 AMR/8000\r\n", "AMR", 97, true},
		"on hold":       {"m=audio 4000 RTP/AVP 0\r\na=sendonly\r\n", "PCMU", 0, false},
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
		"m=audio 4000 RTP/AVP 96 101\r\na=fmtp:96 octet-align=1;mode-set=7\r\n": {Encoding: "AMR", PayloadType: 96, Events: 101},
		"m=audio 4000 RTP/AVP 97\r\n":                                           {Encoding: "AMR", PayloadType: 97, Events: -1},
		"m=audio 4000 RTP/AVP 8\r\n":                                            {Encoding: "PCMA", PayloadType: 8, Events: -1},
	} {
		n, err := Answered([]byte(head + media))
		if err != nil || n.Format.Encoding != want.Encoding || n.Format.PayloadType != want.PayloadType ||
			n.Format.Events != want.Events || n.Remote != netip.MustParseAddrPort("192.0.2.10:4000") {
			t.Errorf("%q: negotiated %+v, %v", media, n, err)
		}
	}

	for _, media := range []string{"m=audio 0 RTP/AVP 0\r\n", "m=audio 4000 RTP/AVP 18\r\n"} {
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
		c, err := p.Listen(loopback)
		if err != nil {
			t.Fatal(err)
		}

		conns = append(conns, c)

		if port := c.LocalAddr().(*net.UDPAddr).Port; port%2 != 0 || port < p.Min || port > p.Max {
			t.Errorf("port %d", port)
		}
	}

	if _, err := p.Listen(loopback); !errors.Is(err, ErrNoPort) {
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
		c, err := ports.Listen(loopback)
		if err != nil {
			t.Fatal(err)
		}

		legs[i] = NewLeg(c)
		legs[i].Start(t.Context())
		t.Cleanup(legs[i].Close)
	}

	f := Format{Encoding: "AMR", PayloadType: 96, Events: -1, amr: amrParams{octetAlign: true}}
	for i, l := range legs {
		if err := l.Apply(Negotiated{Format: f, Remote: legs[1-i].Local(), Send: true}); err != nil {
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
