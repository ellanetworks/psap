package emergency

import (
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
			locSrc, _ := a.Params.Get("loc-src")

			uri := a.URI.String()
			if !strings.EqualFold(a.URI.Scheme, "cid") {
				out = append(out, LocationSource{Reference: uri, LocSrc: locSrc})
				continue
			}

			id := uri[len(a.URI.Scheme)+1:]

			part, ok, err := content.ByContentID(id)
			if err != nil || !ok {
				warnings = append(warnings, "Geolocation "+uri+" names no body part")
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

	parts, err := content.Parts()
	if err != nil {
		return out, append(warnings, "body: "+err.Error())
	}

	for _, p := range parts {
		if p.MediaType() != pidfLOType || seen[p.ContentID()] {
			continue
		}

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
			switch u := id.URI; {
			case strings.EqualFold(u.Scheme, "tel"):
				number, _, _ := strings.Cut(u.String()[len(u.Scheme)+1:], ";")

				return number
			case u.IsSIP() && sipURI == "":
				if p, _ := u.Params.Get("user"); strings.EqualFold(p, "phone") {
					sipURI = u.User
				} else {
					sipURI = u.String()
				}
			}
		}
	}

	return sipURI
}
