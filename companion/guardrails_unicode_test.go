package main

import "testing"

func TestPlainThoughtCapitalizesUnicode(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"¿qué tal?", "¿Qué tal?"},
		{"¡sí!", "¡Sí!"},
		{"él tiene razón", "Él tiene razón"},
		{"«mañana»", "«Mañana»"},
		{"привет", "Привет"},
		{"你好", "你好"},
		{"hello", "Hello"},
		{"42", "42"},
		{"", ""},
	} {
		t.Run(tc.input, func(t *testing.T) {
			if got := plainThought(tc.input); got != tc.want {
				t.Errorf("plainThought(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}
