package main

import "testing"

func TestLineReady(t *testing.T) {
	cases := []struct {
		in   string
		ok   bool
		want string
	}{
		{"TONE: amused\nYeah, sure, ", false, ""},
		{"TONE: amused\nYeah, sure, why not.\n", false, ""},
		{"TONE: amused\nYeah, sure, why not.\nTHOUGHT: he's", true, "TONE: amused\nYeah, sure, why not."},
		{"TONE: amused\nYeah.\nEMOTE: shrug\n", true, "TONE: amused\nYeah."},
		{"THOUGHT: hm\nYeah.\nTONE: amu", false, ""},
		{"THOUGHT: hm\nYeah.\nTONE: amused\n", true, "THOUGHT: hm\nYeah.\nTONE: amused"},
		{"Yeah.\nEMOTE: shrug\n", false, ""},
	}
	for _, c := range cases {
		got, ok := lineReady(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("lineReady(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}
