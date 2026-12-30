package main

import (
	"maps"
	"strings"
	"testing"
	"time"
)

func TestSeatOrders(t *testing.T) {
	people := map[string]string{"molly": "A", "kevin": "B", "nia": "C", "nia cole": "C"}
	for _, c := range []struct {
		said, to string
		want     map[string]string
	}{
		{"Molly, you drive from now on", "", map[string]string{"A": "driver"}},
		{"You drive from now on.", "A", map[string]string{"A": "driver"}},
		{"Kevin, you ride on the front passenger", "", map[string]string{"B": "front"}},
		{"Nia, you come with me in the back", "", map[string]string{"C": "back"}},
		{"Molly you drive, Kevin you ride up front and Nia Cole you come with me in the back", "A", map[string]string{"A": "driver", "B": "front", "C": "back"}},
		{"Molly, you drive. Kevin, you ride up front. Nia, you come with me in the back.", "", map[string]string{"A": "driver", "B": "front", "C": "back"}},
		{"Molly you drive and Kevin takes the front seat", "", map[string]string{"A": "driver", "B": "front"}},
		{"Kevin is my driver now", "A", map[string]string{"B": "driver"}},
		{"You're always riding shotgun", "B", map[string]string{"B": "front"}},
		{"You sit in the back seat", "C", map[string]string{"C": "back"}},
		{"You don't have to drive anymore", "A", map[string]string{"A": ""}},
		{"Sit wherever you want", "A", map[string]string{"A": ""}},
		// not a place in the car
		{"You drive", "A", nil},
		{"Take the wheel!", "A", nil},
		{"You drive me crazy", "A", nil},
		{"Did you always drive this fast?", "A", nil},
		{"He got shot in the back", "A", nil},
		{"I'm coming back", "A", nil},
		{"Watch out, they're in front of you", "A", nil},
		{"Come back with me", "A", nil},
		{"Get back here", "A", nil},
		{"Don't sit in the front", "A", nil},
		{"You drive from now on", "", nil},
	} {
		if got := seatOrders(c.said, people, c.to); !maps.Equal(got, c.want) {
			t.Errorf("%q: %v, want %v", c.said, got, c.want)
		}
	}
}

func TestCarSeats(t *testing.T) {
	before := currentWorld()
	defer func() { // nobody left behind for the tests that count people
		setWorld(before)
		npcMu.Lock()
		for _, id := range []string{"cs-a", "cs-b"} {
			delete(npcs, byEntity[id])
			delete(byEntity, id)
		}
		npcMu.Unlock()
	}()
	setWorld(snap(Ped{ID: "cs-a", Human: true, HP: 200, Follower: true}, Ped{ID: "cs-b", Human: true, HP: 200, Follower: true}))
	for _, id := range []string{"cs-a", "cs-b"} {
		getNPC(id)
		withNPC(id, func(n *NPC) { n.Name, n.Following, n.LastSeen = "Seat "+strings.ToUpper(id), true, time.Now() })
	}
	a, b := npcSnapshot("cs-a"), npcSnapshot("cs-b")
	if err := setCarSeat(a.Key, "driver"); err != nil {
		t.Fatal(err)
	}
	if l := carSeatList(); !strings.Contains(l, "cs-a:1") {
		t.Fatalf("list %q", l)
	}
	if err := setCarSeat(b.Key, "driver"); err != nil || npcSnapshot("cs-a").CarSeat != "" || npcSnapshot("cs-b").CarSeat != "driver" {
		t.Fatalf("one driver only: %v; %q %q (keys %q %q)", err, npcSnapshot("cs-a").CarSeat, npcSnapshot("cs-b").CarSeat, a.Key, b.Key)
	}
	if setCarSeat(a.Key, "roof") == nil {
		t.Fatal("a place that doesn't exist")
	}
	// off on an errand and back: kept; let go: not
	withNPC("cs-b", func(n *NPC) { n.Following, n.Guard = false, false })
	if strings.Contains(carSeatList(), "cs-b") || npcSnapshot("cs-b").CarSeat != "driver" {
		t.Fatal("away for a while")
	}
	markDismissed("cs-b")
	if npcSnapshot("cs-b").CarSeat != "" {
		t.Fatal("let go, but still the driver")
	}
	if setCarSeat("cs-b", "front") == nil {
		t.Fatal("not a companion")
	}
}
