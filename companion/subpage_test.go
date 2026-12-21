package main

import (
	"testing"
	"time"
)

func TestSubPage(t *testing.T) {
	st := time.Now()
	s := subtitle{start: st, until: st.Add(10 * time.Second)}
	l := []string{"aaaa", "bbbb", "cccc", "dddd", "eeee"}
	if g := subPage(l[:2], s, st); len(g) != 2 {
		t.Fatal(g)
	}
	if g := subPage(l, s, st.Add(time.Second)); g[0] != "aaaa" || len(g) != 2 {
		t.Fatal(g)
	}
	if g := subPage(l, s, st.Add(5*time.Second)); g[0] != "cccc" || len(g) != 2 {
		t.Fatal(g)
	}
	if g := subPage(l, s, st.Add(9500*time.Millisecond)); g[0] != "eeee" || len(g) != 1 {
		t.Fatal(g)
	}
	if g := subPage(l, s, st.Add(20*time.Second)); g[0] != "eeee" {
		t.Fatal(g)
	}
}
