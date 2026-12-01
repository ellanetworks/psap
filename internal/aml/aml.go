package aml

import (
	"strconv"
	"strings"
	"time"
)

const Header = `A"ML=`

const (
	EncodingText            = "text"
	EncodingPacked          = "packed"
	EncodingPackedBigEndian = "packed_big_endian"
	EncodingOctets          = "octets"
)

const (
	MethodGNSS = "G"
	MethodWiFi = "W"
	MethodCell = "C"
	MethodNone = "N"
)

type Report struct {
	Raw               string
	Encoding          string
	Version           string
	Latitude          *float64
	Longitude         *float64
	Radius            *int
	TimeOfPositioning *time.Time
	Confidence        *int
	Method            string
	IMSI              string
	IMEI              string
	MCC               string
	MNC               string
	Length            *int
	Attributes        []Attribute
}

type Attribute struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Spaced bool   `json:"spaced"`
}

// ETSI TS 103 625 clause 6.2.2
func Unpack(body []byte) (string, string) {
	if s := octets(body); strings.HasPrefix(s, Header) {
		return s, EncodingOctets
	}

	if s := septets(body, septetLittleEndian); strings.HasPrefix(s, Header) {
		return s, EncodingPacked
	}

	if s := septets(body, septetBigEndian); strings.HasPrefix(s, Header) {
		return s, EncodingPackedBigEndian
	}

	return octets(body), EncodingOctets
}

// ETSI TS 103 625 Annex A
func octets(b []byte) string {
	r := make([]rune, len(b))

	for i, c := range b {
		if c > 0x7f {
			r[i] = '\uFFFD'
			continue
		}

		r[i] = gsm7Basic[c]
	}

	return strings.TrimRight(string(r), "\r")
}

var gsm7Basic = []rune("@£$¥èéùìòÇ\nØø\rÅåΔ_ΦΓΛΩΠΨΣΘΞ\x1bÆæßÉ !\"#¤%&'()*+,-./0123456789:;<=>?" +
	"¡ABCDEFGHIJKLMNOPQRSTUVWXYZÄÖÑÜ§¿abcdefghijklmnopqrstuvwxyzäöñüà")

func septets(b []byte, at func([]byte, int) byte) string {
	n := len(b) * 8 / 7
	r := make([]rune, 0, n)

	for i := range n {
		s := at(b, i)
		if s == 0 && i == n-1 {
			break
		}

		r = append(r, gsm7Basic[s])
	}

	return strings.TrimRight(string(r), "\r")
}

// TS 23.038 clause 6.1.2.1.1
func septetLittleEndian(b []byte, i int) byte {
	bit := i * 7

	s := b[bit/8] >> (bit % 8)
	if bit%8 > 1 && bit/8+1 < len(b) {
		s |= b[bit/8+1] << (8 - bit%8)
	}

	return s & 0x7f
}

// ETSI TS 103 625 clause 6.2.2
func septetBigEndian(b []byte, i int) byte {
	var s byte

	for k := range 7 {
		bit := i*7 + k
		if bit/8 >= len(b) {
			return s << (7 - k)
		}

		s = s<<1 | b[bit/8]>>(7-bit%8)&1
	}

	return s
}

// ETSI TS 103 625 clause 6.2.1
// ETSI TS 103 625 Annex A
func Parse(raw, encoding string) Report {
	r := Report{Raw: raw, Encoding: encoding}

	for _, field := range strings.Split(raw, ";") {
		name, value, ok := strings.Cut(field, "=")
		if !ok && strings.TrimSpace(field) == "" {
			continue
		}

		trimmedName, trimmedValue := strings.TrimSpace(name), strings.TrimSpace(value)
		r.Attributes = append(r.Attributes, Attribute{
			Name: trimmedName, Value: trimmedValue, Spaced: trimmedName != name || trimmedValue != value,
		})
	}

	seen := map[string]bool{}

	for _, a := range r.Attributes {
		if seen[a.Name] {
			continue
		}

		seen[a.Name] = true

		v := a.Value
		if !validValue(a.Name, v) {
			continue
		}

		switch a.Name {
		case `A"ML`:
			r.Version = v
		case "lt":
			r.Latitude = decimal(v)
		case "lg":
			r.Longitude = decimal(v)
		case "rd":
			if v != "N" {
				r.Radius = integer(v)
			}
		case "top":
			if t, err := time.Parse("20060102150405", v); err == nil {
				r.TimeOfPositioning = &t
			}
		case "lc":
			r.Confidence = integer(v)
		case "pm":
			r.Method = v
		case "si":
			r.IMSI = v
		case "ei":
			r.IMEI = v
		case "mcc":
			r.MCC = v
		case "mnc":
			r.MNC = v
		case "ml":
			r.Length = integer(v)
		}
	}

	return r
}

func decimal(v string) *float64 {
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return nil
	}

	return &f
}

func integer(v string) *int {
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return nil
	}

	return &n
}

func (r Report) Located() bool {
	switch r.Method {
	case MethodGNSS, MethodWiFi, MethodCell:
	default:
		return false
	}

	return r.Latitude != nil && r.Longitude != nil && (*r.Latitude != 0 || *r.Longitude != 0)
}
