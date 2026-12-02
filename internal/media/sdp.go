package media

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	amrnb "github.com/VoiceBlender/goamr-nb"
	"github.com/ellanetworks/ims/sip/sdp"
)

var ErrNoCodec = errors.New("media: the offer has no audio stream in AMR, PCMU or PCMA")

type Local struct {
	Addr    netip.Addr
	Port    uint16
	Session uint64
	Version uint64
}

type Format struct {
	Encoding    string
	PayloadType uint8
	Events      int
	amr         amrParams
}

type Negotiated struct {
	Format  Format
	Receive []Format
	Remote  netip.AddrPort
	RTCP    netip.AddrPort
	Send    bool
	Frames  int
}

type amrParams struct {
	octetAlign, crc, robustSorting bool
	modeSet                        []amrnb.Mode
	changePeriod                   int
	changeNeighbor                 bool
}

func (f Format) equal(g Format) bool {
	return f.Encoding == g.Encoding && f.PayloadType == g.PayloadType && f.amr.octetAlign == g.amr.octetAlign &&
		f.amr.crc == g.amr.crc && f.amr.robustSorting == g.amr.robustSorting && slices.Equal(f.amr.modeSet, g.amr.modeSet) &&
		f.amr.changePeriod == g.amr.changePeriod && f.amr.changeNeighbor == g.amr.changeNeighbor
}

func (p amrParams) mode() amrnb.Mode {
	if len(p.modeSet) == 0 {
		return amrnb.Mode1220
	}

	return slices.Max(p.modeSet)
}

func (f Format) newCodec() (codec, error) {
	switch f.Encoding {
	case "PCMU":
		return g711{table: &ulawTable, enc: ulawEncode}, nil
	case "PCMA":
		return g711{table: &alawTable, enc: alawEncode}, nil
	case "AMR":
		return newAMR(f.amr)
	}

	return nil, fmt.Errorf("media: no codec for %s", f.Encoding)
}

const (
	offerEvents    = 101
	telephoneEvent = "telephone-event"
	plainRTP       = "RTP/AVP"
	framesPerPtime = 20
)

// RFC 3264 section 5.1
// RFC 4867 section 8.3.1
// RFC 4733 section 2.5.1.1
func Offer(l Local) []byte {
	return []byte(header(l) + "m=audio " + strconv.Itoa(int(l.Port)) + " RTP/AVP 96 97 0 8 101\r\n" +
		"a=rtpmap:96 AMR/8000\r\na=fmtp:96 octet-align=1;mode-change-capability=2;max-red=0\r\n" +
		"a=rtpmap:97 AMR/8000\r\na=fmtp:97 mode-change-capability=2;max-red=0\r\n" +
		"a=rtpmap:0 PCMU/8000\r\na=rtpmap:8 PCMA/8000\r\n" +
		"a=rtpmap:101 telephone-event/8000\r\na=fmtp:101 0-15\r\na=ptime:20\r\na=sendrecv\r\n")
}

// RFC 3264 section 5.1
func Offered() Negotiated {
	return Negotiated{Receive: []Format{
		{Encoding: "AMR", PayloadType: 96, Events: offerEvents, amr: amrParams{octetAlign: true}},
		{Encoding: "AMR", PayloadType: 97, Events: offerEvents},
		{Encoding: "PCMU", PayloadType: 0, Events: offerEvents},
		{Encoding: "PCMA", PayloadType: 8, Events: offerEvents},
	}, Frames: 1}
}

// RFC 3264 section 7
// RFC 3264 section 8.4
// RFC 4867 section 8.3.1
func Answered(answer []byte) (Negotiated, error) {
	s, err := sdp.Parse(answer)
	if err != nil {
		return Negotiated{}, err
	}

	for i, m := range s.Media {
		d, err := m.Desc()
		if err != nil || !usable(d) {
			continue
		}

		formats := supported(m)
		if len(formats) == 0 {
			return Negotiated{}, ErrNoCodec
		}

		return negotiated(s, i, formats[0], formats, s.MediaDirection(i).Reverse())
	}

	return Negotiated{}, ErrNoCodec
}

// RFC 3264 section 6.1
// RFC 3264 section 8.4
// RFC 4867 section 8.3.1
// RFC 4733 section 2.5.1.1
func Answer(offer []byte, l Local) ([]byte, Negotiated, error) {
	s, err := sdp.Parse(offer)
	if err != nil {
		return nil, Negotiated{}, err
	}

	var (
		b      strings.Builder
		chosen *Negotiated
	)

	b.WriteString(header(l))

	for i, m := range s.Media {
		d, err := m.Desc()
		if err != nil {
			return nil, Negotiated{}, err
		}

		if chosen == nil && usable(d) {
			if formats := supported(m); len(formats) > 0 {
				dir := s.MediaDirection(i).Reverse()

				n, err := negotiated(s, i, formats[0], formats[:1], dir)
				if err != nil {
					return nil, Negotiated{}, err
				}

				chosen = &n

				params, _ := m.Fmtp(strconv.Itoa(int(n.Format.PayloadType)))
				writeAudio(&b, l, d.Proto, n.Format, params, dir)

				continue
			}
		}

		b.WriteString("m=" + d.Type + " 0 " + d.Proto + " " + strings.Join(d.Formats[:min(1, len(d.Formats))], " ") + "\r\n")
	}

	if chosen == nil {
		return nil, Negotiated{}, ErrNoCodec
	}

	return []byte(b.String()), *chosen, nil
}

// RFC 3264 section 6.1
// RFC 3264 section 7
// RFC 3264 section 8.4
// RFC 4867 section 8.3.1
func negotiated(s *sdp.Session, i int, send Format, receive []Format, dir sdp.Direction) (Negotiated, error) {
	remote, err := s.RTPEndpoint(i)
	if err != nil {
		return Negotiated{}, err
	}

	rtcp, err := s.RTCPEndpoint(i)
	if err != nil {
		return Negotiated{}, err
	}

	return Negotiated{
		Format: send, Receive: receive, Remote: netip.AddrPortFrom(remote.Addr, remote.Port),
		RTCP: netip.AddrPortFrom(rtcp.Addr, rtcp.Port), Send: sends(dir) && !remote.Addr.IsUnspecified(),
		Frames: frames(s.Media[i]),
	}, nil
}

func usable(d sdp.MediaDesc) bool {
	return d.Type == "audio" && strings.EqualFold(d.Proto, plainRTP) && d.Port != 0
}

// RFC 3264 section 6.1
// RFC 4867 section 8.3.1
func frames(m *sdp.Media) int {
	n := 1

	if v, ok := m.Attr("ptime"); ok {
		if p, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && p > 0 {
			n = max(1, int(p+framesPerPtime/2)/framesPerPtime)
		}
	}

	if v, ok := m.Attr("maxptime"); ok {
		if p, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && p >= framesPerPtime {
			n = min(n, p/framesPerPtime)
		}
	}

	return min(n, maxFrames)
}

func header(l Local) string {
	network := "IP4"
	if l.Addr.Is6() {
		network = "IP6"
	}

	addr := l.Addr.String()

	return "v=0\r\no=- " + strconv.FormatUint(l.Session, 10) + " " + strconv.FormatUint(l.Version, 10) + " IN " + network + " " +
		addr + "\r\ns=-\r\nc=IN " + network + " " + addr + "\r\nt=0 0\r\n"
}

func writeAudio(b *strings.Builder, l Local, proto string, f Format, params string, dir sdp.Direction) {
	pt := strconv.Itoa(int(f.PayloadType))

	formats := pt
	if f.Events >= 0 {
		formats += " " + strconv.Itoa(f.Events)
	}

	b.WriteString("m=audio " + strconv.Itoa(int(l.Port)) + " " + proto + " " + formats + "\r\n")
	b.WriteString("a=rtpmap:" + pt + " " + f.Encoding + "/8000\r\n")

	if f.Encoding == "AMR" {
		b.WriteString("a=fmtp:" + pt + " " + amrAnswer(sdp.ParseFormatParams(params)) + "\r\n")
	}

	if f.Events >= 0 {
		ev := strconv.Itoa(f.Events)
		b.WriteString("a=rtpmap:" + ev + " telephone-event/8000\r\na=fmtp:" + ev + " 0-15\r\n")
	}

	b.WriteString("a=ptime:20\r\na=" + string(dir) + "\r\n")
}

func sends(d sdp.Direction) bool {
	return d == sdp.SendRecv || d == sdp.SendOnly
}

// RFC 3264 section 5.1
// RFC 4867 section 8.1
func supported(m *sdp.Media) []Format {
	codecs, _ := m.Codecs()

	events := -1

	for _, c := range codecs {
		if strings.EqualFold(c.Encoding, telephoneEvent) && c.ClockRate == SampleRate {
			events = int(c.Payload)
			break
		}
	}

	var out []Format

	for _, c := range codecs {
		if c.ClockRate != SampleRate {
			continue
		}

		switch name := strings.ToUpper(c.Encoding); name {
		case "PCMU", "PCMA":
			out = append(out, Format{Encoding: name, PayloadType: c.Payload, Events: events})
		case "AMR":
			if c.Params != "" && c.Params != "1" {
				continue
			}

			params, _ := m.Fmtp(strconv.Itoa(int(c.Payload)))
			if p, ok := amrOf(params); ok {
				out = append(out, Format{Encoding: "AMR", PayloadType: c.Payload, Events: events, amr: p})
			}
		}
	}

	return out
}

// RFC 4867 section 8.1
func amrOf(fmtp string) (amrParams, bool) {
	ps := sdp.ParseFormatParams(fmtp)

	if ps.Has("interleaving") {
		return amrParams{}, false
	}

	if v, ok := ps.Get("channels"); ok && v != "1" {
		return amrParams{}, false
	}

	p := amrParams{
		octetAlign: flag(ps, "octet-align"), crc: flag(ps, "crc"), robustSorting: flag(ps, "robust-sorting"),
		changeNeighbor: flag(ps, "mode-change-neighbor"),
	}

	if v, ok := ps.Get("mode-change-period"); ok {
		switch v {
		case "1":
		case "2":
			p.changePeriod = 2
		default:
			return amrParams{}, false
		}
	}

	if v, ok := ps.Get("mode-set"); ok {
		for m := range strings.SplitSeq(v, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(m))
			if err != nil || !amrnb.Mode(n).Valid() {
				return amrParams{}, false
			}

			p.modeSet = append(p.modeSet, amrnb.Mode(n))
		}
	}

	return p, true
}

func flag(ps sdp.FormatParams, name string) bool {
	v, _ := ps.Get(name)

	return v == "1"
}

// RFC 4867 section 8.3.1
func amrAnswer(ps sdp.FormatParams) string {
	var out []string

	for _, name := range []string{"octet-align", "mode-set", "crc", "robust-sorting", "channels"} {
		if v, ok := ps.Get(name); ok {
			out = append(out, name+"="+v)
		}
	}

	return strings.Join(append(out, "mode-change-capability=2", "max-red=0"), ";")
}
