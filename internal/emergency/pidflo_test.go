package emergency

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func f(v float64) *float64 { return &v }

func TestEncodePIDFLORoundTrip(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 4, 17, 0, 0, 0, time.UTC)
	ring := []Position{
		{Latitude: 43.311, Longitude: -73.422},
		{Latitude: 43.111, Longitude: -73.222},
		{Latitude: 43.411, Longitude: -73.222},
		{Latitude: 43.311, Longitude: -73.422},
	}
	ring3D := []Position{
		{Latitude: 42.556, Longitude: -73.248, Altitude: f(36.6)},
		{Latitude: 42.556, Longitude: -73.148, Altitude: f(36.6)},
		{Latitude: 42.756, Longitude: -73.148, Altitude: f(36.6)},
		{Latitude: 42.556, Longitude: -73.248, Altitude: f(36.6)},
	}
	centre := []Position{{Latitude: 42.5463, Longitude: -73.2512}}
	centre3D := []Position{{Latitude: 42.5463, Longitude: -73.2512, Altitude: f(26.3)}}

	for _, l := range []Location{
		{Shape: &Shape{Type: ShapePoint, Positions: centre}, Method: "GPS", Timestamp: &at},
		{Shape: &Shape{Type: ShapePoint, Positions: centre3D}},
		{Shape: &Shape{Type: ShapePolygon, Positions: ring}, Confidence: f(95)},
		{Shape: &Shape{Type: ShapeCircle, Positions: centre, Radius: f(850.24)}, Confidence: f(67)},
		{Shape: &Shape{Type: ShapeEllipse, Positions: centre, SemiMajor: f(1275), SemiMinor: f(670), Orientation: f(43.2)}, ConfidenceUnknown: true},
		{Shape: &Shape{
			Type: ShapeArcBand, Positions: centre, InnerRadius: f(1661), OuterRadius: f(2131),
			StartAngle: f(266), OpeningAngle: f(120),
		}, Confidence: f(80)},
		{Shape: &Shape{Type: ShapeSphere, Positions: centre3D, Radius: f(850)}, Confidence: f(95)},
		{Shape: &Shape{
			Type: ShapeEllipsoid, Positions: centre3D, SemiMajor: f(7.7), SemiMinor: f(3.3), VerticalAxis: f(28.7),
			Orientation: f(90),
		}, Confidence: f(68)},
		{Shape: &Shape{Type: ShapePrism, Positions: ring3D, Height: f(2.4)}, Confidence: f(90)},
		{
			Civic: []CivicElement{
				{Name: "country", Value: "CA"},
				{Name: "A3", Value: "Ottawa"},
				{Name: "RD", Value: "Main & 1st"},
				{Name: "HNO", Value: "12"},
				{Name: "STP", Value: "Boulevard"},
			},
			Lang: "en", Method: MethodManual,
		},
	} {
		body, err := EncodePIDFLO(l, "pres:caller@psap.example.org")
		if err != nil {
			t.Fatalf("EncodePIDFLO(%+v) = %v", l, err)
		}

		got, warnings, err := ParsePIDFLO([]byte(body))
		if err != nil || len(warnings) > 0 || len(got) != 1 {
			t.Fatalf("ParsePIDFLO of %s = %+v, %v, %v", body, got, warnings, err)
		}

		if !reflect.DeepEqual(got[0], l) {
			t.Errorf("round trip of %s\n got %+v\nwant %+v", body, got[0], l)
		}
	}
}

func encode(t *testing.T, l Location) string {
	t.Helper()

	body, err := EncodePIDFLO(l, "pres:x@psap.example.org")
	if err != nil {
		t.Fatal(err)
	}

	return body
}

// RFC 5491 section 5
// RFC 5491 section 5.1
// RFC 7459 section 4.1
func TestEncodePIDFLOFollowsTheShapeRules(t *testing.T) {
	t.Parallel()

	clockwise := []Position{{Latitude: 1, Longitude: 1}, {Latitude: 2, Longitude: 1}, {Latitude: 2, Longitude: 2}}
	point := []Position{{Latitude: 1, Longitude: 2, Altitude: f(30)}}

	for name, tc := range map[string]struct {
		l          Location
		want, nots []string
	}{
		"a ring is closed and counter-clockwise": {
			Location{Shape: &Shape{Type: ShapePolygon, Positions: clockwise}},
			[]string{"<gml:posList>1 1 2 2 2 1 1 1</gml:posList>", "EPSG::4326"},
			nil,
		},
		"a point has no confidence": {
			Location{Shape: &Shape{Type: ShapePoint, Positions: point}, Confidence: f(68)},
			[]string{"<gml:pos>1 2 30</gml:pos>", "EPSG::4979"},
			[]string{"con:confidence>"},
		},
		"a circle is two-dimensional": {
			Location{Shape: &Shape{Type: ShapeCircle, Positions: point, Radius: f(10)}},
			[]string{"<gml:pos>1 2</gml:pos>", "EPSG::4326", "<con:confidence>95</con:confidence>"},
			[]string{"pdf="},
		},
		"a sphere without altitude is a circle": {
			Location{Shape: &Shape{Type: ShapeSphere, Positions: clockwise[:1], Radius: f(10)}, ConfidenceUnknown: true},
			[]string{"<gs:Circle", "<con:confidence>unknown</con:confidence>"},
			[]string{"Sphere", "EPSG::4979"},
		},
		"a polygon with mixed altitudes is two-dimensional": {
			Location{Shape: &Shape{Type: ShapePolygon, Positions: []Position{
				{Latitude: 1, Longitude: 1, Altitude: f(1)}, {Latitude: 1, Longitude: 2}, {Latitude: 2, Longitude: 2},
			}}},
			[]string{"EPSG::4326", "<gml:posList>1 1 1 2 2 2 1 1</gml:posList>"},
			nil,
		},
	} {
		body := encode(t, tc.l)

		for _, w := range tc.want {
			if !strings.Contains(body, w) {
				t.Errorf("%s: %s has no %s", name, body, w)
			}
		}

		for _, n := range tc.nots {
			if strings.Contains(body, n) {
				t.Errorf("%s: %s has %s", name, body, n)
			}
		}
	}

	if _, err := EncodePIDFLO(Location{}, "pres:x@psap.example.org"); err == nil {
		t.Fatal("an empty location was encoded")
	}

	if _, err := EncodePIDFLO(Location{Shape: &Shape{Type: ShapeCircle, Positions: point}}, "pres:x@psap.example.org"); err == nil {
		t.Fatal("a circle without a radius was encoded")
	}
}
