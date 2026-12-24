package main

import "testing"

func TestShortInPerson(t *testing.T) {
	cases := map[string]string{
		"Ran into each other in person, Country: United States, state of Leonida; Area: Vice City, Bayside; Street: Rialto Causeway; Landmark: at The Shore Club; outdoors (Mon 08:29).": "Ran into each other · The Shore Club · Mon 08:29",
		"Ran into each other in person, Country: United States, state of Leonida; Area: Towns, Port Gellhorn; Landmark: about 123 m from Gellhorn Outfitters; outdoors (Mon 05:01).":     "Ran into each other · near Gellhorn Outfitters · Mon 05:01",
		"In person: Yanelis Mendoza and Jason agreed to load a pale, unconscious woman into her Vivanite. Yanelis called Scooter Bros for the vehicle.":                                  "In person: Yanelis Mendoza and Jason agreed to load a pale, unconscious woman into her Vivanite.",
		"Met up in person as agreed, Street: Gellhorn Avenue; indoors (Mon 01:37).":                                                                                                      "Met up · Gellhorn Avenue · Mon 01:37",
	}
	for in, want := range cases {
		if got := shortInPerson(in); got != want {
			t.Errorf("shortInPerson(%q)\n got %q\nwant %q", in, got, want)
		}
	}
	l := []PhoneMsg{{From: "event", Source: "in-person", Text: "In person: a."}, {From: "npc", Text: "hey"}, {From: "event", Source: "in-person", Text: "Ran into each other in person, Street: X St; outdoors (Mon 08:29)."}}
	got := forPlayer(l)
	if len(got) != 2 || got[1].Text != "Ran into each other · X St · Mon 08:29" || l[2].Text == got[1].Text {
		t.Errorf("forPlayer = %+v", got)
	}
}
