package sms

import "errors"

var ErrTruncatedHeader = errors.New("user data header is truncated")

const (
	ieiConcat8           = 0x00
	ieiApplicationPort8  = 0x04
	ieiApplicationPort16 = 0x05
	ieiConcat16          = 0x08
)

type Concatenation struct {
	Reference uint16
	Total     uint8
	Part      uint8
}

type Port struct {
	Destination uint16
	Source      uint16
}

type Header struct {
	Concatenation *Concatenation
	Port          *Port
}

// TS 23.040 clause 9.2.3.24
func splitHeader(udhi bool, ud []byte) (header, rest []byte, err error) {
	if !udhi {
		return nil, ud, nil
	}

	if len(ud) == 0 || int(ud[0])+1 > len(ud) {
		return nil, nil, ErrTruncatedHeader
	}

	return ud[:1+int(ud[0])], ud[1+int(ud[0]):], nil
}

// TS 23.040 clause 9.2.3.24
// TS 23.040 clause 9.2.3.24.1
// TS 23.040 clause 9.2.3.24.3
// TS 23.040 clause 9.2.3.24.4
// TS 23.040 clause 9.2.3.24.8
func parseHeader(h []byte) (Header, error) {
	var out Header

	if len(h) == 0 {
		return out, nil
	}

	ies := h[1:]
	for len(ies) > 0 {
		if len(ies) < 2 || len(ies) < 2+int(ies[1]) {
			return Header{}, ErrTruncatedHeader
		}

		id, data := ies[0], ies[2:2+int(ies[1])]
		ies = ies[2+int(ies[1]):]

		switch {
		case id == ieiConcat8 && len(data) == 3:
			out.Concatenation = &Concatenation{Reference: uint16(data[0]), Total: data[1], Part: data[2]}
		case id == ieiConcat16 && len(data) == 4:
			out.Concatenation = &Concatenation{Reference: uint16(data[0])<<8 | uint16(data[1]), Total: data[2], Part: data[3]}
		case id == ieiApplicationPort8 && len(data) == 2:
			out.Port = &Port{Destination: uint16(data[0]), Source: uint16(data[1])}
		case id == ieiApplicationPort16 && len(data) == 4:
			out.Port = &Port{Destination: uint16(data[0])<<8 | uint16(data[1]), Source: uint16(data[2])<<8 | uint16(data[3])}
		}
	}

	if c := out.Concatenation; c != nil && (c.Total == 0 || c.Part == 0 || c.Part > c.Total) {
		out.Concatenation = nil
	}

	return out, nil
}
