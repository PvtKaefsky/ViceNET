package main

import "testing"

func TestAddMissingRP(t *testing.T) {
	cases := map[string]string{
		"doesn't look up from his screen That's 'cause it IS nothing, bro.":                 "*doesn't look up from his screen* That's 'cause it IS nothing, bro.",
		"It's a masterclass, not a course. beat And you'll get your forty.":               "It's a masterclass, not a course. *beat* And you'll get your forty.",
		"Whole clip. shifts the Klose to his other hand Somebody's got a loose trigger.": "Whole clip. *shifts the Klose to his other hand* Somebody's got a loose trigger.",
		"*shrugs* Whatever, man.":                                                         "*shrugs* Whatever, man.",
		"Looks like rain, huh.":                                                           "Looks like rain, huh.",
		"I mean, she looks tired.":                                                        "I mean, she looks tired.",
	}
	for in, want := range cases {
		if got := addMissingRP(in); got != want {
			t.Errorf("%q\n got %q\nwant %q", in, got, want)
		}
	}
}

func TestAddMissingRP2(t *testing.T) {
	for in, want := range map[string]string{
		"sighs. Fine, whatever.":            "*sighs*. Fine, whatever.",
		"I said no. leans back in the chair": "I said no. *leans back in the chair*",
		"yeah, right.":                      "yeah, right.",
	} {
		if got := addMissingRP(in); got != want {
			t.Errorf("%q got %q want %q", in, got, want)
		}
	}
}
