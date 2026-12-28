package main

import (
	"testing"
	"time"
)

// (2.3.2) time spent in person doesn't move a chat up the list or put a number on it; actual messages do.
func TestPhone232InPersonDoesntBump(t *testing.T) {
	mk := func(vn string) string {
		key := "vn:" + vn
		npcMu.Lock()
		npcs[key] = &NPC{Key: key, VNID: vn, Name: vn, Persistent: true}
		npcMu.Unlock()
		setContact(key)
		return key
	}
	a, b := mk("vn-9701"), mk("vn-9702")
	defer func() {
		phoneMu.Lock()
		delete(phoneData.Threads, a)
		delete(phoneData.Threads, b)
		phoneMu.Unlock()
		relMu.Lock()
		for _, k := range []string{a, b} {
			pk, _, _ := pairKey(relKey(k), "player")
			delete(rels, pk)
		}
		relMu.Unlock()
		npcMu.Lock()
		delete(npcs, a)
		delete(npcs, b)
		npcMu.Unlock()
	}()
	t0 := time.Now().Add(-time.Hour)
	phoneMu.Lock()
	phoneData.Threads[a] = []PhoneMsg{{From: "npc", Text: "older text", Time: t0, Read: true}}
	phoneData.Threads[b] = []PhoneMsg{{From: "npc", Text: "newer text", Time: t0.Add(time.Minute), Read: true}}
	phoneMu.Unlock()
	phoneNote(a, "In person: Spent about 4 min together in person.")
	order := func() (string, int) {
		var first string
		un := -1
		for _, c := range contacts() {
			if c.Key != a && c.Key != b {
				continue
			}
			if first == "" {
				first = c.Key
			}
			if c.Key == a {
				un = c.Unread
			}
		}
		return first, un
	}
	if first, un := order(); first != b || un != 0 {
		t.Fatalf("after time in person: first %s, unread %d (the chat moved up or got a number)", first, un)
	}
	// an actual message still does both
	phoneMu.Lock()
	phoneData.Threads[a] = append(phoneData.Threads[a], PhoneMsg{From: "npc", Text: "you around?", Time: time.Now(), Read: false})
	phoneMu.Unlock()
	if first, un := order(); first != a || un != 1 {
		t.Fatalf("after a real text: first %s, unread %d", first, un)
	}
}
