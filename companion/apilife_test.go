package main

import "testing"

func TestHourOf(t *testing.T) {
	for in, want := range map[any]float64{8.5: 8.5, "08:30": 8.5, "8:30 pm": 20.5, "12am": 0, "17": 17} {
		if got, err := hourOf(in); err != nil || got != want {
			t.Fatalf("%v: %v %v", in, got, err)
		}
	}
	if _, err := hourOf("25:00"); err == nil {
		t.Fatal("25:00")
	}
	if m := roomRe.FindStringSubmatch("Room 214, Hotel Ambrosia"); m == nil || m[2] != "214" {
		t.Fatal(m)
	}
	if bondKinds["sister"] != "sibling" || bondMirror["parent"] != "child" {
		t.Fatal()
	}
}
