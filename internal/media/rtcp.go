package media

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"math"
	"net"
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/rtp"
)

const (
	minReportInterval     = 5 * time.Second
	firstReportInterval   = minReportInterval / 2
	reportCompensation    = math.E - 1.5
	ntpEpochOffset        = 2208988800
	maxSequenceDropout    = 3000
	maxSequenceMisorder   = 100
	sequenceModulo        = 1 << 16
	jitterGain            = 16
	maxCumulativeLost     = 1<<23 - 1
	minCumulativeLost     = -(1 << 23)
	lostMask              = 1<<24 - 1
	delayUnitsPerSecond   = 65536
	fractionLostScale     = 8
	reportJitterRangeLow  = 0.5
	reportJitterRangeSpan = 1.0
)

type stats struct {
	source        uint32
	active        bool
	baseSeq       uint32
	maxSeq        uint16
	cycles        uint32
	count         uint32
	expectedPrior uint32
	receivedPrior uint32
	transit       int64
	jitter        float64
	lsr           uint32
	lsrAt         time.Time

	packets   uint32
	octets    uint32
	lastTS    uint32
	lastAt    time.Time
	sentSince bool
}

// RFC 3550 section 6.4.1
// RFC 3550 section A.1
// RFC 3550 section A.8
func (s *stats) received(h *rtp.Header, now time.Time) {
	if !s.active || h.SSRC != s.source {
		*s = stats{
			source: h.SSRC, active: true, baseSeq: uint32(h.SequenceNumber), maxSeq: h.SequenceNumber,
			transit: arrival(now) - int64(h.Timestamp),
			packets: s.packets, octets: s.octets, lastTS: s.lastTS, lastAt: s.lastAt, sentSince: s.sentSince,
		}
		s.count = 1

		return
	}

	switch delta := h.SequenceNumber - s.maxSeq; {
	case delta < maxSequenceDropout:
		if h.SequenceNumber < s.maxSeq {
			s.cycles += sequenceModulo
		}

		s.maxSeq = h.SequenceNumber
	case delta <= sequenceModulo-maxSequenceMisorder:
		s.baseSeq, s.maxSeq, s.cycles, s.count = uint32(h.SequenceNumber), h.SequenceNumber, 0, 0
		s.expectedPrior, s.receivedPrior = 0, 0
	}

	s.count++

	transit := arrival(now) - int64(h.Timestamp)
	d := math.Abs(float64(transit - s.transit))
	s.transit = transit
	s.jitter += (d - s.jitter) / jitterGain
}

func arrival(now time.Time) int64 {
	return now.UnixNano() * SampleRate / int64(time.Second)
}

func (s *stats) sent(ts uint32, octets int, now time.Time) {
	s.packets++
	s.octets += uint32(octets)
	s.lastTS, s.lastAt, s.sentSince = ts, now, true
}

// RFC 3550 section 6.4.1
// RFC 3550 section 6.4.2
// RFC 3550 section A.3
func (s *stats) reports(now time.Time) []rtcp.ReceptionReport {
	if !s.active {
		return nil
	}

	extended := s.cycles + uint32(s.maxSeq)
	expected := extended - s.baseSeq + 1
	lost := min(max(int64(expected)-int64(s.count), minCumulativeLost), maxCumulativeLost)

	interval := expected - s.expectedPrior
	got := s.count - s.receivedPrior
	s.expectedPrior, s.receivedPrior = expected, s.count

	var fraction uint8
	if interval > 0 && interval > got {
		fraction = uint8(((interval - got) << fractionLostScale) / interval)
	}

	var delay uint32
	if !s.lsrAt.IsZero() {
		delay = uint32(now.Sub(s.lsrAt).Seconds() * delayUnitsPerSecond)
	}

	return []rtcp.ReceptionReport{{
		SSRC: s.source, FractionLost: fraction, TotalLost: uint32(int32(lost)) & lostMask,
		LastSequenceNumber: extended, Jitter: uint32(s.jitter), LastSenderReport: s.lsr, Delay: delay,
	}}
}

func ntp(t time.Time) uint64 {
	secs := uint64(t.Unix()) + ntpEpochOffset
	frac := uint64(t.Nanosecond()) << 32 / uint64(time.Second)

	return secs<<32 | frac
}

// RFC 3550 section 6.1
// RFC 3550 section 6.4
// RFC 3550 section 6.5.1
func (l *Leg) compound(now time.Time, extra ...rtcp.Packet) []rtcp.Packet {
	reports := l.stats.reports(now)

	var first rtcp.Packet = &rtcp.ReceiverReport{SSRC: l.ssrc, Reports: reports}

	if l.stats.sentSince {
		first = &rtcp.SenderReport{
			SSRC: l.ssrc, NTPTime: ntp(now),
			RTPTime:     l.stats.lastTS + uint32(now.Sub(l.stats.lastAt).Seconds()*SampleRate),
			PacketCount: l.stats.packets, OctetCount: l.stats.octets, Reports: reports,
		}
		l.stats.sentSince = false
	}

	sdes := &rtcp.SourceDescription{Chunks: []rtcp.SourceDescriptionChunk{{
		Source: l.ssrc, Items: []rtcp.SourceDescriptionItem{{Type: rtcp.SDESCNAME, Text: l.cname}},
	}}}

	return append([]rtcp.Packet{first, sdes}, extra...)
}

func (l *Leg) sendControl(packets []rtcp.Packet) {
	dst := l.rtcp
	if !dst.IsValid() || dst.Port() == 0 || dst.Addr().IsUnspecified() {
		return
	}

	b, err := rtcp.Marshal(packets)
	if err != nil {
		return
	}

	_, _ = l.control.WriteToUDPAddrPort(b, dst)
}

// RFC 3550 section 6.2
// RFC 3550 section 6.3.1
func reportInterval(first bool) time.Duration {
	base := minReportInterval
	if first {
		base = firstReportInterval
	}

	var b [8]byte

	_, _ = rand.Read(b[:])

	r := float64(binary.BigEndian.Uint64(b[:])>>11) / (1 << 53)

	return time.Duration(float64(base) * (reportJitterRangeLow + reportJitterRangeSpan*r) / reportCompensation)
}

func (l *Leg) report(ctx context.Context) {
	t := time.NewTimer(reportInterval(true))
	defer t.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-l.done:
			return
		case <-t.C:
		}

		l.mu.Lock()
		packets := l.compound(time.Now())
		l.mu.Unlock()

		l.sendControl(packets)
		t.Reset(reportInterval(false))
	}
}

// RFC 3550 section 6.6
func (l *Leg) goodbye() {
	l.mu.Lock()
	packets := l.compound(time.Now(), &rtcp.Goodbye{Sources: []uint32{l.ssrc}})
	l.mu.Unlock()

	l.sendControl(packets)
}

// RFC 3550 section 6.4.1
func (l *Leg) readControl() {
	buf := make([]byte, maxPacket)

	for {
		n, err := l.control.Read(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}

			continue
		}

		packets, err := rtcp.Unmarshal(buf[:n])
		if err != nil {
			continue
		}

		now := time.Now()

		l.mu.Lock()
		for _, p := range packets {
			if sr, ok := p.(*rtcp.SenderReport); ok && (!l.stats.active || sr.SSRC == l.stats.source) {
				l.stats.lsr, l.stats.lsrAt = uint32(sr.NTPTime>>16), now
			}
		}
		l.mu.Unlock()
	}
}
