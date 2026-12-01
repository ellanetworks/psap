package emergency

import (
	"fmt"
	"math"
	"regexp"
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
	civicExtNS   = "urn:ietf:params:xml:ns:pidf:geopriv10:civicAddr:ext"
	xmlNS        = "http://www.w3.org/XML/1998/namespace"
	confidenceNS = "urn:ietf:params:xml:ns:geopriv:conf"

	uomMetres  = "urn:ogc:def:uom:EPSG::9001"
	uomDegrees = "urn:ogc:def:uom:EPSG::9102"
	uomRadians = "urn:ogc:def:uom:EPSG::9101"

	crs2D = "urn:ogc:def:crs:EPSG::4326"
	crs3D = "urn:ogc:def:crs:EPSG::4979"
)

var xsDouble = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)([eE][+-]?[0-9]+)?$`)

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
	Shape             *Shape         `json:"shape,omitempty"`
	Civic             []CivicElement `json:"civic,omitempty"`
	Lang              string         `json:"lang,omitempty"`
	Method            string         `json:"method,omitempty"`
	ProvidedBy        string         `json:"provided_by,omitempty"`
	Confidence        *float64       `json:"confidence,omitempty"`
	ConfidenceUnknown bool           `json:"confidence_unknown,omitempty"`
	Timestamp         *time.Time     `json:"timestamp,omitempty"`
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
				locs, w := parseGeopriv(c)
				warnings = append(warnings, w...)

				for _, l := range locs {
					l.Timestamp = ts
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
// RFC 5139 section 3.5
// RFC 5491 section 5
func parseGeopriv(g *xmltree.Element) ([]Location, []string) {
	var (
		l        Location
		civics   [][]CivicElement
		langs    []string
		warnings []string
	)

	for _, c := range g.Elements() {
		switch {
		case c.Name.Space == geoprivNS && c.Name.Local == "location-info":
			for _, e := range c.Elements() {
				switch {
				case e.Name.Space == civicNS && e.Name.Local == "civicAddress":
					if civic := parseCivic(e); len(civic) > 0 {
						lang, _ := e.AttrValue(xmlNS, "lang")

						civics, langs = append(civics, civic), append(langs, lang)
					}
				case e.Name.Space == confidenceNS && e.Name.Local == "confidence":
					l.Confidence, l.ConfidenceUnknown, warnings = parseConfidence(e, warnings)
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

	var out []Location

	if l.Shape != nil || len(civics) == 0 {
		if len(civics) > 0 {
			l.Civic, l.Lang = civics[0], langs[0]
			civics, langs = civics[1:], langs[1:]
		}

		if l.Shape != nil || len(l.Civic) > 0 {
			out = append(out, l)
		}
	}

	for i, civic := range civics {
		out = append(out, Location{Civic: civic, Lang: langs[i], Method: l.Method, ProvidedBy: l.ProvidedBy})
	}

	return out, warnings
}

// RFC 7459 section 4.1
// RFC 7459 section 7
func parseConfidence(e *xmltree.Element, warnings []string) (*float64, bool, []string) {
	v := strings.TrimSpace(e.Text())
	if strings.EqualFold(v, "unknown") {
		return nil, true, warnings
	}

	n, err := number(v)
	if err != nil || n <= 0 || n >= 100 {
		return nil, true, append(warnings, fmt.Sprintf("confidence %q is not a percentage between 0 and 100", v))
	}

	return &n, false, warnings
}

// RFC 7852 section 6.2
// RFC 7852 section 6.3
func providedBy(e *xmltree.Element) string {
	if name := find(e, "DataProviderString"); name != "" {
		return name
	}

	var first func(*xmltree.Element) string

	first = func(x *xmltree.Element) string {
		if x.Name.Local == "DataProviderReference" || x.Name.Local == "EmergencyCallDataReference" {
			return ""
		}

		if t := strings.TrimSpace(x.Text()); t != "" {
			return t
		}

		for _, c := range x.Elements() {
			if t := first(c); t != "" {
				return t
			}
		}

		return ""
	}

	return first(e)
}

func find(e *xmltree.Element, local string) string {
	for _, c := range e.Elements() {
		if c.Name.Local == local {
			if t := strings.TrimSpace(c.Text()); t != "" {
				return t
			}
		}

		if t := find(c, local); t != "" {
			return t
		}
	}

	return ""
}

// RFC 5139 section 4
// RFC 6848 section 4
func parseCivic(e *xmltree.Element) []CivicElement {
	var out []CivicElement

	for _, c := range e.Elements() {
		v := strings.TrimSpace(c.Text())
		if v == "" {
			continue
		}

		name := c.Name.Local
		if c.Name.Space != civicNS && c.Name.Space != civicExtNS {
			name = c.Name.Space + ":" + name
		}

		out = append(out, CivicElement{Name: name, Value: v})
	}

	return out
}

// RFC 5491 section 5
func dimension(e *xmltree.Element) (int, error) {
	srs, _ := e.AttrValue("", "srsName")

	switch srs {
	case "":
		return 0, nil
	case crs2D:
		return 2, nil
	case crs3D:
		return 3, nil
	}

	return 0, fmt.Errorf("srsName %q is neither %s nor %s", srs, crs2D, crs3D)
}

// RFC 5491 section 5.2
func parseShape(e *xmltree.Element) (*Shape, error) {
	s := &Shape{Type: e.Name.Local}

	dim, err := dimension(e)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", e.Name.Local, err)
	}

	switch {
	case e.Name.Space == gmlNS && e.Name.Local == ShapePoint:
		s.Positions, err = positions(e, dim)
	case e.Name.Space == gmlNS && e.Name.Local == ShapePolygon:
		s.Positions, err = ring(e, dim)
	case e.Name.Space == shapesNS && (e.Name.Local == ShapeCircle || e.Name.Local == ShapeSphere):
		s.Positions, err = positions(e, dim)
		if err == nil {
			s.Radius, err = length(e, "radius")
		}
	case e.Name.Space == shapesNS && (e.Name.Local == ShapeEllipse || e.Name.Local == ShapeEllipsoid):
		s.Positions, err = positions(e, dim)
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
		s.Positions, err = positions(e, dim)
		for _, f := range []struct {
			name string
			dst  **float64
			get  func(*xmltree.Element, string) (*float64, error)
		}{
			{"innerRadius", &s.InnerRadius, length},
			{"outerRadius", &s.OuterRadius, length},
			{"startAngle", &s.StartAngle, angle},
			{"openingAngle", &s.OpeningAngle, extent},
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

		s.Positions, err = ring(base, max(dim, 3))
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

func positions(e *xmltree.Element, dim int) ([]Position, error) {
	var out []Position

	var find func(*xmltree.Element)

	find = func(x *xmltree.Element) {
		for _, c := range x.Elements() {
			if c.Name.Space == gmlNS && c.Name.Local == "pos" {
				if p, err := parsePos(c, dim); err == nil {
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

func ring(e *xmltree.Element, dim int) ([]Position, error) {
	var (
		out  []Position
		errs []error
	)

	var find func(*xmltree.Element)

	find = func(x *xmltree.Element) {
		for _, c := range x.Elements() {
			switch {
			case c.Name.Space == gmlNS && (c.Name.Local == "pos" || c.Name.Local == "posList"):
				p, err := parsePos(c, dim)
				if err != nil {
					errs = append(errs, err)
				}

				out = append(out, p...)
			case c.Name.Space == gmlNS && c.Name.Local != "interior":
				find(c)
			}
		}
	}

	find(e)

	if len(errs) > 0 {
		return nil, errs[0]
	}

	if len(out) < 3 {
		return nil, fmt.Errorf("a polygon needs at least 3 positions, found %d", len(out))
	}

	return out, nil
}

func number(s string) (float64, error) {
	if !xsDouble.MatchString(s) {
		return 0, fmt.Errorf("%q is not a number", s)
	}

	n, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsInf(n, 0) {
		return 0, fmt.Errorf("%q is not a number", s)
	}

	return n, nil
}

// RFC 5491 section 5
func parsePos(e *xmltree.Element, dim int) ([]Position, error) {
	var nums []float64

	for _, x := range strings.Fields(e.Text()) {
		n, err := number(x)
		if err != nil {
			return nil, err
		}

		nums = append(nums, n)
	}

	if v, ok := e.AttrValue("", "srsDimension"); ok {
		switch v {
		case "2":
			dim = 2
		case "3":
			dim = 3
		default:
			return nil, fmt.Errorf("srsDimension %q is neither 2 nor 3", v)
		}
	}

	if dim == 0 {
		dim = 2
		if len(nums) == 3 || len(nums)%2 != 0 && len(nums)%3 == 0 {
			dim = 3
		}
	}

	if len(nums) == 0 || len(nums)%dim != 0 {
		return nil, fmt.Errorf("%d coordinates do not make %d-dimensional positions", len(nums), dim)
	}

	out := make([]Position, 0, len(nums)/dim)

	for i := 0; i < len(nums); i += dim {
		p := Position{Latitude: nums[i], Longitude: nums[i+1]}
		if dim == 3 {
			p.Altitude = &nums[i+2]
		}

		out = append(out, p)
	}

	return out, nil
}

func measure(e *xmltree.Element, name string) (float64, string, error) {
	c := child(e, shapesNS, name)
	if c == nil {
		return 0, "", fmt.Errorf("no %s", name)
	}

	n, err := number(strings.TrimSpace(c.Text()))
	if err != nil {
		return 0, "", fmt.Errorf("%s: %w", name, err)
	}

	uom, _ := c.AttrValue("", "uom")

	return n, uom, nil
}

func length(e *xmltree.Element, name string) (*float64, error) {
	n, uom, err := measure(e, name)
	if err != nil {
		return nil, err
	}

	if n < 0 {
		return nil, fmt.Errorf("%s %v is negative", name, n)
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

func extent(e *xmltree.Element, name string) (*float64, error) {
	n, err := angle(e, name)
	if err != nil {
		return nil, err
	}

	if *n < 0 {
		return nil, fmt.Errorf("%s %v is negative", name, *n)
	}

	return n, nil
}
