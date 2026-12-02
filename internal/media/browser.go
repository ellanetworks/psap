package media

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"
	pmedia "github.com/pion/webrtc/v4/pkg/media"
)

const gatherTimeout = 5 * time.Second

var ErrBrowserOffer = errors.New("media: the browser offer is no audio offer with PCMU")

type BrowsersConfig struct {
	Port      int
	Addresses []netip.Addr
}

type Browsers struct {
	api  *webrtc.API
	mux  ice.UDPMux
	conn net.PacketConn
}

func NewBrowsers(cfg BrowsersConfig) (*Browsers, error) {
	conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: cfg.Port})
	if err != nil {
		return nil, err
	}

	mux := webrtc.NewICEUDPMux(nil, conn)

	var se webrtc.SettingEngine

	se.SetICEUDPMux(mux)
	se.SetLite(true)
	se.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4, webrtc.NetworkTypeUDP6})
	se.SetIncludeLoopbackCandidate(true)

	if len(cfg.Addresses) > 0 {
		external := make([]string, 0, len(cfg.Addresses))
		for _, a := range cfg.Addresses {
			external = append(external, a.String())
		}

		if err := se.SetICEAddressRewriteRules(webrtc.ICEAddressRewriteRule{
			External: external, AsCandidateType: webrtc.ICECandidateTypeHost, Mode: webrtc.ICEAddressRewriteReplace,
		}); err != nil {
			_ = mux.Close()
			return nil, err
		}
	}

	me := &webrtc.MediaEngine{}
	if err := me.RegisterCodec(webrtc.RTPCodecParameters{RTPCodecCapability: pcmu, PayloadType: 0},
		webrtc.RTPCodecTypeAudio); err != nil {
		_ = mux.Close()
		return nil, err
	}

	return &Browsers{api: webrtc.NewAPI(webrtc.WithMediaEngine(me), webrtc.WithSettingEngine(se)), mux: mux, conn: conn}, nil
}

var pcmu = webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypePCMU, ClockRate: SampleRate, Channels: 1}

func (b *Browsers) Close() error {
	return errors.Join(b.mux.Close(), b.conn.Close())
}

type Peer struct {
	pc    *webrtc.PeerConnection
	track *webrtc.TrackLocalStaticSample
	done  chan struct{}
	once  sync.Once
}

func (b *Browsers) Connect(ctx context.Context, offer string, receive func([]int16)) (*Peer, string, error) {
	pc, err := b.api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return nil, "", err
	}

	p := &Peer{pc: pc, done: make(chan struct{})}

	answer, err := p.negotiate(ctx, offer, receive)
	if err != nil {
		p.Close()
		return nil, "", err
	}

	return p, answer, nil
}

func (p *Peer) negotiate(ctx context.Context, offer string, receive func([]int16)) (string, error) {
	track, err := webrtc.NewTrackLocalStaticSample(pcmu, "audio", "psap")
	if err != nil {
		return "", err
	}

	p.track = track

	sender, err := p.pc.AddTrack(track)
	if err != nil {
		return "", err
	}

	go func() {
		buf := make([]byte, maxPacket)
		for {
			if _, _, err := sender.Read(buf); err != nil {
				return
			}
		}
	}()

	p.pc.OnTrack(func(t *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		go p.receive(t, receive)
	})

	p.pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		if s == webrtc.PeerConnectionStateFailed || s == webrtc.PeerConnectionStateClosed {
			p.Close()
		}
	})

	if err := p.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); err != nil {
		return "", errors.Join(ErrBrowserOffer, err)
	}

	answer, err := p.pc.CreateAnswer(nil)
	if err != nil {
		return "", errors.Join(ErrBrowserOffer, err)
	}

	gathered := webrtc.GatheringCompletePromise(p.pc)

	if err := p.pc.SetLocalDescription(answer); err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(ctx, gatherTimeout)
	defer cancel()

	select {
	case <-gathered:
	case <-ctx.Done():
		return "", ctx.Err()
	}

	return p.pc.LocalDescription().SDP, nil
}

func (p *Peer) receive(t *webrtc.TrackRemote, receive func([]int16)) {
	pcm := make([]int16, 0, maxFrames*FrameSamples)
	frame := make([]int16, maxFrames*FrameSamples)
	dec := g711{table: &ulawTable}

	for {
		pkt, _, err := t.ReadRTP()
		if err != nil {
			return
		}

		n, err := dec.decode(frame, pkt.Payload)
		if err != nil {
			continue
		}

		pcm = append(pcm, frame[:n]...)

		for len(pcm) >= FrameSamples {
			receive(pcm[:FrameSamples])
			pcm = append(pcm[:0], pcm[FrameSamples:]...)
		}
	}
}

func (p *Peer) Write(pcm []int16) {
	data := make([]byte, len(pcm))
	for i, s := range pcm {
		data[i] = ulawEncode(s)
	}

	_ = p.track.WriteSample(pmedia.Sample{Data: data, Duration: frameInterval})
}

func (p *Peer) Done() <-chan struct{} {
	return p.done
}

func (p *Peer) Close() {
	p.once.Do(func() {
		close(p.done)

		go func() { _ = p.pc.Close() }()
	})
}
