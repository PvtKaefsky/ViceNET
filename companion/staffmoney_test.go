package main

import "testing"

func TestMakesADay(t *testing.T) {
	cases := []struct {
		e    Employee
		want int
	}{
		{Employee{Terms: "sworn", Pay: 100, Output: 900}, 0},
		{Employee{Pay: 50}, 150},                           // twice the pay, at least 150
		{Employee{Pay: 200}, 400},                          // twice the pay
		{Employee{Terms: "partner"}, 400},                  // partner default
		{Employee{Pay: 100, Output: 1000, Level: 3}, 1500}, // +25% a level
		{Employee{Output: 1000, Level: 5}, 2000},
	}
	for _, c := range cases {
		if got := c.e.makesADay(); got != c.want {
			t.Errorf("%+v: got %d, want %d", c.e, got, c.want)
		}
	}
	if termsKey("Partnership") != "partner" || termsKey("Sworn") != "sworn" || termsKey("Employed") != "employed" {
		t.Error("termsKey")
	}
}
