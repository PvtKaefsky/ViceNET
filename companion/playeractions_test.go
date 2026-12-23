package main

import (
	"strings"
	"testing"
	"time"
)

// (2.2.9) paying at a counter is an event the people who can see the player know; one behind them can't.
func TestPlayerBoughtEvent(t *testing.T) {
	yes, no := true, false
	c1, c2, b := int64(500), int64(488), int64(1000)
	prev := &Snapshot{Player: Player{X: 0, Y: 0, HP: 150, Cash: &c1, Bank: &b}}
	cur := &Snapshot{Player: Player{X: 0, Y: 0, HP: 150, Cash: &c2, Bank: &b},
		Peds: []Ped{{ID: "see", Human: true, X: 5, Y: 0, Los: &yes}, {ID: "blind", Human: true, X: 12, Y: 0, Los: &no}}}
	buyPend = nil
	detectPlayerActions(prev, cur)
	if buyPend == nil || buyPend.amount != 12 {
		t.Fatal("a $12 purchase is noted")
	}
	buyPend.at = time.Now().Add(-7 * time.Second)
	cur.Player.HP = 160 // ate something
	buyPend.hpBefore = 150
	detectPlayerActions(cur, cur)
	var got *Event
	evMu.Lock()
	for i := range events {
		if events[i].Kind == "player_bought" {
			got = &events[i]
		}
	}
	evMu.Unlock()
	if got == nil {
		t.Fatal("no event")
	}
	if !strings.Contains(got.Text, "$12") || !strings.Contains(got.Text, "ate or drank") {
		t.Fatal(got.Text)
	}
	if !inList(got.Witnesses, "see") || inList(got.Witnesses, "blind") {
		t.Fatal("only who can see the player knows:", got.Witnesses)
	}
}

// (2.2.10) someone standing within 10 m for 3 s: a small event, its weight by the threat.
func TestStandingClose(t *testing.T) {
	cur := &Snapshot{Player: Player{X: 0, Y: 0, Armed: true, Wpn: 123},
		Peds: []Ped{{ID: "near", Human: true, X: 2, Y: 0}, {ID: "far", Human: true, X: 30, Y: 0}, {ID: "comp", Human: true, X: 1, Y: 0, Follower: true}}}
	closeSince = map[closeKey]time.Time{}
	closeSaid = map[closeKey]time.Time{}
	detectStandingClose(cur)
	closeSince[closeKey{"player", "near"}] = time.Now().Add(-4 * time.Second)
	closeSince[closeKey{"player", "comp"}] = time.Now().Add(-4 * time.Second)
	detectStandingClose(cur)
	var got []Event
	evMu.Lock()
	for _, e := range events {
		if e.Kind == "standing_close" {
			got = append(got, e)
		}
	}
	evMu.Unlock()
	if len(got) != 1 || !inList(got[0].Actors, "near") {
		t.Fatal("one event, for the person close by (not the companion, not the far one):", got)
	}
	if got[0].Importance != 4 {
		t.Fatal("a gun in hand, right up close: importance 4, got", got[0].Importance)
	}
}
