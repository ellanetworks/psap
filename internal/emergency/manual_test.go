package emergency

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func ptr(f float64) *float64 { return &f }

func TestValidateLocation(t *testing.T) {
	t.Parallel()

	point := &Shape{Type: ShapePoint, Positions: []Position{{Latitude: 45.4, Longitude: -75.7, Altitude: ptr(12)}}}

	for _, l := range []Location{
		{Shape: point, Method: MethodManual},
		{Civic: []CivicElement{{"HNO", "12"}, {"RD", "Main St"}, {"A3", "Ottawa"}, {"country", "CA"}}},
		{Shape: &Shape{Type: ShapeCircle, Positions: point.Positions, Radius: ptr(50)}, Method: "Cell"},
		{Shape: &Shape{Type: ShapePolygon, Positions: []Position{{1, 1, nil}, {1, 2, nil}, {2, 2, nil}, {1, 1, nil}}}},
		{Civic: []CivicElement{{"HNP", "A"}, {"LMK", "Behind the gas station"}}},
	} {
		if err := ValidateLocation(l); err != nil {
			t.Errorf("ValidateLocation(%+v) = %v", l, err)
		}
	}

	for name, l := range map[string]Location{
		"empty":          {},
		"latitude":       {Shape: &Shape{Type: ShapePoint, Positions: []Position{{Latitude: 91}}}},
		"longitude":      {Shape: &Shape{Type: ShapePoint, Positions: []Position{{Longitude: -181}}}},
		"NaN":            {Shape: &Shape{Type: ShapePoint, Positions: []Position{{Latitude: math.NaN()}}}},
		"altitude":       {Shape: &Shape{Type: ShapePoint, Positions: []Position{{Altitude: ptr(math.Inf(1))}}}},
		"no position":    {Shape: &Shape{Type: ShapePoint}},
		"two positions":  {Shape: &Shape{Type: ShapePoint, Positions: []Position{{}, {}}}},
		"unknown shape":  {Shape: &Shape{Type: "Square", Positions: []Position{{}}}},
		"no radius":      {Shape: &Shape{Type: ShapeCircle, Positions: []Position{{}}}},
		"negative":       {Shape: &Shape{Type: ShapeCircle, Positions: []Position{{}}, Radius: ptr(-1)}},
		"short polygon":  {Shape: &Shape{Type: ShapePolygon, Positions: []Position{{}, {}, {}}}},
		"unknown civic":  {Civic: []CivicElement{{"STREET", "Main"}}},
		"repeated civic": {Civic: []CivicElement{{"RD", "Main"}, {"RD", "Elm"}}},
		"empty value":    {Civic: []CivicElement{{"RD", ""}}},
		"long value":     {Civic: []CivicElement{{"RD", strings.Repeat("a", maxCivicValue+1)}}},
		"country case":   {Civic: []CivicElement{{"country", "ca"}}},
		"country length": {Civic: []CivicElement{{"country", "CAN"}}},
	} {
		if err := ValidateLocation(l); !errors.Is(err, ErrLocation) {
			t.Errorf("%s: ValidateLocation = %v, want ErrLocation", name, err)
		}
	}
}
