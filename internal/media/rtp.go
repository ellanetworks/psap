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
)

var ErrNoPort = errors.New("media: no free RTP port")

type Ports struct {
	Min, Max int
}

// RFC 3550 section 11
func (p Ports) Listen(addr netip.Addr) (*net.UDPConn, error) {
	span := (p.Max-p.Min)/2 + 1

	start, err := rand.Int(rand.Reader, big.NewInt(int64(span)))
	if err != nil {
		return nil, err
	}

	for i := range span {
		port := p.Min + 2*((int(start.Int64())+i)%span)
		if port > p.Max {
			continue
		}

		conn, err := net.ListenUDP("udp", net.UDPAddrFromAddrPort(netip.AddrPortFrom(addr, uint16(port))))
		if err == nil {
			return conn, nil
		}
	}

	return nil, fmt.Errorf("%w between %d and %d on %s", ErrNoPort, p.Min, p.Max, addr)
}

type Leg struct {
	conn  *net.UDPConn
	queue chan []byte
	done  chan struct{}
	once  sync.Once

	mu     sync.Mutex
	format Format
	codec  codec
	remote netip.AddrPort
	send   bool
	sink   func([]int16)
	ssrc   uint32
	seq    uint16
	ts     uint32
	marker bool
	out    []byte
	pcm    []int16
}

func NewLeg(conn *net.UDPConn) *Leg {
	var b [8]byte

	_, _ = rand.Read(b[:])

	return &Leg{
		conn: conn, queue: make(chan []byte, queueDepth), done: make(chan struct{}),
		ssrc: binary.BigEndian.Uint32(b[:4]), seq: binary.BigEndian.Uint16(b[4:6]),
		ts: uint32(binary.BigEndian.Uint16(b[6:8])) << 8, marker: true,
		out: make([]byte, maxPacket), pcm: make([]int16, maxFrames*FrameSamples),
	}
}

func (l *Leg) Local() netip.AddrPort {
	return l.conn.LocalAddr().(*net.UDPAddr).AddrPort()
}

func (l *Leg) Apply(n Negotiated) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.codec == nil || n.Format.Encoding != l.format.Encoding || n.Format.PayloadType != l.format.PayloadType ||
		n.Format.amr.octetAlign != l.format.amr.octetAlign {
		c, err := n.Format.newCodec()
		if err != nil {
			return err
		}

		l.codec = c
	}

	l.format, l.remote, l.send = n.Format, n.Remote, n.Send

	return nil
}

func (l *Leg) SetSink(sink func([]int16)) {
	l.mu.Lock()
	l.sink = sink
	l.mu.Unlock()
}

func (l *Leg) Start(ctx context.Context) {
	go l.read()
	go l.play(ctx)
}

func (l *Leg) Close() {
	l.once.Do(func() {
		close(l.done)
		_ = l.conn.Close()
	})
}

// RFC 3550 section 5.1
func (l *Leg) read() {
	buf := make([]byte, maxPacket)

	for {
		n, from, err := l.conn.ReadFromUDPAddrPort(buf)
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
		ok := l.codec != nil && p.PayloadType == l.format.PayloadType && l.remote.Addr() == from.Addr().Unmap()

		if ok && from.Port() != l.remote.Port() {
			l.remote = netip.AddrPortFrom(l.remote.Addr(), from.Port())
		}
		l.mu.Unlock()

		if !ok {
			continue
		}

		select {
		case l.queue <- append([]byte(nil), p.Payload...):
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
			case payload := <-l.queue:
				started = true
				pending = l.decode(frames, payload)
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

func (l *Leg) decode(dst []int16, payload []byte) []int16 {
	l.mu.Lock()
	defer l.mu.Unlock()

	n, err := l.codec.decode(dst, payload)
	if err != nil {
		return nil
	}

	return dst[:n-n%FrameSamples]
}

func (l *Leg) conceal(dst []int16) []int16 {
	l.mu.Lock()
	defer l.mu.Unlock()

	return dst[:l.codec.conceal(dst)]
}

// RFC 3550 section 5.1
// RFC 4867 section 4.1
func (l *Leg) Write(pcm []int16) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.codec == nil || len(pcm) != FrameSamples {
		return
	}

	payload := l.out[rtpHeader:]

	n, err := l.codec.encode(payload, pcm)
	ts := l.ts
	l.ts += FrameSamples

	if err != nil || n == 0 || !l.send || !l.remote.IsValid() || l.remote.Port() == 0 {
		return
	}

	h := rtp.Header{
		Version: 2, PayloadType: l.format.PayloadType, SequenceNumber: l.seq, Timestamp: ts, SSRC: l.ssrc,
		Marker: l.marker || l.codec.talkspurt(),
	}

	if _, err := h.MarshalTo(l.out[:rtpHeader]); err != nil {
		return
	}

	l.seq++
	l.marker = false

	_, _ = l.conn.WriteToUDPAddrPort(l.out[:rtpHeader+n], l.remote)
}

const rtpHeader = 12
