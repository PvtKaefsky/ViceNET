package main

import "testing"

// (2.2.9) restricted and hostile places are off limits for jobs; ordinary public places aren't.
func TestOffLimitsPlaces(t *testing.T) {
	if offLimitsPlace(Place{Name: "Leonida State Prison", Category: "Emergency & Government"}) == "" {
		t.Error("a prison is off limits")
	}
	if offLimitsPlace(Place{Name: "Wild Hog Point Radar Base", Category: "Emergency & Government"}) == "" {
		t.Error("a radar base is off limits")
	}
	if offLimitsPlace(Place{Name: "Autograph Hangar 1", Category: "Transport"}) == "" {
		t.Error("a hangar is off limits")
	}
	if offLimitsPlace(Place{Name: "St. Vitus Medical Center", Category: "Emergency & Government"}) != "" {
		t.Error("a hospital is public")
	}
	saved := places
	defer func() { places = saved }()
	places = nil
	if !loadPlaces("../package/locations.txt") {
		t.Skip("no locations.txt")
	}
	for _, p := range places {
		switch p.Category {
		case "Food & Drink", "Shops", "Entertainment & Leisure", "Hotels & Motels", "Nature & Landmarks", "Homes & Apartments":
			if why := offLimitsPlace(p); why != "" {
				t.Errorf("public place flagged: %s (%s): %s", p.Name, p.Category, why)
			}
		}
	}
}
