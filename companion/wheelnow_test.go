package main

import (
	"maps"
	"strings"
	"testing"
	"time"
)

func TestSeatOrdersNow(t *testing.T) {
	people := map[string]string{"liliana": "L", "yunior": "Y", "horace": "H"}
	for _, c := range []struct {
		said, to string
		want     map[string]string
		wheel    string
	}{
		{"You ride with me in the backm Liliana. Yunior, you drive your own car.", "L", map[string]string{"L": "back"}, ""},
		{"You drive", "H", nil, "H"},
		{"Horace, you drive", "L", nil, "H"},
		{"Take the wheel!", "H", nil, "H"},
		{"Horace, you drive. Liliana, sit in the back", "", map[string]string{"H": "driver", "L": "back"}, "H"},
		{"You drive from now on", "H", map[string]string{"H": "driver"}, ""},
		{"Sit in the frnt", "H", map[string]string{"H": "front"}, ""},
		// no order
		{"You drive me crazy", "H", nil, ""},
		{"Can you drive?", "H", nil, ""},
		{"Don't take the wheel", "H", nil, ""},
		{"You drive your own car", "H", nil, ""},
		{"There's noise in the background", "H", nil, ""},
		{"You drive", "", nil, ""},
	} {
		got, wheel := seatOrdersNow(c.said, people, c.to)
		if !maps.Equal(got, c.want) || wheel != c.wheel {
			t.Errorf("%q: %v %q, want %v %q", c.said, got, wheel, c.want, c.wheel)
		}
	}
}

func TestWheelNow(t *testing.T) {
	before := currentWorld()
	t.Cleanup(func() {
		setWheelNow("")
		setWorld(before)
		npcMu.Lock()
		for _, id := range []string{"wn-a", "wn-b"} {
			delete(npcs, byEntity[id])
			delete(byEntity, id)
		}
		npcMu.Unlock()
	})
	setWorld(snap(Ped{ID: "wn-a", Human: true, HP: 200, Follower: true}, Ped{ID: "wn-b", Human: true, HP: 200, Follower: true}))
	for _, id := range []string{"wn-a", "wn-b"} {
		getNPC(id)
		withNPC(id, func(n *NPC) { n.Name, n.Following, n.LastSeen = "Wheel "+strings.ToUpper(id), true, time.Now() })
	}
	a, b := npcSnapshot("wn-a"), npcSnapshot("wn-b")
	withNPC(a.Key, func(n *NPC) { n.CarSeat = "driver" })
	withNPC(b.Key, func(n *NPC) { n.CarSeat = "front" })
	setWheelNow(b.Key)
	if l := carSeatList(); strings.Contains(l, "wn-a") || !strings.Contains(l, "wn-b:1") {
		t.Errorf("for now b drives: %q", l)
	}
	if npcSnapshot("wn-a").CarSeat != "driver" {
		t.Error("the place for good is kept")
	}
	wheelNowOver(b.Key)
	if l := carSeatList(); !strings.Contains(l, "wn-a:1") || !strings.Contains(l, "wn-b:2") {
		t.Errorf("over: %q", l)
	}
	setWheelNow(b.Key)
	wheelNowMu.Lock()
	wheelNowAt = time.Now().Add(-wheelNowKeeps - time.Second)
	wheelNowMu.Unlock()
	if wheelNow() != "" {
		t.Error("it wears off")
	}
}

func TestWheelNowOrder(t *testing.T) {
	n := NPC{ID: "wo-a"}
	for _, c := range []struct {
		name     string
		p        Ped
		veh, drv bool
		wait, ok bool
	}{
		{"in the parked car, you outside", Ped{Veh: true}, false, false, false, true},
		{"both in it, it stands", Ped{Veh: true, Inpv: true}, true, false, false, true},
		{"both in it, it moves", Ped{Veh: true, Inpv: true, Vs: 12}, true, false, true, true},
		{"at the wheel already", Ped{Veh: true, Inpv: true, Drv: true}, true, false, false, false},
		{"you drive", Ped{Veh: true, Inpv: true}, true, true, false, false},
		{"in another car", Ped{Veh: true}, true, false, false, false},
		{"down", Ped{Veh: true, Down: true}, false, false, false, false},
	} {
		c.p.ID, c.p.Human, c.p.HP = n.ID, true, 200
		s := snap(c.p)
		s.Player.Veh, s.Player.Drv = c.veh, c.drv
		if _, wait, ok := wheelNowOrder(n, s); wait != c.wait || ok != c.ok {
			t.Errorf("%s: wait %v ok %v", c.name, wait, ok)
		}
	}
}
