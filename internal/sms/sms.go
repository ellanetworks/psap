package sms

import (
	"errors"
	"unicode/utf16"
)

type Encoding string

const (
	EncodingGSM7   Encoding = "gsm7"
	EncodingUCS2   Encoding = "ucs2"
	EncodingASCII  Encoding = "ascii"
	EncodingLatin1 Encoding = "latin1"
	EncodingBinary Encoding = "binary"
)

const (
	ESMClassUDHI = 0x40

	DataCodingDefault = 0x00
	DataCodingUCS2    = 0x08

	maxSeptets      = 160
	maxOctets       = 140
	maxParts        = 255
	concatHeaderLen = 6
)

var ErrTooLong = errors.New("the text needs more than 255 short messages")

type Message struct {
	Encoding Encoding
	Text     string
	Header   Header
	UDH      []byte
	Body     []byte
}

// SMPP 3.4 section 5.2.12
// SMPP 3.4 section 5.2.19
// TS 23.038 clause 4
func Decode(dataCoding, esmClass byte, userData []byte) (Message, error) {
	udh, body, err := splitHeader(esmClass&ESMClassUDHI != 0, userData)
	if err != nil {
		return Message{}, err
	}

	header, err := parseHeader(udh)
	if err != nil {
		return Message{}, err
	}

	m := Message{Header: header, UDH: udh, Body: body}

	m.Encoding = alphabet(dataCoding)

	switch m.Encoding {
	case EncodingGSM7:
		m.Text = decodeSeptets(septetsOf(body, len(udh)))
	case EncodingUCS2:
		m.Text = decodeUCS2(body)
	case EncodingASCII:
		m.Text = ascii(body)
	case EncodingLatin1:
		m.Text = latin1(body)
	case EncodingBinary:
	}

	return m, nil
}

// SMPP 3.4 section 5.2.19
// TS 23.038 clause 4
func alphabet(dc byte) Encoding {
	switch {
	case dc == DataCodingDefault:
		return EncodingGSM7
	case dc == 0x01:
		return EncodingASCII
	case dc == 0x03:
		return EncodingLatin1
	case dc == DataCodingUCS2:
		return EncodingUCS2
	case dc < 0x10:
		return EncodingBinary
	case dc < 0x80 && dc&0x20 == 0:
		switch dc >> 2 & 0x03 {
		case 0:
			return EncodingGSM7
		case 2:
			return EncodingUCS2
		}

		return EncodingBinary
	case dc&0xe0 == 0xc0:
		return EncodingGSM7
	case dc&0xf0 == 0xe0:
		return EncodingUCS2
	case dc&0xf4 == 0xf0:
		return EncodingGSM7
	}

	return EncodingBinary
}

func septetsOf(body []byte, headerOctets int) []byte {
	for _, b := range body {
		if b > 0x7f {
			fill := (7 - (headerOctets*8)%7) % 7
			bits := len(body)*8 - fill
			n := bits / 7

			out := unpackSeptets(shift(body, fill), n)
			if bits%7 == 0 && n > 0 && out[n-1] == 0 {
				out = out[:n-1]
			}

			return out
		}
	}

	return body
}

func shift(b []byte, bits int) []byte {
	if bits == 0 {
		return b
	}

	out := make([]byte, len(b))
	for i := range b {
		out[i] = b[i] >> bits
		if i+1 < len(b) {
			out[i] |= b[i+1] << (8 - bits)
		}
	}

	return out
}

func ascii(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c & 0x7f)
	}

	return string(r)
}

func latin1(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}

	return string(r)
}

type Part struct {
	DataCoding   byte
	ESMClass     byte
	ShortMessage []byte
}

// TS 23.040 clause 9.2.3.24.1
// TS 23.038 clause 6.2.1
func Encode(text string, reference uint8) ([]Part, Encoding, error) {
	if chars, ok := gsm7Chars(text); ok {
		parts, err := encodeParts(chars, reference, DataCodingDefault, maxSeptets, maxSeptets-headerSeptets())

		return parts, EncodingGSM7, err
	}

	units := ucs2Units(text)
	chars := make([][]byte, 0, len(units))

	for i := 0; i < len(units); i++ {
		n := 1
		if utf16.IsSurrogate(rune(units[i])) && i+1 < len(units) {
			n = 2
		}

		c := make([]byte, 0, 2*n)
		for _, u := range units[i : i+n] {
			c = append(c, byte(u>>8), byte(u))
		}

		chars = append(chars, c)
		i += n - 1
	}

	parts, err := encodeParts(chars, reference, DataCodingUCS2, maxOctets, maxOctets-concatHeaderLen)

	return parts, EncodingUCS2, err
}

func headerSeptets() int {
	return (concatHeaderLen*8 + 6) / 7
}

func encodeParts(chars [][]byte, reference, dataCoding byte, single, perPart int) ([]Part, error) {
	total := 0
	for _, c := range chars {
		total += len(c)
	}

	if total <= single {
		return []Part{{DataCoding: dataCoding, ShortMessage: flatten(chars)}}, nil
	}

	chunks := split(chars, perPart)
	if len(chunks) > maxParts {
		return nil, ErrTooLong
	}

	parts := make([]Part, len(chunks))
	for i, chunk := range chunks {
		header := []byte{concatHeaderLen - 1, ieiConcat8, 3, reference, byte(len(chunks)), byte(i + 1)}
		parts[i] = Part{DataCoding: dataCoding, ESMClass: ESMClassUDHI, ShortMessage: append(header, chunk...)}
	}

	return parts, nil
}

func split(chars [][]byte, limit int) [][]byte {
	var (
		chunks  [][]byte
		current []byte
	)

	for _, c := range chars {
		if len(current)+len(c) > limit {
			chunks = append(chunks, current)
			current = nil
		}

		current = append(current, c...)
	}

	return append(chunks, current)
}

func flatten(chars [][]byte) []byte {
	var out []byte
	for _, c := range chars {
		out = append(out, c...)
	}

	return out
}
