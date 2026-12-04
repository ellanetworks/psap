package emergency

import (
	"errors"
	"fmt"
	"math"
	"unicode/utf8"
)

const (
	MethodManual   = "Manual"
	maxCivic       = 40
	maxCivicValue  = 256
	maxPositions   = 100
	maxMethodBytes = 64
)

var ErrLocation = errors.New("invalid location")

// RFC 5139 section 4
// RFC 6848 section 5.5
var civicTypes = map[string]bool{
	"country": true, "A1": true, "A2": true, "A3": true, "A4": true, "A5": true, "A6": true,
	"PRM": true, "PRD": true, "RD": true, "STS": true, "POD": true, "POM": true, "RDSEC": true, "RDBR": true,
	"RDSUBBR": true, "HNO": true, "HNS": true, "LMK": true, "LOC": true, "FLR": true, "NAM": true, "PC": true,
	"BLD": true, "UNIT": true, "ROOM": true, "SEAT": true, "PLC": true, "PCN": true, "POBOX": true,
	"ADDCODE": true, "PN": true, "MP": true, "STP": true, "HNP": true,
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrLocation, fmt.Sprintf(format, args...))
}

// NENA 57-750 section 4.4
// RFC 5139 section 3.3
func ValidateLocation(l Location) error {
	if l.Shape == nil && len(l.Civic) == 0 {
		return invalid("a location needs a shape or a civic address")
	}

	if l.Shape != nil {
		if err := validateShape(*l.Shape); err != nil {
			return err
		}
	}

	if len(l.Civic) > maxCivic {
		return invalid("a civic address has at most %d elements", maxCivic)
	}

	seen := map[string]bool{}

	for _, c := range l.Civic {
		switch {
		case !civicTypes[c.Name]:
			return invalid("unknown civic address element %q", c.Name)
		case seen[c.Name]:
			return invalid("civic address element %s is repeated", c.Name)
		case c.Value == "" || utf8.RuneCountInString(c.Value) > maxCivicValue || !utf8.ValidString(c.Value):
			return invalid("civic address element %s must have between 1 and %d characters", c.Name, maxCivicValue)
		case c.Name == "country" && !isCountry(c.Value):
			return invalid("country must be two upper case letters")
		}

		seen[c.Name] = true
	}

	if len(l.Method) > maxMethodBytes {
		return invalid("method is too long")
	}

	return nil
}

func isCountry(s string) bool {
	return len(s) == 2 && s[0] >= 'A' && s[0] <= 'Z' && s[1] >= 'A' && s[1] <= 'Z'
}

// RFC 5491 section 5.2
func validateShape(s Shape) error {
	want := map[string][2]int{
		ShapePoint: {1, 1}, ShapeCircle: {1, 1}, ShapeSphere: {1, 1}, ShapeEllipse: {1, 1}, ShapeEllipsoid: {1, 1},
		ShapeArcBand: {1, 1}, ShapePolygon: {4, maxPositions}, ShapePrism: {4, maxPositions},
	}

	n, ok := want[s.Type]
	if !ok {
		return invalid("unknown shape %q", s.Type)
	}

	if len(s.Positions) < n[0] || len(s.Positions) > n[1] {
		return invalid("a %s has between %d and %d positions", s.Type, n[0], n[1])
	}

	for _, p := range s.Positions {
		if !finite(p.Latitude) || !finite(p.Longitude) || math.Abs(p.Latitude) > 90 || math.Abs(p.Longitude) > 180 {
			return invalid("latitude must be between -90 and 90, and longitude between -180 and 180")
		}

		if p.Altitude != nil && !finite(*p.Altitude) {
			return invalid("altitude must be a number")
		}
	}

	for _, v := range []*float64{s.Radius, s.InnerRadius, s.OuterRadius, s.SemiMajor, s.SemiMinor, s.VerticalAxis, s.Height} {
		if v != nil && (!finite(*v) || *v < 0) {
			return invalid("distances must be positive numbers")
		}
	}

	for _, v := range []*float64{s.Orientation, s.StartAngle, s.OpeningAngle} {
		if v != nil && !finite(*v) {
			return invalid("angles must be numbers")
		}
	}

	needs := map[string][]*float64{
		ShapeCircle: {s.Radius}, ShapeSphere: {s.Radius}, ShapeEllipse: {s.SemiMajor, s.SemiMinor, s.Orientation},
		ShapeEllipsoid: {s.SemiMajor, s.SemiMinor, s.VerticalAxis, s.Orientation},
		ShapeArcBand:   {s.InnerRadius, s.OuterRadius, s.StartAngle, s.OpeningAngle}, ShapePrism: {s.Height},
	}

	for _, v := range needs[s.Type] {
		if v == nil {
			return invalid("a %s is missing a dimension", s.Type)
		}
	}

	return nil
}

func finite(f float64) bool {
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}
