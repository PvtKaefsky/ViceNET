package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

type sharedFixture struct {
	mia, bob, stranger string
	n                  NPC
	start              time.Time
}

func sharedSetup(t *testing.T) sharedFixture {
	t.Helper()
	start := time.Now()
	mia, bob, stranger := testPed("c1", 50), testPed("c2", 52), testPed("c3", 54)
	observeNPCs(snap(mia, bob, stranger))
	withFakeGame(t, snap(mia, bob, stranger))
	for id, name := range map[string]string{mia.ID: "Mia Torres", bob.ID: "Bob Lane"} {
		withNPC(id, func(n *NPC) {
			n.Name, n.Spoken = name, 2
			n.First, n.Last, _ = strings.Cut(name, " ")
		})
		if _, err := persistNPC(id, "test"); err != nil {
			t.Fatal(err)
		}
		setContact(id)
	}
	personaWritten(t)
	n := npcSnapshot(mia.ID)
	t.Cleanup(func() {
		phoneMu.Lock()
		delete(phoneData.Threads, n.Key)
		phoneData.Meetings = slices.DeleteFunc(phoneData.Meetings, func(m *Meeting) bool { return m.Key == n.Key })
		phoneMu.Unlock()
		npcMu.Lock()
		for _, id := range []string{mia.ID, bob.ID, stranger.ID} {
			delete(npcs, byEntity[id])
			delete(byEntity, id)
		}
		npcMu.Unlock()
	})
	return sharedFixture{mia.ID, bob.ID, stranger.ID, n, start}
}

func (f sharedFixture) count(witness, text string) int {
	c := 0
	for _, e := range recentEvents(witness, 300) {
		if e.Time.After(f.start) && strings.Contains(e.Text, text) {
			c++
		}
	}
	return c
}

func Test_COMP_1_TextsMeetingsAndPlansReachWhoTookPart(t *testing.T) {
	f := sharedSetup(t)
	old := rtDistricts
	rtDistricts = []rtSpot{{Name: "Palomino Highlands", X: 900, Y: 900}}
	t.Cleanup(func() { rtDistricts = old })
	for _, c := range []struct {
		what, text string
		do         func() error
	}{
		{"the player's text", "texted Mia Torres: bring the red bag", func() error { return playerTexts(f.n.Key, "bring the red bag", "test", true) }},
		{"the contact's text", "Mia Torres texted " + playerName() + ": which red bag", func() error { npcTexts(f.n.Key, "which red bag?", "", "test"); return nil }},
		{"a plan for later", "Mia Torres plans meeting " + playerName() + " at the pier", func() error {
			now, _ := gameNowT()
			_, err := planLater(f.n, "meet", "the pier", "", now.Add(3*time.Hour))
			return err
		}},
		{"an agreed meeting", "Mia Torres agreed to meet " + playerName() + " at Palomino Highlands", func() error { _, err := scheduleMeeting(f.n, "Palomino Highlands"); return err }},
		{"the meeting itself", "Mia Torres met " + playerName() + " at the corner", func() error {
			s, seen := *currentWorld(), true
			s.Peds = slices.Clone(s.Peds)
			for i := range s.Peds {
				if s.Peds[i].ID == f.mia {
					s.Peds[i].X, s.Peds[i].Los = s.Player.X+5, &seen
				}
			}
			setWorld(&s)
			stepMeeting(&s, &Meeting{Key: f.n.Key, Name: f.n.Name, Place: "the corner", X: s.Player.X, State: "waiting", Created: time.Now()})
			return nil
		}},
	} {
		if err := c.do(); err != nil {
			t.Errorf("%s: %v", c.what, err)
			continue
		}
		for who, id := range map[string]string{"Mia": f.mia, "Mia by key": f.n.Key, "the player": "player"} {
			if got := f.count(id, c.text); got != 1 {
				t.Errorf("%s: %s has %d recent events about it, want 1", c.what, who, got)
			}
		}
		for who, id := range map[string]string{"Bob": f.bob, "a stranger": f.stranger, "someone not seen yet": strings.Repeat("d", 32), "a prompt for nobody in particular": ""} {
			if got := f.count(id, c.text); got != 0 {
				t.Errorf("%s: %s has %d recent events about it, want none", c.what, who, got)
			}
		}
	}
	lookupsWait(t, "Mia does not join the player", func() bool { return f.count(f.mia, "Mia Torres is now") == 1 })
}

func Test_COMP_1_SharedEventsEndAndStayInTheirChain(t *testing.T) {
	f := sharedSetup(t)
	if err := playerTexts(f.n.Key, "see you by the pool", "test", true); err != nil {
		t.Fatal(err)
	}
	old := C().SaveChain
	updateConfig(func(c *Config) { c.SaveChain = "other" })
	n := f.count(f.mia, "by the pool")
	updateConfig(func(c *Config) { c.SaveChain = old })
	if n != 0 {
		t.Errorf("%d texts of another save chain, want none", n)
	}
	for _, step := range []struct {
		later time.Duration
		want  int
	}{{20 * time.Minute, 1}, {11 * time.Minute, 0}} {
		evMu.Lock()
		for i := range sharedEvents {
			sharedEvents[i].Expires = sharedEvents[i].Expires.Add(-step.later)
		}
		evMu.Unlock()
		if got := f.count(f.mia, "by the pool"); got != step.want {
			t.Errorf("%d texts another %v later, want %d", got, step.later, step.want)
		}
	}
}

func Test_COMP_1_SharedEventsInThePrompt(t *testing.T) {
	f := sharedSetup(t)
	for _, text := range []string{"first one", "a second thing", "third and last"} {
		if err := playerTexts(f.n.Key, text, "test", true); err != nil {
			t.Fatal(err)
		}
	}
	evs := recentEvents(f.mia, 2)
	if len(evs) != 2 || !strings.Contains(evs[0].Text, "third and last") || !strings.Contains(evs[1].Text, "a second thing") {
		t.Fatalf("got %s, want the two newest texts, newest first", eventLines(evs))
	}
	if evs := recentEvents(f.mia, -1); len(evs) != 0 {
		t.Errorf("%d events when fewer than none are asked for", len(evs))
	}
	mask := npcNameMasker(currentWorld(), f.mia, evs[0].Actors...)
	if got := mask(evs[0].Text); !strings.Contains(got, "Mia Torres") {
		t.Errorf("Mia reads her own name as someone else's: %s", got)
	}
}

func Test_COMP_1_TextFromAHiddenPlayerNamesThem(t *testing.T) {
	f := sharedSetup(t)
	stealth := C().Stealth
	updateConfig(func(c *Config) { c.Stealth = true })
	t.Cleanup(func() { updateConfig(func(c *Config) { c.Stealth = stealth }) })
	s := *currentWorld()
	s.Player.X, s.Player.Stealth = 45, true
	setWorld(&s)
	if err := playerTexts(f.n.Key, "guess where I am", "test", true); err != nil {
		t.Fatal(err)
	}
	if got := f.count(f.mia, playerName()+" texted Mia Torres: guess where I am"); got != 1 {
		t.Errorf("%d recent events with the sender's name, want 1", got)
	}
	if note := eventPresenceNote(&s, f.mia, recentEvents(f.mia, 1), nil); note != "" {
		t.Errorf("Mia is told where the hidden player is: %s", note)
	}
}
