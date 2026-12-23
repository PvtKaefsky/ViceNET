package main

import "testing"

// (2.2.4) bone values from the 2026-12-22 logs: the game gives the joaat of the bone's name
func TestBonePartFromLogs(t *testing.T) {
	cases := map[int]string{
		-2127307239: "hip",
		911114022:   "right thigh",
		86943994:    "left forearm",
		862184825:   "left upper arm",
		-1351644736: "left leg",
		-1274431331: "right forearm",
		-99825948:   "chest",
		1594195302:  "neck",
		-138967084:  "",
		0:           "",
	}
	for bn, want := range cases {
		if got := bonePart(bn); got != want {
			t.Errorf("bonePart(%d) = %q, want %q", bn, got, want)
		}
	}
	if bonePart(int(int32(joaat("skel_r_hand")))) != "right hand" || bonePart(int(int32(joaat("skel_r_foot")))) != "right foot" {
		t.Error("hand/foot")
	}
}
