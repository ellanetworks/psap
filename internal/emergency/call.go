package emergency

import (
	"net/netip"
	"reflect"
	"slices"
	"strings"

	"github.com/ellanetworks/ims/sip"
)

const pidfLOType = "application/pidf+xml"

type LocationSource struct {
	Location
	Reference string `json:"reference,omitempty"`
	LocSrc    string `json:"loc_src,omitempty"`
}

type Call struct {
	Service   string           `json:"service"`
	Callback  string           `json:"callback"`
	Locations []LocationSource `json:"locations"`
}

// TS 24.229 clause 5.11.2
// RFC 6442 section 4.1
// RFC 6442 section 4.4
func Parse(req *sip.Request) (Call, []string) {
	c := Call{Service: req.URI.String(), Callback: Callback(req.Header), Locations: []LocationSource{}}

	locs, warnings := Locations(req)
	c.Locations = append(c.Locations, locs...)

	return c, warnings
}

// RFC 6442 section 4.1
// RFC 8787 section 4
func Locations(m *sip.Request) ([]LocationSource, []string) {
	var (
		out      []LocationSource
		warnings []string
		seen     = map[string]bool{}
	)

	content := m.Content()

	for _, v := range m.Header.Values("Geolocation") {
		values, err := sip.ParseAddressList(v)
		if err != nil {
			warnings = append(warnings, "Geolocation: "+err.Error())
			continue
		}

		for _, a := range values {
			locSrc := sourceOf(a)

			uri := a.URI.String()
			if seen[uri] {
				continue
			}

			seen[uri] = true

			if !strings.EqualFold(a.URI.Scheme, "cid") {
				out = append(out, LocationSource{Reference: uri, LocSrc: locSrc})
				continue
			}

			part, ok, err := content.ByContentID(uri)
			if err != nil || !ok {
				warnings = append(warnings, "Geolocation "+uri+" names no body part")
				continue
			}

			if seen[part.ContentID()] {
				continue
			}

			seen[part.ContentID()] = true

			locs, w, err := ParsePIDFLO(part.Body)
			warnings = append(warnings, w...)

			if err != nil {
				warnings = append(warnings, err.Error())
				continue
			}

			for _, l := range locs {
				out = append(out, LocationSource{Location: l, LocSrc: locSrc})
			}
		}
	}

	var unreferenced []sip.BodyPart

	if _, _, err := content.FindFunc(func(p sip.BodyPart) bool {
		if p.MediaType() == pidfLOType && (p.ContentID() == "" || !seen[p.ContentID()]) {
			unreferenced = append(unreferenced, p)
		}

		return false
	}); err != nil {
		return out, append(warnings, "body: "+err.Error())
	}

	for _, p := range unreferenced {
		locs, w, err := ParsePIDFLO(p.Body)
		warnings = append(warnings, w...)

		if err != nil {
			warnings = append(warnings, err.Error())
			continue
		}

		for _, l := range locs {
			out = append(out, LocationSource{Location: l})
		}
	}

	return out, warnings
}

// RFC 8787 section 4
func sourceOf(a sip.Address) string {
	v, _ := a.Params.Get("loc-src")
	if _, err := netip.ParseAddr(strings.Trim(v, "[]")); err == nil {
		return ""
	}

	return v
}

// ETSI TS 103 479 clause 6.1.2.10
// RFC 6881 section 15
func IsTest(service string) bool {
	s := strings.ToLower(service)

	return strings.HasPrefix(s, "urn:service:test.") ||
		(s == "urn:service:sos.test" || strings.HasPrefix(s, "urn:service:sos.") && strings.HasSuffix(s, ".test"))
}

func Merge(known, received []LocationSource) []LocationSource {
	out := slices.Clone(known)

	for _, r := range received {
		if !slices.ContainsFunc(out, func(k LocationSource) bool { return reflect.DeepEqual(k, r) }) {
			out = append(out, r)
		}
	}

	return out
}

// RFC 3325 section 9.1
// NENA-STA-021.1b section 2.11
func CallerURIs(h sip.Header) []string {
	var out []string

	for _, v := range h.Values("P-Asserted-Identity") {
		ids, err := sip.ParseAddressList(v)
		if err != nil {
			continue
		}

		for _, id := range ids {
			out = append(out, id.URI.String())
		}
	}

	if len(out) > 0 {
		return out
	}

	from, err := sip.ParseAddress(h.Get("From"))
	if err != nil || strings.EqualFold(from.URI.Host, "anonymous.invalid") {
		return nil
	}

	return []string{from.URI.String()}
}

// TS 23.167 clause 7.5.2
// RFC 3325 section 9.1
func Callback(h sip.Header) string {
	var sipURI string

	for _, v := range h.Values("P-Asserted-Identity") {
		ids, err := sip.ParseAddressList(v)
		if err != nil {
			continue
		}

		for _, id := range ids {
			t, ok := id.URI.TelephoneNumber()

			switch {
			case ok && id.URI.IsTel():
				return sip.WithoutVisualSeparators(t.Number)
			case sipURI != "" || !id.URI.IsSIP():
			case ok:
				sipURI = sip.WithoutVisualSeparators(t.Number)
			default:
				sipURI = id.URI.String()
			}
		}
	}

	return sipURI
}
