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
	Format Format
	Remote netip.AddrPort
	Send   bool
}

type amrParams struct {
	octetAlign, crc, robustSorting bool
	modeSet                        []amrnb.Mode
	changePeriod                   int
	changeNeighbor                 bool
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
	offerAMROctet  = 96
	offerAMR       = 97
	offerEvents    = 101
	telephoneEvent = "telephone-event"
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
func Answered(answer []byte) (Negotiated, error) {
	s, err := sdp.Parse(answer)
	if err != nil {
		return Negotiated{}, err
	}

	if len(s.Media) == 0 {
		return Negotiated{}, ErrNoCodec
	}

	m := s.Media[0]

	d, err := m.Desc()
	if err != nil || d.Port == 0 || len(d.Formats) == 0 {
		return Negotiated{}, ErrNoCodec
	}

	f := Format{Events: -1}

	if slices.Contains(d.Formats, strconv.Itoa(offerEvents)) {
		f.Events = offerEvents
	}

	for _, v := range d.Formats {
		pt, err := strconv.ParseUint(v, 10, 8)
		if err != nil {
			continue
		}

		if f.Encoding, f.amr.octetAlign = offered(pt); f.Encoding != "" {
			f.PayloadType = uint8(pt)
			break
		}
	}

	if f.Encoding == "" {
		return Negotiated{}, ErrNoCodec
	}

	if f.Encoding == "AMR" {
		if params, ok := m.Fmtp(strconv.Itoa(int(f.PayloadType))); ok {
			if p, ok := amrOf(params); ok {
				f.amr.modeSet, f.amr.changePeriod = p.modeSet, p.changePeriod
			}
		}
	}

	remote, err := s.RTPEndpoint(0)
	if err != nil {
		return Negotiated{}, err
	}

	return Negotiated{Format: f, Remote: netip.AddrPortFrom(remote.Addr, remote.Port), Send: sends(s.MediaDirection(0).Reverse())}, nil
}

func offered(pt uint64) (string, bool) {
	switch pt {
	case offerAMROctet:
		return "AMR", true
	case offerAMR:
		return "AMR", false
	case 0:
		return "PCMU", false
	case 8:
		return "PCMA", false
	}

	return "", false
}

// RFC 3264 section 6.1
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

		if chosen == nil && d.Type == "audio" && d.IsRTP() && !d.IsTCP() && d.Port != 0 {
			if f, fmtp, ok := pick(m); ok {
				remote, err := s.RTPEndpoint(i)
				if err != nil {
					return nil, Negotiated{}, err
				}

				dir := s.MediaDirection(i).Reverse()
				chosen = &Negotiated{Format: f, Remote: netip.AddrPortFrom(remote.Addr, remote.Port), Send: sends(dir)}

				writeAudio(&b, l, d.Proto, f, fmtp, dir)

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

func header(l Local) string {
	network := "IP4"
	if l.Addr.Is6() {
		network = "IP6"
	}

	addr := l.Addr.String()

	return "v=0\r\no=- " + strconv.FormatUint(l.Session, 10) + " " + strconv.FormatUint(l.Version, 10) + " IN " + network + " " +
		addr + "\r\ns=-\r\nc=IN " + network + " " + addr + "\r\nt=0 0\r\n"
}

func writeAudio(b *strings.Builder, l Local, proto string, f Format, fmtp string, dir sdp.Direction) {
	pt := strconv.Itoa(int(f.PayloadType))

	formats := pt
	if f.Events >= 0 {
		formats += " " + strconv.Itoa(f.Events)
	}

	b.WriteString("m=audio " + strconv.Itoa(int(l.Port)) + " " + proto + " " + formats + "\r\n")
	b.WriteString("a=rtpmap:" + pt + " " + f.Encoding + "/8000\r\n")

	if fmtp != "" {
		b.WriteString("a=fmtp:" + pt + " " + fmtp + "\r\n")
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

func pick(m *sdp.Media) (Format, string, bool) {
	codecs, _ := m.Codecs()

	f := Format{Events: -1}

	for _, c := range codecs {
		if strings.EqualFold(c.Encoding, telephoneEvent) && c.ClockRate == SampleRate && f.Events < 0 {
			f.Events = int(c.Payload)
		}
	}

	for _, c := range codecs {
		if !strings.EqualFold(c.Encoding, "AMR") || c.ClockRate != SampleRate || c.Params != "" && c.Params != "1" {
			continue
		}

		params, _ := m.Fmtp(strconv.Itoa(int(c.Payload)))

		p, ok := amrOf(params)
		if !ok {
			continue
		}

		f.Encoding, f.PayloadType, f.amr = "AMR", c.Payload, p

		return f, amrAnswer(sdp.ParseFormatParams(params)), true
	}

	for _, c := range codecs {
		if name := strings.ToUpper(c.Encoding); (name == "PCMU" || name == "PCMA") && c.ClockRate == SampleRate {
			f.Encoding, f.PayloadType = name, c.Payload

			return f, "", true
		}
	}

	return Format{}, "", false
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

	for _, name := range []string{"octet-align", "mode-set", "mode-change-period", "crc", "robust-sorting"} {
		if v, ok := ps.Get(name); ok {
			out = append(out, name+"="+v)
		}
	}

	return strings.Join(append(out, "mode-change-capability=2", "max-red=0"), ";")
}
