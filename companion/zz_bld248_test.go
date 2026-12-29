package main

import (
	"math"
	"regexp"
	"testing"
	"time"
)

// (2.4.8) a building nobody registered: a private residence "### <road>", unique on the road, never on top of a
// registered property or a catalogued place; a facade is told from a slope
func TestBuildingFallback248(t *testing.T) {
	worldTestReset(t)
	old := places
	t.Cleanup(func() { places = old })
	places = append(append([]Place(nil), places...),
		Place{X: 7060, Y: 7000, Name: "Test Leaf Links Drive", Category: "Roads", District: "Test Links"},
		Place{X: 7400, Y: 7400, Name: "Test Golf Club", Category: "Entertainment & Leisure"})
	id, ok := registerBuildingFallback(7000, 7000, 12, 0x1234)
	if !ok {
		t.Fatal("not registered")
	}
	p, _ := propertyByID(id)
	if !regexp.MustCompile(`^[1-9][0-9]{2} Test Leaf Links Drive$`).MatchString(p.Name) || p.Type != "residence" || p.Access != "private_residence" || p.Z != 12 {
		t.Fatalf("%+v", p)
	}
	// the same building again, or one within 20 m: nothing new
	if _, ok := registerBuildingFallback(7010, 7005, 12, 0x1234); ok {
		t.Fatal("a second record on the same building")
	}
	// a catalogued place there: it's that
	if _, ok := registerBuildingFallback(7405, 7400, 12, 0x1234); ok {
		t.Fatal("registered over a catalogued place")
	}
	// the next house down the road: its own number
	id2, ok := registerBuildingFallback(7000, 7040, 12, 0x1234)
	p2, _ := propertyByID(id2)
	if !ok || p2.Name == p.Name {
		t.Fatalf("second house: %v %q %q", ok, p2.Name, p.Name)
	}
	// a facade: hits rising at the same distance; a slope: rising as they get further
	now := time.Now()
	var wall, slope []bldSample
	for i := 0; i < 6; i++ {
		wall = append(wall, bldSample{x: 7000 + float64(i)*0.4, y: 7010, z: 13 + float64(i)*0.6, d: 10 + float64(i%2)*0.3, at: now})
		slope = append(slope, bldSample{x: 7000, y: 7010 + float64(i)*3, z: 13 + float64(i)*0.6, d: 10 + float64(i)*3, at: now})
	}
	if c, ok := facadeOf(wall); !ok || math.Abs(c.y-7010) > 0.01 {
		t.Fatal("a wall not taken for a building")
	}
	if _, ok := facadeOf(slope); ok {
		t.Fatal("a slope taken for a building")
	}
	if _, ok := facadeOf(wall[:4]); ok {
		t.Fatal("four hits are not enough")
	}
}

// (2.4.8) the floor under a seated worker's position is the standing workers' floor, never 1 m under the seated one
func TestNativeFloors248(t *testing.T) {
	l := []NativeWorkAnchor{
		{ID: "a", X: 1, Y: 1, Z: 2.14, InteriorID: 5},
		{ID: "b", X: 3, Y: 1, Z: 2.66, InteriorID: 5},
		{ID: "b", X: 3, Y: 1, Z: 2.66, InteriorID: 5}, // the same one twice (a 2.4.7 save)
		{ID: "c", X: 9, Y: 9, Z: 7.66, InteriorID: 6},
		{ID: "d", X: 9, Y: 2, Z: 5.0, InteriorID: 5, FloorZ: 4.1, Probed: true},
	}
	got := usableNative(WorkplacePremises{Native: l})
	if len(got) != 4 {
		t.Fatalf("duplicates kept: %d", len(got))
	}
	want := map[string]float64{"a": 1.66, "b": 1.66, "c": 7.16, "d": 4.1}
	for _, a := range got {
		if math.Abs(a.FloorZ-want[a.ID]) > 0.001 {
			t.Fatalf("%s: floor %.2f, want %.2f", a.ID, a.FloorZ, want[a.ID])
		}
	}
}
