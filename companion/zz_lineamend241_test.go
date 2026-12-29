package main

import (
	"strings"
	"testing"
	"time"
)

// (2.4.1) a line deleted or changed on a profile is gone or changed everywhere: the conversation log, the feed,
// the events, and the people who overheard it
func TestAmendLine241(t *testing.T) {
	ps := biz236People(t, 'A', "Ana Speaker", "Ben Bystander")
	a, b := ps[0], ps[1]
	line := "the vault code is four four two one"
	addDialogue(a.ID, "player", line, "ai", false, "")
	addHistory(a.ID, a.Name, line)
	addHistory(b.ID, a.Name, line+" (to "+playerName()+")")
	publish("speech", a.Name, a.Name+" → "+playerName()+": "+line, nil)
	at := npcSnapshot(a.Key).History[len(npcSnapshot(a.Key).History)-1].Time
	if err := editHistory(a.Key, historyIn{Op: "edit", Time: at.Format(time.RFC3339Nano), Text: "nice weather today"}); err != nil {
		t.Fatal(err)
	}
	has := func(s string) (bool, bool, bool) {
		inLog, inFeed, inB := false, false, false
		for _, d := range dialogueLog() {
			inLog = inLog || strings.Contains(d.Text, s)
		}
		for _, f := range feedSnapshot() {
			inFeed = inFeed || strings.Contains(f.Text, s)
		}
		for _, l := range npcSnapshot(b.Key).History {
			inB = inB || strings.Contains(l.Text, s)
		}
		return inLog, inFeed, inB
	}
	if l, f, o := has("vault code"); l || f || o {
		t.Fatalf("the old words are gone everywhere (log %v feed %v overheard %v)", l, f, o)
	}
	if l, f, o := has("nice weather today"); !l || !f || !o {
		t.Fatalf("the new words everywhere (log %v feed %v overheard %v)", l, f, o)
	}
	// deleted: gone everywhere
	if err := editHistory(a.Key, historyIn{Op: "delete", Time: at.Format(time.RFC3339Nano)}); err != nil {
		t.Fatal(err)
	}
	if l, f, o := has("nice weather today"); l || f || o {
		t.Fatalf("deleted everywhere (log %v feed %v overheard %v)", l, f, o)
	}
}
