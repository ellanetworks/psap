package media

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/pion/rtp"
)

const (
	frameInterval = 20 * time.Millisecond
	queueDepth    = 8
	maxPacket     = 1500
	rtpHeader     = 12
)

var ErrNoPort = errors.New("media: no free RTP port")

type Ports struct {
	Min, Max int
}

// RFC 3550 section 11
func (p Ports) Listen(addr netip.Addr) (*net.UDPConn, *net.UDPConn, error) {
	span := (p.Max-p.Min)/2 + 1

	start, err := rand.Int(rand.Reader, big.NewInt(int64(span)))
	if err != nil {
		return nil, nil, err
	}

	for i := range span {
		port := p.Min + 2*((int(start.Int64())+i)%span)
		if port+1 > p.Max {
			continue
		}

		data, err := net.ListenUDP("udp", net.UDPAddrFromAddrPort(netip.AddrPortFrom(addr, uint16(port))))
		if err != nil {
			continue
		}

		control, err := net.ListenUDP("udp", net.UDPAddrFromAddrPort(netip.AddrPortFrom(addr, uint16(port+1))))
		if err != nil {
			_ = data.Close()
			continue
		}

		return data, control, nil
	}

	return nil, nil, fmt.Errorf("%w between %d and %d on %s", ErrNoPort, p.Min, p.Max, addr)
}

type packet struct {
	pt      uint8
	payload []byte
}

type Leg struct {
	conn    *net.UDPConn
	control *net.UDPConn
	queue   chan packet
	done    chan struct{}
	once    sync.Once
	cname   string

	mu      sync.Mutex
	format  Format
	formats []Format
	events  int
	codecs  map[uint8]codec
	last    codec
	remote  netip.AddrPort
	rtcp    netip.AddrPort
	send    bool
	frames  int
	sink    func([]int16)
	ssrc    uint32
	seq     uint16
	ts      uint32
	marker  bool
	pending []int16
	out     []byte
	stats   stats
}

func NewLeg(conn, control *net.UDPConn) *Leg {
	var b [20]byte

	_, _ = rand.Read(b[:])

	return &Leg{
		conn: conn, control: control, queue: make(chan packet, queueDepth), done: make(chan struct{}),
		cname: fmt.Sprintf("%x", b[8:]), codecs: map[uint8]codec{},
		ssrc: binary.BigEndian.Uint32(b[:4]), seq: binary.BigEndian.Uint16(b[4:6]),
		ts: uint32(binary.BigEndian.Uint16(b[6:8])) << 8, marker: true, frames: 1, events: -1,
		pending: make([]int16, 0, maxFrames*FrameSamples), out: make([]byte, maxPacket),
	}
}

func (l *Leg) Local() netip.AddrPort {
	return l.conn.LocalAddr().(*net.UDPAddr).AddrPort()
}

// RFC 3264 section 6.1
// RFC 3264 section 7
// RFC 4867 section 8.3.1
func (l *Leg) Apply(n Negotiated) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	formats := n.Receive
	if n.Format.Encoding != "" {
		formats = append([]Format{n.Format}, formats...)
	}

	codecs := map[uint8]codec{}

	for _, f := range formats {
		if _, ok := codecs[f.PayloadType]; ok {
			continue
		}

		if c, ok := l.codecs[f.PayloadType]; ok && l.known(f) {
			codecs[f.PayloadType] = c
			continue
		}

		c, err := f.newCodec()
		if err != nil {
			return err
		}

		codecs[f.PayloadType] = c
	}

	l.codecs, l.format, l.remote, l.rtcp, l.send = codecs, n.Format, n.Remote, n.RTCP, n.Send
	l.frames = max(1, min(n.Frames, maxFrames))
	l.pending = l.pending[:0]
	l.formats, l.events = formats, -1

	if len(formats) > 0 {
		l.events = formats[0].Events
	}

	return nil
}

func (l *Leg) known(f Format) bool {
	for _, g := range l.formats {
		if g.PayloadType == f.PayloadType {
			return g.equal(f)
		}
	}

	return false
}

func (l *Leg) SetSink(sink func([]int16)) {
	l.mu.Lock()
	l.sink = sink
	l.mu.Unlock()
}

func (l *Leg) Start(ctx context.Context) {
	go l.read()
	go l.play(ctx)
	go l.readControl()
	go l.report(ctx)
}

func (l *Leg) Close() {
	l.once.Do(func() {
		l.goodbye()
		close(l.done)
		_ = l.conn.Close()
		_ = l.control.Close()
	})
}

// RFC 3264 section 5.1
// RFC 3550 section 5.1
// RFC 3550 section 11
func (l *Leg) read() {
	buf := make([]byte, maxPacket)

	for {
		n, err := l.conn.Read(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}

			continue
		}

		var p rtp.Packet
		if p.Unmarshal(buf[:n]) != nil || p.Version != 2 {
			continue
		}

		l.mu.Lock()
		_, ok := l.codecs[p.PayloadType]

		if ok || l.events >= 0 && int(p.PayloadType) == l.events {
			l.stats.received(&p.Header, time.Now())
		}
		l.mu.Unlock()

		if !ok {
			continue
		}

		select {
		case l.queue <- packet{pt: p.PayloadType, payload: append([]byte(nil), p.Payload...)}:
		default:
			select {
			case <-l.queue:
			default:
			}
		}
	}
}

func (l *Leg) play(ctx context.Context) {
	t := time.NewTicker(frameInterval)
	defer t.Stop()

	frames := make([]int16, maxFrames*FrameSamples)

	var pending []int16

	started := false

	for {
		select {
		case <-ctx.Done():
			return
		case <-l.done:
			return
		case <-t.C:
		}

		if len(pending) == 0 {
			select {
			case p := <-l.queue:
				started = true
				pending = l.decode(frames, p)
			default:
				if started {
					pending = l.conceal(frames)
				}
			}
		}

		if len(pending) < FrameSamples {
			pending = nil
			continue
		}

		l.mu.Lock()
		sink := l.sink
		l.mu.Unlock()

		if sink != nil {
			sink(pending[:FrameSamples])
		}

		pending = pending[FrameSamples:]
	}
}

func (l *Leg) decode(dst []int16, p packet) []int16 {
	l.mu.Lock()
	defer l.mu.Unlock()

	c, ok := l.codecs[p.pt]
	if !ok {
		return nil
	}

	l.last = c

	n, err := c.decode(dst, p.payload)
	if err != nil {
		return nil
	}

	return dst[:n-n%FrameSamples]
}

func (l *Leg) conceal(dst []int16) []int16 {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.last == nil {
		return nil
	}

	return dst[:l.last.conceal(dst)]
}

// RFC 3264 section 6.1
// RFC 3264 section 8.4
// RFC 3550 section 5.1
// RFC 4867 section 4.1
func (l *Leg) Write(pcm []int16) {
	l.mu.Lock()
	defer l.mu.Unlock()

	c, ok := l.codecs[l.format.PayloadType]
	if !ok || l.format.Encoding == "" || len(pcm) != FrameSamples {
		return
	}

	l.pending = append(l.pending, pcm...)
	if len(l.pending) < l.frames*FrameSamples {
		return
	}

	payload := l.out[rtpHeader:]

	n, err := c.encode(payload, l.pending)
	ts := l.ts
	l.ts += uint32(len(l.pending))
	l.pending = l.pending[:0]

	if err != nil || n == 0 || !l.send || !l.remote.IsValid() || l.remote.Port() == 0 {
		return
	}

	h := rtp.Header{
		Version: 2, PayloadType: l.format.PayloadType, SequenceNumber: l.seq, Timestamp: ts, SSRC: l.ssrc,
		Marker: l.marker || c.talkspurt(),
	}

	if _, err := h.MarshalTo(l.out[:rtpHeader]); err != nil {
		return
	}

	l.seq++
	l.marker = false

	if _, err := l.conn.WriteToUDPAddrPort(l.out[:rtpHeader+n], l.remote); err == nil {
		l.stats.sent(ts, n, time.Now())
	}
}
