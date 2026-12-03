package emergency

import (
	"crypto/rand"
	"errors"
	"strings"
	"time"

	"github.com/ellanetworks/ims/sip"
)

const (
	IncidentPrefix   = "urn:emergency:uid:incidentid:"
	incidentPurpose  = "emergency-IncidentId"
	minIncidentChars = 10
	maxIncidentChars = 32
	maxElementLength = 253
	maxLabelLength   = 63
	crockford        = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	timeChars        = 10
	randomChars      = 16
)

var ErrElementID = errors.New("emergency: the element identifier must be a fully qualified domain name")

// NENA-STA-010.3e section 2.1.3
func ValidElementID(s string) error {
	if s == "" || len(s) > maxElementLength || !strings.Contains(s, ".") {
		return ErrElementID
	}

	for label := range strings.SplitSeq(s, ".") {
		if label == "" || len(label) > maxLabelLength || label[0] == '-' || label[len(label)-1] == '-' {
			return ErrElementID
		}

		for _, c := range label {
			if !isAlphaNum(c) && c != '-' {
				return ErrElementID
			}
		}
	}

	return nil
}

// NENA-STA-010.3e section 2.1.7
// ETSI TS 103 479 clause 6.1.2.7
func NewIncidentURN(element string, now time.Time) string {
	var random [randomChars]byte

	_, _ = rand.Read(random[:])

	var s strings.Builder

	s.WriteString(IncidentPrefix)

	ms := uint64(now.UnixMilli())

	for i := timeChars - 1; i >= 0; i-- {
		s.WriteByte(crockford[(ms>>(5*uint(i)))&0x1f])
	}

	for _, b := range random {
		s.WriteByte(crockford[b&0x1f])
	}

	s.WriteByte(':')
	s.WriteString(strings.ToLower(element))

	return s.String()
}

// NENA-STA-010.3e section 2.1.7
func ValidIncidentURN(s string) bool {
	rest, ok := cutPrefixFold(s, IncidentPrefix)
	if !ok {
		return false
	}

	unique, element, ok := strings.Cut(rest, ":")
	if !ok || len(unique) < minIncidentChars || len(unique) > maxIncidentChars {
		return false
	}

	for _, c := range unique {
		if !isAlphaNum(c) {
			return false
		}
	}

	return ValidElementID(element) == nil
}

// NENA-STA-010.3e section 2.1.7
// ETSI TS 103 479 clause 6.1.2.7
func IncidentID(h sip.Header) string {
	for _, v := range h.Values("Call-Info") {
		for _, e := range sip.SplitList(v) {
			a, err := sip.ParseAddress(e)
			if err != nil {
				continue
			}

			purpose, _ := a.Params.Get("purpose")
			if !strings.EqualFold(purpose, incidentPurpose) {
				continue
			}

			if urn := a.URI.String(); ValidIncidentURN(urn) {
				return urn
			}
		}
	}

	return ""
}

func cutPrefixFold(s, prefix string) (string, bool) {
	if len(s) < len(prefix) || !strings.EqualFold(s[:len(prefix)], prefix) {
		return s, false
	}

	return s[len(prefix):], true
}

func isAlphaNum(c rune) bool {
	return ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || ('0' <= c && c <= '9')
}
