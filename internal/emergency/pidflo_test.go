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
		{Latitude: 43.111, Longitude: -73.322},
		{Latitude: 43.111, Longitude: -73.222},
		{Latitude: 43.311, Longitude: -73.422},
	}
	ring3D := []Position{
		{Latitude: 42.556, Longitude: -73.248, Altitude: f(36.6)},
		{Latitude: 42.656, Longitude: -73.348, Altitude: f(36.6)},
		{Latitude: 42.756, Longitude: -73.348, Altitude: f(36.6)},
		{Latitude: 42.556, Longitude: -73.248, Altitude: f(36.6)},
	}
	centre := []Position{{Latitude: 42.5463, Longitude: -73.2512}}
	centre3D := []Position{{Latitude: 42.5463, Longitude: -73.2512, Altitude: f(26.3)}}

	for _, l := range []Location{
		{Shape: &Shape{Type: ShapePoint, Positions: centre}, Method: "GPS", Timestamp: &at},
		{Shape: &Shape{Type: ShapePoint, Positions: centre3D}},
		{Shape: &Shape{Type: ShapePolygon, Positions: ring}},
		{Shape: &Shape{Type: ShapeCircle, Positions: centre, Radius: f(850.24)}, Confidence: f(67)},
		{Shape: &Shape{Type: ShapeEllipse, Positions: centre, SemiMajor: f(1275), SemiMinor: f(670), Orientation: f(43.2)}},
		{Shape: &Shape{
			Type: ShapeArcBand, Positions: centre, InnerRadius: f(1661), OuterRadius: f(2131),
			StartAngle: f(266), OpeningAngle: f(120),
		}},
		{Shape: &Shape{Type: ShapeSphere, Positions: centre3D, Radius: f(850)}},
		{Shape: &Shape{
			Type: ShapeEllipsoid, Positions: centre3D, SemiMajor: f(7.7), SemiMinor: f(3.3), VerticalAxis: f(28.7),
			Orientation: f(90),
		}},
		{Shape: &Shape{Type: ShapePrism, Positions: ring3D, Height: f(2.4)}},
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

func TestEncodePIDFLOClosesRings(t *testing.T) {
	t.Parallel()

	open := []Position{{Latitude: 1, Longitude: 1}, {Latitude: 2, Longitude: 1}, {Latitude: 2, Longitude: 2}}

	body, err := EncodePIDFLO(Location{Shape: &Shape{Type: ShapePolygon, Positions: open}}, "pres:x@psap.example.org")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(body, "<gml:posList>1 1 2 1 2 2 1 1</gml:posList>") {
		t.Fatalf("an open ring was not closed: %s", body)
	}

	if _, err := EncodePIDFLO(Location{}, "pres:x@psap.example.org"); err == nil {
		t.Fatal("an empty location was encoded")
	}

	if _, err := EncodePIDFLO(Location{Shape: &Shape{Type: ShapeCircle, Positions: open[:1]}}, "pres:x@psap.example.org"); err == nil {
		t.Fatal("a circle without a radius was encoded")
	}
}
