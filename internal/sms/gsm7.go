package sms

import "unicode/utf16"

const gsm7Escape = 0x1b

var gsm7Basic = []rune("@£$¥èéùìòÇ\nØø\rÅåΔ_ΦΓΛΩΠΨΣΘΞ\x1bÆæßÉ !\"#¤%&'()*+,-./0123456789:;<=>?" +
	"¡ABCDEFGHIJKLMNOPQRSTUVWXYZÄÖÑÜ§¿abcdefghijklmnopqrstuvwxyzäöñüà")

var gsm7Extension = map[byte]rune{
	0x0a: '\f', 0x14: '^', 0x28: '{', 0x29: '}', 0x2f: '\\', 0x3c: '[', 0x3d: '~', 0x3e: ']', 0x40: '|', 0x65: '€',
}

var (
	gsm7BasicIndex     = make(map[rune]byte, len(gsm7Basic))
	gsm7ExtensionIndex = make(map[rune]byte, len(gsm7Extension))
)

func init() {
	for i, r := range gsm7Basic {
		if i != gsm7Escape {
			gsm7BasicIndex[r] = byte(i)
		}
	}

	for code, r := range gsm7Extension {
		gsm7ExtensionIndex[r] = code
	}
}

// TS 23.038 clause 6.2.1
// TS 23.038 clause 6.2.1.1
func gsm7Chars(text string) ([][]byte, bool) {
	chars := make([][]byte, 0, len(text))

	for _, r := range text {
		if s, ok := gsm7BasicIndex[r]; ok {
			chars = append(chars, []byte{s})
			continue
		}

		if s, ok := gsm7ExtensionIndex[r]; ok {
			chars = append(chars, []byte{gsm7Escape, s})
			continue
		}

		return nil, false
	}

	return chars, true
}

// TS 23.038 clause 6.2.1
// TS 23.038 clause 6.2.1.1
func decodeSeptets(septets []byte) string {
	runes := make([]rune, 0, len(septets))
	escaped := false

	for _, s := range septets {
		s &= 0x7f

		switch {
		case escaped && s == gsm7Escape:
			escaped = false

			runes = append(runes, ' ')
		case escaped:
			escaped = false

			if r, ok := gsm7Extension[s]; ok {
				runes = append(runes, r)
			} else {
				runes = append(runes, gsm7Basic[s])
			}
		case s == gsm7Escape:
			escaped = true
		default:
			runes = append(runes, gsm7Basic[s])
		}
	}

	return string(runes)
}

// TS 23.038 clause 6.1.2.1.1
func unpackSeptets(packed []byte, n int) []byte {
	out := make([]byte, 0, n)

	for i := range n {
		bit := i * 7
		if bit/8 >= len(packed) {
			break
		}

		s := packed[bit/8] >> (bit % 8)
		if bit%8 > 1 && bit/8+1 < len(packed) {
			s |= packed[bit/8+1] << (8 - bit%8)
		}

		out = append(out, s&0x7f)
	}

	return out
}

func ucs2Units(text string) []uint16 {
	return utf16.Encode([]rune(text))
}

// TS 23.038 clause 4
func decodeUCS2(b []byte) string {
	units := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		units = append(units, uint16(b[i])<<8|uint16(b[i+1]))
	}

	return string(utf16.Decode(units))
}
