package media

import (
	"errors"

	amrnb "github.com/VoiceBlender/goamr-nb"
)

const (
	SampleRate   = 8000
	FrameSamples = 160
	maxFrames    = 12
)

var errPayload = errors.New("media: payload longer than 240 ms")

type codec interface {
	decode(dst []int16, payload []byte) (int, error)
	conceal(dst []int16) int
	encode(dst []byte, pcm []int16) (int, error)
	talkspurt() bool
}

type g711 struct {
	table *[256]int16
	enc   func(int16) byte
}

func (g g711) decode(dst []int16, payload []byte) (int, error) {
	if len(payload) > len(dst) {
		return 0, errPayload
	}

	for i, b := range payload {
		dst[i] = g.table[b]
	}

	return len(payload), nil
}

func (g g711) conceal(dst []int16) int {
	clear(dst[:FrameSamples])

	return FrameSamples
}

func (g g711) encode(dst []byte, pcm []int16) (int, error) {
	for i, s := range pcm {
		dst[i] = g.enc(s)
	}

	return len(pcm), nil
}

func (g g711) talkspurt() bool {
	return false
}

type amr struct {
	enc *amrnb.Encoder
	dec *amrnb.Decoder
}

func newAMR(p amrParams) (*amr, error) {
	enc, err := amrnb.NewEncoder(amrnb.EncoderConfig{
		Mode: p.mode(), OctetAligned: p.octetAlign, CRC: p.crc, RobustSorting: p.robustSorting, ModeSet: p.modeSet,
		ModeChangePeriod: p.changePeriod, ModeChangeNeighbor: p.changeNeighbor,
	})
	if err != nil {
		return nil, err
	}

	return &amr{enc: enc, dec: amrnb.NewDecoder(amrnb.DecoderConfig{
		OctetAligned: p.octetAlign, CRC: p.crc, RobustSorting: p.robustSorting,
	})}, nil
}

func (a *amr) decode(dst []int16, payload []byte) (int, error) {
	n, err := a.dec.DecodeTo(dst, payload)
	if err != nil {
		return 0, err
	}

	if m := a.dec.ModeRequest(); m != amrnb.NoModeRequest {
		a.enc.SetMode(m)
	}

	return n, nil
}

func (a *amr) conceal(dst []int16) int {
	n, _ := a.dec.DecodeNoData(dst)

	return n
}

func (a *amr) encode(dst []byte, pcm []int16) (int, error) {
	return a.enc.EncodeTo(dst, pcm)
}

func (a *amr) talkspurt() bool {
	return a.enc.Talkspurt()
}
