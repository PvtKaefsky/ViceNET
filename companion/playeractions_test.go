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
