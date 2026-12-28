package main

import (
	"strings"
	"testing"
)

// A gun handed over again is the newest again; a respawn re-arming them (no hand-over) keeps the order. Every confirmed
// gun sends the plugin the whole list, oldest first, so that one taken away shows the one given before it.
func TestBackPrefOrder(t *testing.T) {
	const key = "backpref-test"
	defer func() {
		for _, h := range givenTo(key) {
			forgetGiven(key, h)
		}
	}()
	rememberGiven(key, 1)
	rememberGiven(key, 2)
	rememberGiven(key, 3)
	rememberGiven(key, 1, false) // re-armed after a respawn
	if l := givenTo(key); len(l) != 3 || l[0] != 1 || l[2] != 3 {
		t.Fatal("re-armed changes the order:", l)
	}
	rememberGiven(key, 1, true) // handed over again
	if l := givenTo(key); len(l) != 3 || l[0] != 2 || l[2] != 1 {
		t.Fatal("handed over again is not the newest:", l)
	}
	drain := func() (out []string) {
		for len(cmdCh) > 0 {
			if c := <-cmdCh; strings.HasPrefix(c, "ACT\tbackpref") {
				out = append(out, c)
			}
		}
		return
	}
	drain()
	sendBackPref(key, "123")
	if sent := drain(); len(sent) != 1 || sent[0] != "ACT\tbackpref\t123\t"+noID+"\t2,3,1" {
		t.Errorf("sent %q", sent)
	}
	forgetGiven(key, 2)
	forgetGiven(key, 3)
	sendBackPref(key, "123")
	if sent := drain(); len(sent) != 0 {
		t.Error("one gun: nothing to choose:", sent)
	}
}
