package sms

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func septets(t *testing.T, s string) []byte {
	t.Helper()

	chars, ok := gsm7Chars(s)
	if !ok {
		t.Fatalf("%q is not GSM 7-bit", s)
	}

	return flatten(chars)
}

func TestDecodeGSM7Unpacked(t *testing.T) {
	t.Parallel()

	m, err := Decode(0x00, 0, septets(t, "Help {€} @ 911"))
	if err != nil {
		t.Fatal(err)
	}

	if m.Encoding != EncodingGSM7 || m.Text != "Help {€} @ 911" {
		t.Fatalf("decoded = %+v", m)
	}
}

func TestDecodeGSM7Class(t *testing.T) {
	t.Parallel()

	m, err := Decode(0xf1, 0, septets(t, "flash"))
	if err != nil || m.Encoding != EncodingGSM7 || m.Text != "flash" {
		t.Fatalf("decoded = %+v, %v", m, err)
	}
}

// TS 23.038 clause 6.1.2.1.1
func TestDecodeGSM7Packed(t *testing.T) {
	t.Parallel()

	m, err := Decode(0x00, 0, []byte{0xe8, 0x32, 0x9b, 0xfd, 0x06})
	if err != nil || m.Text != "hello" {
		t.Fatalf("decoded = %+v, %v", m, err)
	}
}

// TS 23.038 clause 6.1.2.1.1
func TestDecodeGSM7PackedWithoutPaddingSeptet(t *testing.T) {
	t.Parallel()

	m, err := Decode(0x00, 0, []byte{0x6d, 0x76, 0x2f, 0x26, 0xc3, 0xed, 0x00})
	if err != nil || m.Text != "ml=128;" {
		t.Fatalf("decoded = %q, %v", m.Text, err)
	}
}

func TestDecodeUCS2(t *testing.T) {
	t.Parallel()

	m, err := Decode(0x08, 0, []byte{0x00, 0xd1, 0xd8, 0x3d, 0xde, 0x00})
	if err != nil || m.Encoding != EncodingUCS2 || m.Text != "Ñ😀" {
		t.Fatalf("decoded = %+v, %v", m, err)
	}
}

func TestDecodeOtherCodings(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		dc   byte
		data []byte
		enc  Encoding
		text string
	}{
		{0x01, []byte("ok"), EncodingASCII, "ok"},
		{0x03, []byte{0x63, 0x61, 0x66, 0xe9}, EncodingLatin1, "café"},
		{0x04, []byte{0x01, 0x02}, EncodingBinary, ""},
		{0xf6, []byte{0x01}, EncodingBinary, ""},
		{0x11, []byte("ok"), EncodingGSM7, "ok"},
		{0x19, []byte{0x00, 0x6f, 0x00, 0x6b}, EncodingUCS2, "ok"},
		{0x48, []byte{0x00, 0x6f, 0x00, 0x6b}, EncodingUCS2, "ok"},
		{0x15, []byte{0x01}, EncodingBinary, ""},
		{0x31, []byte{0x01}, EncodingBinary, ""},
		{0xc0, []byte("ok"), EncodingGSM7, "ok"},
		{0xd8, []byte("ok"), EncodingGSM7, "ok"},
		{0xe0, []byte{0x00, 0x6f, 0x00, 0x6b}, EncodingUCS2, "ok"},
	} {
		m, err := Decode(tc.dc, 0, tc.data)
		if err != nil || m.Encoding != tc.enc || m.Text != tc.text {
			t.Errorf("data_coding %#x: %+v, %v", tc.dc, m, err)
		}
	}
}

// TS 23.040 clause 9.2.3.24.1
// TS 23.040 clause 9.2.3.24.8
// TS 23.040 clause 9.2.3.24.4
func TestDecodeHeader(t *testing.T) {
	t.Parallel()

	ud := append([]byte{0x05, 0x00, 0x03, 0x2a, 0x02, 0x01}, septets(t, "part one")...)

	m, err := Decode(0x00, ESMClassUDHI, ud)
	if err != nil {
		t.Fatal(err)
	}

	if m.Text != "part one" || m.Header.Concatenation == nil ||
		*m.Header.Concatenation != (Concatenation{Reference: 0x2a, Total: 2, Part: 1}) {
		t.Fatalf("decoded = %+v", m)
	}

	m, err = Decode(0x08, ESMClassUDHI, []byte{0x0c, 0x08, 0x04, 0x12, 0x34, 0x03, 0x03, 0x05, 0x04, 0x1f, 0x90, 0x00, 0x00, 0x00, 0x41})
	if err != nil {
		t.Fatal(err)
	}

	if m.Text != "A" || *m.Header.Concatenation != (Concatenation{Reference: 0x1234, Total: 3, Part: 3}) ||
		*m.Header.Port != (Port{Destination: 0x1f90}) {
		t.Fatalf("decoded = %+v", m)
	}

	m, err = Decode(0x04, ESMClassUDHI, []byte{0x04, 0x04, 0x02, 0x10, 0x20, 0xff})
	if err != nil || *m.Header.Port != (Port{Destination: 0x10, Source: 0x20}) || !bytes.Equal(m.Body, []byte{0xff}) {
		t.Fatalf("decoded = %+v, %v", m, err)
	}
}

func TestDecodeRejectsBadHeaders(t *testing.T) {
	t.Parallel()

	for _, ud := range [][]byte{{}, {0x05, 0x00}, {0x03, 0x00, 0x05, 0x01}} {
		if _, err := Decode(0x00, ESMClassUDHI, ud); !errors.Is(err, ErrTruncatedHeader) {
			t.Errorf("Decode(%x) = %v, want %v", ud, err, ErrTruncatedHeader)
		}
	}

	m, err := Decode(0x00, ESMClassUDHI, []byte{0x05, 0x00, 0x03, 0x01, 0x02, 0x03, 0x41})
	if err != nil || m.Header.Concatenation != nil {
		t.Fatalf("a part beyond the total = %+v, %v", m.Header, err)
	}
}

func roundTrip(t *testing.T, parts []Part) string {
	t.Helper()

	var b strings.Builder

	for i, p := range parts {
		m, err := Decode(p.DataCoding, p.ESMClass, p.ShortMessage)
		if err != nil {
			t.Fatal(err)
		}

		if len(parts) > 1 && (m.Header.Concatenation == nil || int(m.Header.Concatenation.Part) != i+1 ||
			int(m.Header.Concatenation.Total) != len(parts) || m.Header.Concatenation.Reference != 7) {
			t.Fatalf("part %d header = %+v", i+1, m.Header.Concatenation)
		}

		b.WriteString(m.Text)
	}

	return b.String()
}

func TestEncodeGSM7(t *testing.T) {
	t.Parallel()

	parts, enc, err := Encode(strings.Repeat("a", 160), 7)
	if err != nil || enc != EncodingGSM7 || len(parts) != 1 || parts[0].ESMClass != 0 || len(parts[0].ShortMessage) != 160 {
		t.Fatalf("160 septets = %d parts, %s, %v", len(parts), enc, err)
	}

	text := strings.Repeat("a", 152) + "€" + strings.Repeat("b", 10)

	parts, _, err = Encode(text, 7)
	if err != nil || len(parts) != 2 {
		t.Fatalf("parts = %d, %v", len(parts), err)
	}

	for _, p := range parts {
		if len(p.ShortMessage)-concatHeaderLen+headerSeptets() > maxSeptets {
			t.Fatalf("a part has %d octets", len(p.ShortMessage))
		}
	}

	if len(parts[0].ShortMessage) != concatHeaderLen+152 {
		t.Fatalf("the escape sequence was split: first part has %d octets", len(parts[0].ShortMessage))
	}

	if got := roundTrip(t, parts); got != text {
		t.Fatalf("round trip = %q", got)
	}
}

func TestEncodeUCS2(t *testing.T) {
	t.Parallel()

	parts, enc, err := Encode(strings.Repeat("ж", 70), 7)
	if err != nil || enc != EncodingUCS2 || len(parts) != 1 || parts[0].DataCoding != DataCodingUCS2 {
		t.Fatalf("70 characters = %d parts, %s, %v", len(parts), enc, err)
	}

	text := strings.Repeat("ж", 66) + "😀" + "end"

	parts, _, err = Encode(text, 7)
	if err != nil || len(parts) != 2 {
		t.Fatalf("parts = %d, %v", len(parts), err)
	}

	if len(parts[0].ShortMessage) != concatHeaderLen+132 {
		t.Fatalf("the surrogate pair was split: first part has %d octets", len(parts[0].ShortMessage))
	}

	if got := roundTrip(t, parts); got != text {
		t.Fatalf("round trip = %q", got)
	}
}

func TestEncodeTooLong(t *testing.T) {
	t.Parallel()

	if _, _, err := Encode(strings.Repeat("a", 153*255+1), 1); !errors.Is(err, ErrTooLong) {
		t.Fatalf("Encode = %v, want %v", err, ErrTooLong)
	}
}

func FuzzDecode(f *testing.F) {
	f.Add(byte(0x00), byte(0x40), []byte{0x05, 0x00, 0x03, 0x01, 0x02, 0x01, 0x41})
	f.Add(byte(0x08), byte(0x00), []byte{0x00, 0x41})
	f.Add(byte(0x00), byte(0x00), []byte{0xe8, 0x32, 0x9b, 0xfd, 0x06})

	f.Fuzz(func(_ *testing.T, dc, esm byte, data []byte) {
		_, _ = Decode(dc, esm, data)
	})
}
