package main

import (
	"testing"
	"time"
)

func TestTraceStats(t *testing.T) {
	for i := 0; i < 10; i++ {
		tr := beginTrace("x", "player", "hi")
		tr.mark("prompt_built")
		tr.mark("first_words")
		tr.mark("spoken")
		tr.finish()
	}
	st := traceStats()
	if st["spoken"].N < 10 || st["total"].N < 10 {
		t.Fatalf("stats not kept: %+v", st)
	}
	tr := beginTrace("x", "player", "early out")
	tr.finish() // no prompt: not a line, not kept
	traceMu.Lock()
	last := traceRing[len(traceRing)-1]
	traceMu.Unlock()
	if last == tr {
		t.Fatal("an early out was kept as a line")
	}
}

func TestWorkingMemoryAndDevelopments(t *testing.T) {
	e := Event{ID: 990001, Time: time.Now(), Type: "fight", Text: "a man punched a woman", Importance: 3, Actors: []string{"wmA"}, Witnesses: []string{"wmB", "wmC"}}
	wmNote(e)
	if l := wmOf("wmB"); len(l) != 1 || l[0].How != "saw" {
		t.Fatalf("witness didn't keep it: %+v", l)
	}
	if l := wmOf("wmA"); len(l) != 1 || l[0].How != "did" {
		t.Fatalf("actor didn't keep it: %+v", l)
	}
	wmNote(Event{ID: 990002, Time: time.Now(), Type: "standing_close", Text: "noise", Witnesses: []string{"wmB"}})
	if len(wmOf("wmB")) != 1 {
		t.Fatal("noise kept")
	}
	both, _, _ := gmSharedDevelopments("wmB", "wmC", 4)
	if len(both) != 1 {
		t.Fatalf("shared development missing: %+v", both)
	}
	gmMarkDiscussed("wmB", "wmC", both)
	if both, _, _ = gmSharedDevelopments("wmC", "wmB", 4); len(both) != 0 {
		t.Fatal("already discussed came back")
	}
}
