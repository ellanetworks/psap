package emergency

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/ellanetworks/ims/sip/xmltree"
)

const (
	pidfNS       = "urn:ietf:params:xml:ns:pidf"
	dataModelNS  = "urn:ietf:params:xml:ns:pidf:data-model"
	geoprivNS    = "urn:ietf:params:xml:ns:pidf:geopriv10"
	gmlNS        = "http://www.opengis.net/gml"
	shapesNS     = "http://www.opengis.net/pidflo/1.0"
	civicNS      = "urn:ietf:params:xml:ns:pidf:geopriv10:civicAddr"
	confidenceNS = "urn:ietf:params:xml:ns:geopriv:conf"

	uomMetres  = "urn:ogc:def:uom:EPSG::9001"
	uomDegrees = "urn:ogc:def:uom:EPSG::9102"
	uomRadians = "urn:ogc:def:uom:EPSG::9101"
)

const (
	ShapePoint     = "Point"
	ShapePolygon   = "Polygon"
	ShapeCircle    = "Circle"
	ShapeEllipse   = "Ellipse"
	ShapeArcBand   = "ArcBand"
	ShapeSphere    = "Sphere"
	ShapeEllipsoid = "Ellipsoid"
	ShapePrism     = "Prism"
)

type Position struct {
	Latitude  float64  `json:"latitude"`
	Longitude float64  `json:"longitude"`
	Altitude  *float64 `json:"altitude,omitempty"`
}

type Shape struct {
	Type         string     `json:"type"`
	Positions    []Position `json:"positions"`
	Radius       *float64   `json:"radius,omitempty"`
	InnerRadius  *float64   `json:"inner_radius,omitempty"`
	OuterRadius  *float64   `json:"outer_radius,omitempty"`
	SemiMajor    *float64   `json:"semi_major_axis,omitempty"`
	SemiMinor    *float64   `json:"semi_minor_axis,omitempty"`
	VerticalAxis *float64   `json:"vertical_axis,omitempty"`
	Orientation  *float64   `json:"orientation,omitempty"`
	StartAngle   *float64   `json:"start_angle,omitempty"`
	OpeningAngle *float64   `json:"opening_angle,omitempty"`
	Height       *float64   `json:"height,omitempty"`
}

type CivicElement struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type Location struct {
	Shape      *Shape         `json:"shape,omitempty"`
	Civic      []CivicElement `json:"civic,omitempty"`
	Method     string         `json:"method,omitempty"`
	ProvidedBy string         `json:"provided_by,omitempty"`
	Confidence *int           `json:"confidence,omitempty"`
	Timestamp  *time.Time     `json:"timestamp,omitempty"`
}

// RFC 4119 section 2.2
// RFC 5491 section 3
func ParsePIDFLO(body []byte) ([]Location, []string, error) {
	root, err := xmltree.Parse(body)
	if err != nil {
		return nil, nil, fmt.Errorf("PIDF-LO: %w", err)
	}

	var (
		out      []Location
		warnings []string
	)

	var walk func(e *xmltree.Element, ts *time.Time)

	walk = func(e *xmltree.Element, ts *time.Time) {
		if t := timestampOf(e); t != nil {
			ts = t
		}

		for _, c := range e.Elements() {
			if c.Name.Space == geoprivNS && c.Name.Local == "geopriv" {
				l, w := parseGeopriv(c)
				l.Timestamp = ts

				warnings = append(warnings, w...)

				if l.Shape != nil || len(l.Civic) > 0 {
					out = append(out, l)
				}

				continue
			}

			walk(c, ts)
		}
	}

	walk(root, nil)

	return out, warnings, nil
}

func timestampOf(e *xmltree.Element) *time.Time {
	for _, c := range e.Elements() {
		if c.Name.Local != "timestamp" || c.Name.Space != pidfNS && c.Name.Space != dataModelNS {
			continue
		}

		if t, err := time.Parse(time.RFC3339, strings.TrimSpace(c.Text())); err == nil {
			return &t
		}
	}

	return nil
}

// RFC 4119 section 2.2.1
// RFC 5491 section 5
func parseGeopriv(g *xmltree.Element) (Location, []string) {
	var (
		l        Location
		warnings []string
	)

	for _, c := range g.Elements() {
		switch {
		case c.Name.Space == geoprivNS && c.Name.Local == "location-info":
			for _, e := range c.Elements() {
				switch {
				case e.Name.Space == civicNS && e.Name.Local == "civicAddress":
					l.Civic = parseCivic(e)
				case e.Name.Space == confidenceNS && e.Name.Local == "confidence":
					if n, err := strconv.Atoi(strings.TrimSpace(e.Text())); err == nil && n > 0 && n < 100 {
						l.Confidence = &n
					}
				case e.Name.Space == gmlNS || e.Name.Space == shapesNS:
					if l.Shape != nil {
						warnings = append(warnings, "a location-info holds more than one shape; the first is kept")
						continue
					}

					s, err := parseShape(e)
					if err != nil {
						warnings = append(warnings, err.Error())
						continue
					}

					l.Shape = s
				}
			}
		case c.Name.Space == geoprivNS && c.Name.Local == "method":
			l.Method = strings.TrimSpace(c.Text())
		case c.Name.Space == geoprivNS && c.Name.Local == "provided-by":
			l.ProvidedBy = providedBy(c)
		}
	}

	return l, warnings
}

func providedBy(e *xmltree.Element) string {
	if t := strings.TrimSpace(e.Text()); t != "" {
		return t
	}

	for _, c := range e.Elements() {
		if t := providedBy(c); t != "" {
			return t
		}
	}

	return ""
}

// RFC 5139 section 4
func parseCivic(e *xmltree.Element) []CivicElement {
	var out []CivicElement

	for _, c := range e.Elements() {
		if v := strings.TrimSpace(c.Text()); v != "" {
			out = append(out, CivicElement{Name: c.Name.Local, Value: v})
		}
	}

	return out
}

// RFC 5491 section 5.2
func parseShape(e *xmltree.Element) (*Shape, error) {
	s := &Shape{Type: e.Name.Local}

	var err error

	switch {
	case e.Name.Space == gmlNS && e.Name.Local == ShapePoint:
		s.Positions, err = positions(e)
	case e.Name.Space == gmlNS && e.Name.Local == ShapePolygon:
		s.Positions, err = ring(e)
	case e.Name.Space == shapesNS && (e.Name.Local == ShapeCircle || e.Name.Local == ShapeSphere):
		s.Positions, err = positions(e)
		if err == nil {
			s.Radius, err = length(e, "radius")
		}
	case e.Name.Space == shapesNS && (e.Name.Local == ShapeEllipse || e.Name.Local == ShapeEllipsoid):
		s.Positions, err = positions(e)
		for _, f := range []struct {
			name string
			dst  **float64
			get  func(*xmltree.Element, string) (*float64, error)
		}{
			{"semiMajorAxis", &s.SemiMajor, length},
			{"semiMinorAxis", &s.SemiMinor, length},
			{"orientation", &s.Orientation, angle},
		} {
			if err == nil {
				*f.dst, err = f.get(e, f.name)
			}
		}

		if err == nil && e.Name.Local == ShapeEllipsoid {
			s.VerticalAxis, err = length(e, "verticalAxis")
		}
	case e.Name.Space == shapesNS && e.Name.Local == ShapeArcBand:
		s.Positions, err = positions(e)
		for _, f := range []struct {
			name string
			dst  **float64
			get  func(*xmltree.Element, string) (*float64, error)
		}{
			{"innerRadius", &s.InnerRadius, length},
			{"outerRadius", &s.OuterRadius, length},
			{"startAngle", &s.StartAngle, angle},
			{"openingAngle", &s.OpeningAngle, angle},
		} {
			if err == nil {
				*f.dst, err = f.get(e, f.name)
			}
		}
	case e.Name.Space == shapesNS && e.Name.Local == ShapePrism:
		var base *xmltree.Element

		for _, c := range e.Elements() {
			if c.Name.Space == shapesNS && c.Name.Local == "base" {
				base = c
			}
		}

		if base == nil {
			return nil, fmt.Errorf("a Prism has no base")
		}

		s.Positions, err = ring(base)
		if err == nil {
			s.Height, err = length(e, "height")
		}
	default:
		return nil, fmt.Errorf("unknown shape %s", e.Name.Local)
	}

	if err != nil {
		return nil, fmt.Errorf("%s: %w", e.Name.Local, err)
	}

	for _, p := range s.Positions {
		if math.Abs(p.Latitude) > 90 || math.Abs(p.Longitude) > 180 {
			return nil, fmt.Errorf("%s: position %v, %v is out of range", e.Name.Local, p.Latitude, p.Longitude)
		}
	}

	return s, nil
}

func child(e *xmltree.Element, space, local string) *xmltree.Element {
	for _, c := range e.Elements() {
		if c.Name.Space == space && c.Name.Local == local {
			return c
		}
	}

	return nil
}

func positions(e *xmltree.Element) ([]Position, error) {
	var out []Position

	var find func(*xmltree.Element)

	find = func(x *xmltree.Element) {
		for _, c := range x.Elements() {
			if c.Name.Space == gmlNS && c.Name.Local == "pos" {
				if p, err := parsePos(c.Text()); err == nil {
					out = append(out, p...)
				}

				continue
			}

			if c.Name.Space == gmlNS {
				find(c)
			}
		}
	}

	find(e)

	if len(out) != 1 {
		return nil, fmt.Errorf("want one gml:pos, found %d", len(out))
	}

	return out, nil
}

func ring(e *xmltree.Element) ([]Position, error) {
	var out []Position

	var find func(*xmltree.Element)

	find = func(x *xmltree.Element) {
		for _, c := range x.Elements() {
			switch {
			case c.Name.Space == gmlNS && (c.Name.Local == "pos" || c.Name.Local == "posList"):
				if p, err := parsePos(c.Text()); err == nil {
					out = append(out, p...)
				}
			case c.Name.Space == gmlNS && c.Name.Local != "interior":
				find(c)
			}
		}
	}

	find(e)

	if len(out) < 3 {
		return nil, fmt.Errorf("a polygon needs at least 3 positions, found %d", len(out))
	}

	return out, nil
}

func parsePos(s string) ([]Position, error) {
	f := strings.Fields(s)

	var nums []float64

	for _, x := range f {
		n, err := strconv.ParseFloat(x, 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return nil, fmt.Errorf("%q is not a number", x)
		}

		nums = append(nums, n)
	}

	switch {
	case len(nums) == 2:
		return []Position{{Latitude: nums[0], Longitude: nums[1]}}, nil
	case len(nums) == 3:
		return []Position{{Latitude: nums[0], Longitude: nums[1], Altitude: &nums[2]}}, nil
	case len(nums)%2 == 0 && len(nums) > 0:
		out := make([]Position, 0, len(nums)/2)
		for i := 0; i < len(nums); i += 2 {
			out = append(out, Position{Latitude: nums[i], Longitude: nums[i+1]})
		}

		return out, nil
	}

	return nil, fmt.Errorf("%d coordinates", len(nums))
}

func measure(e *xmltree.Element, name string) (float64, string, error) {
	c := child(e, shapesNS, name)
	if c == nil {
		return 0, "", fmt.Errorf("no %s", name)
	}

	n, err := strconv.ParseFloat(strings.TrimSpace(c.Text()), 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
		return 0, "", fmt.Errorf("%s %q is not a non-negative number", name, c.Text())
	}

	uom, _ := c.AttrValue("", "uom")

	return n, uom, nil
}

func length(e *xmltree.Element, name string) (*float64, error) {
	n, uom, err := measure(e, name)
	if err != nil {
		return nil, err
	}

	if uom != uomMetres {
		return nil, fmt.Errorf("%s is in %q, not metres", name, uom)
	}

	return &n, nil
}

func angle(e *xmltree.Element, name string) (*float64, error) {
	n, uom, err := measure(e, name)
	if err != nil {
		return nil, err
	}

	switch uom {
	case uomDegrees:
	case uomRadians:
		n = n * 180 / math.Pi
	default:
		return nil, fmt.Errorf("%s is in %q, not degrees or radians", name, uom)
	}

	return &n, nil
}
