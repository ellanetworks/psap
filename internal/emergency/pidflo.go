package emergency

import (
	"encoding/xml"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	pidfHeader = `<?xml version="1.0" encoding="UTF-8"?>`
	srs2D      = "2"
	srs3D      = "3"
)

var (
	civicOrder = []string{
		"country", "A1", "A2", "A3", "A4", "A5", "A6", "PRM", "PRD", "RD", "STS", "POD", "POM", "RDSEC", "RDBR",
		"RDSUBBR", "HNO", "HNS", "LMK", "LOC", "FLR", "NAM", "PC", "BLD", "UNIT", "ROOM", "SEAT", "PLC", "PCN",
		"POBOX", "ADDCODE",
	}
	civicExtOrder = []string{"PN", "MP", "STP", "HNP"}
)

type pidfWriter struct {
	b strings.Builder
}

func (w *pidfWriter) Write(p []byte) (int, error) {
	return w.b.Write(p)
}

func (w *pidfWriter) put(s string) {
	_, _ = w.b.WriteString(s)
}

func (w *pidfWriter) open(name string, attrs ...string) {
	w.put("<" + name)

	for i := 0; i+1 < len(attrs); i += 2 {
		w.put(" " + attrs[i] + `="`)
		_ = xml.EscapeText(w, []byte(attrs[i+1]))
		w.put(`"`)
	}

	w.put(">")
}

func (w *pidfWriter) close(name string) {
	w.put("</" + name + ">")
}

func (w *pidfWriter) text(name, value string, attrs ...string) {
	w.open(name, attrs...)
	_ = xml.EscapeText(w, []byte(value))
	w.close(name)
}

func num(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// RFC 4119 section 2.2
// RFC 5491 section 3
// RFC 5139 section 4
// RFC 6848 section 5.5
func EncodePIDFLO(l Location, entity string) (string, error) {
	if l.Shape == nil && len(l.Civic) == 0 {
		return "", fmt.Errorf("a location needs a shape or a civic address")
	}

	w := &pidfWriter{}
	w.put(pidfHeader)
	w.open("presence", "xmlns", pidfNS, "xmlns:dm", dataModelNS, "xmlns:gp", geoprivNS, "xmlns:gml", gmlNS,
		"xmlns:gs", shapesNS, "xmlns:ca", civicNS, "xmlns:cae", civicExtNS, "xmlns:con", confidenceNS, "entity", entity)
	w.open("dm:device", "id", "location")
	w.open("gp:geopriv")
	w.open("gp:location-info")

	var shape *Shape

	if l.Shape != nil {
		shape = new(encodable(*l.Shape))
		if err := writeShape(w, *shape); err != nil {
			return "", err
		}
	}

	if len(l.Civic) > 0 {
		writeCivic(w, l.Civic, l.Lang)
	}

	if shape != nil && shape.Type != ShapePoint {
		writeConfidence(w, l)
	}

	w.close("gp:location-info")
	w.put("<gp:usage-rules/>")

	if l.Method != "" {
		w.text("gp:method", l.Method)
	}

	w.close("gp:geopriv")

	if l.Timestamp != nil {
		w.text("dm:timestamp", l.Timestamp.UTC().Format(time.RFC3339))
	}

	w.close("dm:device")
	w.close("presence")

	return w.b.String(), nil
}

func writeCivic(w *pidfWriter, civic []CivicElement, lang string) {
	values := map[string]string{}
	for _, c := range civic {
		values[c.Name] = c.Value
	}

	attrs := []string{}
	if lang != "" {
		attrs = append(attrs, "xml:lang", lang)
	}

	w.open("ca:civicAddress", attrs...)

	for _, n := range civicOrder {
		if v, ok := values[n]; ok {
			w.text("ca:"+n, v)
		}
	}

	for _, n := range civicExtOrder {
		if v, ok := values[n]; ok {
			w.text("cae:"+n, v)
		}
	}

	w.close("ca:civicAddress")
}

func posText(p Position, dim string) string {
	s := num(p.Latitude) + " " + num(p.Longitude)
	if dim == srs3D && p.Altitude != nil {
		s += " " + num(*p.Altitude)
	}

	return s
}

// RFC 7459 section 4.1
// RFC 7459 section 4.2
func writeConfidence(w *pidfWriter, l Location) {
	switch {
	case l.Confidence != nil:
		w.text("con:confidence", num(*l.Confidence))
	case l.ConfidenceUnknown:
		w.text("con:confidence", "unknown")
	default:
		w.text("con:confidence", "95")
	}
}

func sameAltitude(ps []Position) bool {
	for _, p := range ps {
		if p.Altitude == nil || *p.Altitude != *ps[0].Altitude {
			return false
		}
	}

	return len(ps) > 0
}

func flat(ps []Position) []Position {
	out := make([]Position, len(ps))
	for i, p := range ps {
		out[i] = Position{Latitude: p.Latitude, Longitude: p.Longitude}
	}

	return out
}

func counterClockwise(ps []Position) []Position {
	area := 0.0

	for i := range ps {
		a, b := ps[i], ps[(i+1)%len(ps)]
		area += a.Longitude*b.Latitude - b.Longitude*a.Latitude
	}

	if area >= 0 {
		return ps
	}

	out := slices.Clone(ps)
	slices.Reverse(out)

	return out
}

// RFC 5491 section 5
// RFC 5491 section 5.1
func encodable(s Shape) Shape {
	s.Positions = slices.Clone(s.Positions)

	switch s.Type {
	case ShapeSphere:
		if !sameAltitude(s.Positions) {
			s.Type, s.Positions = ShapeCircle, flat(s.Positions)
		}
	case ShapeEllipsoid:
		if !sameAltitude(s.Positions) {
			s.Type, s.Positions, s.VerticalAxis = ShapeEllipse, flat(s.Positions), nil
		}
	case ShapePrism:
		if !sameAltitude(s.Positions) {
			s.Type, s.Positions, s.Height = ShapePolygon, flat(s.Positions), nil
		}
	case ShapePolygon:
		if !sameAltitude(s.Positions) {
			s.Positions = flat(s.Positions)
		}
	case ShapeCircle, ShapeEllipse, ShapeArcBand:
		s.Positions = flat(s.Positions)
	}

	if s.Type == ShapePolygon || s.Type == ShapePrism {
		s.Positions = counterClockwise(closedRing(s.Positions))
	}

	return s
}

func dimensionOf(s Shape) string {
	switch s.Type {
	case ShapeSphere, ShapeEllipsoid, ShapePrism:
		return srs3D
	case ShapePoint, ShapePolygon:
		if sameAltitude(s.Positions) {
			return srs3D
		}
	}

	return srs2D
}

func closedRing(ps []Position) []Position {
	if len(ps) == 0 {
		return ps
	}

	first, last := ps[0], ps[len(ps)-1]
	if first.Latitude == last.Latitude && first.Longitude == last.Longitude {
		return ps
	}

	return append(append([]Position{}, ps...), first)
}

func writeRing(w *pidfWriter, ps []Position, dim string) {
	parts := make([]string, 0, len(ps))
	for _, p := range closedRing(ps) {
		parts = append(parts, posText(p, dim))
	}

	w.open("gml:exterior")
	w.open("gml:LinearRing")
	w.text("gml:posList", strings.Join(parts, " "))
	w.close("gml:LinearRing")
	w.close("gml:exterior")
}

func writeMeasure(w *pidfWriter, name string, v *float64, uom string) error {
	if v == nil {
		return fmt.Errorf("the shape has no %s", name)
	}

	w.text("gs:"+name, num(*v), "uom", uom)

	return nil
}

// RFC 5491 section 5.2
func writeShape(w *pidfWriter, s Shape) error {
	if len(s.Positions) == 0 {
		return fmt.Errorf("a %s has no position", s.Type)
	}

	dim := dimensionOf(s)

	crs := crs2D
	if dim == srs3D {
		crs = crs3D
	}

	type measure struct {
		name string
		v    *float64
		uom  string
	}

	var (
		tag      string
		measures []measure
	)

	switch s.Type {
	case ShapePoint:
		w.open("gml:Point", "srsName", crs)
		w.text("gml:pos", posText(s.Positions[0], dim))
		w.close("gml:Point")

		return nil
	case ShapePolygon:
		w.open("gml:Polygon", "srsName", crs)
		writeRing(w, s.Positions, dim)
		w.close("gml:Polygon")

		return nil
	case ShapePrism:
		w.open("gs:Prism", "srsName", crs3D)
		w.open("gs:base")
		w.open("gml:Polygon")
		writeRing(w, s.Positions, srs3D)
		w.close("gml:Polygon")
		w.close("gs:base")

		if err := writeMeasure(w, "height", s.Height, uomMetres); err != nil {
			return err
		}

		w.close("gs:Prism")

		return nil
	case ShapeCircle, ShapeSphere:
		tag, measures = "gs:"+s.Type, []measure{{"radius", s.Radius, uomMetres}}
	case ShapeEllipse:
		tag, measures = "gs:Ellipse", []measure{
			{"semiMajorAxis", s.SemiMajor, uomMetres},
			{"semiMinorAxis", s.SemiMinor, uomMetres},
			{"orientation", s.Orientation, uomDegrees},
		}
	case ShapeEllipsoid:
		tag, measures = "gs:Ellipsoid", []measure{
			{"semiMajorAxis", s.SemiMajor, uomMetres},
			{"semiMinorAxis", s.SemiMinor, uomMetres},
			{"verticalAxis", s.VerticalAxis, uomMetres},
			{"orientation", s.Orientation, uomDegrees},
		}
	case ShapeArcBand:
		tag, measures = "gs:ArcBand", []measure{
			{"innerRadius", s.InnerRadius, uomMetres},
			{"outerRadius", s.OuterRadius, uomMetres},
			{"startAngle", s.StartAngle, uomDegrees},
			{"openingAngle", s.OpeningAngle, uomDegrees},
		}
	default:
		return fmt.Errorf("unknown shape %q", s.Type)
	}

	w.open(tag, "srsName", crs)
	w.text("gml:pos", posText(s.Positions[0], dim))

	for _, m := range measures {
		if err := writeMeasure(w, m.name, m.v, m.uom); err != nil {
			return err
		}
	}

	w.close(tag)

	return nil
}
