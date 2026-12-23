package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	keptHead  = "44E21C90AE3F7503"
	keptHair  = "44E21C90A0000001"
	keptHands = "44E21C90A0000002"
	keptOther = "44E21C90B0000001"
)

type keptPed struct {
	body, clothes []string
	broken        bool
}

type keptGame struct {
	mu     sync.Mutex
	peds   map[string]*keptPed
	person map[string]*keptPerson
	last   time.Time
}

type keptCase struct {
	name             string
	worn, body, kept []string
	look             []string
	bodyWins, noLook bool
	hides            string
	rides, breaks    int
	repaired         int
	wholeBy, spawned int
	end              []string
	id               string
	who              *keptPerson
}

type keptPerson struct {
	id, key       string
	own, first    []string
	bodyWins      bool
	hides         string
	sets, spawned int
	firsts        []int
}

func (g *keptGame) dress(p *keptPed, who *keptPerson, items []string, taker string) (bad []string) {
	had := slices.Contains(p.clothes, taker)
	p.body, p.clothes = nil, nil
	for _, it := range items {
		if gameClothIs(it) {
			p.clothes = append(p.clothes, it)
		} else {
			p.body = append(p.body, it)
		}
	}
	if !slices.Contains(p.clothes, taker) && !p.broken {
		return nil
	}
	if who.bodyWins && had {
		p.clothes = slices.DeleteFunc(p.clothes, func(it string) bool { return it == taker })
		return []string{taker[8:]}
	}
	p.broken = !who.bodyWins
	p.body = slices.DeleteFunc(p.body, func(it string) bool { return it == keptHead })
	return []string{keptHead[8:]}
}

func gameClothIs(item string) bool { cloth, _ := gameSaysCloth(item[8:]); return cloth }

func (g *keptGame) answer(cmd, taker string) {
	f := strings.Split(cmd, "\t")
	g.mu.Lock()
	defer g.mu.Unlock()
	if strings.HasPrefix(f[0], "CLOTH") || f[0] == "SPAWN" {
		g.last = time.Now()
	}
	switch f[0] {
	case "CLOTHLS":
		p := g.peds[f[2]]
		b, _ := json.Marshal(map[string]any{"ok": p != nil})
		if p != nil {
			who := g.person[f[2]]
			if who.hides != "" && slices.Contains(p.clothes, who.hides) {
				p = &keptPed{body: slices.DeleteFunc(slices.Clone(p.body), func(it string) bool { return it == keptHair }), clothes: p.clothes}
			}
			b, _ = json.Marshal(map[string]any{"ok": true, "items": slices.Concat(p.body, p.clothes), "clothes": append([]string{}, p.clothes...)})
		}
		deliverReply(f[1], b)
	case "CLOTHSET":
		p, who := g.peds[f[2]], g.person[f[2]]
		if p == nil {
			deliverReply(f[1], []byte(`{"ok":false,"why":"no such person"}`))
			return
		}
		who.sets++
		add, first := strings.CutPrefix(f[3], "first:")
		if first {
			who.firsts[len(who.firsts)-1]++
		}
		now := slices.Concat(p.body, p.clothes)
		rm := strings.Split(f[4], ",")
		now = slices.DeleteFunc(now, func(it string) bool { return slices.Contains(rm, it[8:]) })
		for _, a := range strings.Split(add, ",") {
			if a != "-" && !slices.Contains(now, a) {
				now = append(now, a)
			}
		}
		b, _ := json.Marshal(map[string]any{"ok": true, "bad": g.dress(p, who, now, taker)})
		deliverReply(f[1], b)
	case "SPAWN":
		for id, who := range g.person {
			if len(f) > 5 && who.key == f[5] && g.peds[id] != nil {
				who.spawned++
				fresh := fmt.Sprintf("%s%02d", id[:30], who.spawned)
				g.peds[fresh], g.person[fresh] = &keptPed{body: slices.Clone(who.own), clothes: slices.Clone(who.first)}, who
				who.id = fresh
				s := currentWorld()
				i := slices.IndexFunc(s.Peds, func(p Ped) bool { return p.ID == id })
				copied := s.Peds[i]
				copied.ID = fresh
				setWorld(snap(append(slices.Clone(s.Peds), copied)...))
				b, _ := json.Marshal(map[string]any{"ok": true, "id": fresh})
				deliverReply(f[1], b)
				return
			}
		}
		deliverReply(f[1], []byte(`{"ok":false,"why":"no such look"}`))
	case "ACT":
		if f[1] == "despawn" {
			delete(g.peds, f[2])
			setWorld(snap(slices.DeleteFunc(slices.Clone(currentWorld().Peds), func(p Ped) bool { return p.ID == f[2] })...))
		}
	}
}

func (g *keptGame) settle() {
	time.Sleep(2 * time.Second)
	for {
		g.mu.Lock()
		quiet := time.Since(g.last)
		g.mu.Unlock()
		if quiet > 2*time.Second {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func Test_KeptOutfitBody(t *testing.T) {
	youthCatalogue(t)
	shirt, trousers := "44E21C90"+youthPiece(t, "T-shirts & shirts", "T-Shirt")[8:], "44E21C90"+youthPiece(t, "Pants & jeans", "Jeans")[8:]
	jacket, hat := "44E21C90"+youthPiece(t, "Jackets", "Jacket")[8:], "44E21C90"+youthPiece(t, "Hats & caps", "Cap")[8:]
	own := []string{keptHead, keptHair, keptHands}
	gameClothMu.Lock()
	oldCloth, oldSeen := gameCloth, gameClothSeen
	gameCloth, gameClothSeen = map[string]bool{shirt[8:]: true, trousers[8:]: true, jacket[8:]: true, hat[8:]: true}, true
	gameClothMu.Unlock()
	t.Cleanup(func() {
		gameClothMu.Lock()
		gameCloth, gameClothSeen = oldCloth, oldSeen
		gameClothMu.Unlock()
	})
	plain, bareless := []string{shirt, trousers}, []string{keptHair, keptHands}
	hatted, jacketed := []string{shirt, trousers, hat}, []string{shirt, trousers, jacket}
	cases := []*keptCase{
		{name: "KEPT_1_BodyLost", worn: plain, kept: jacketed, wholeBy: 1, spawned: 2, end: plain},
		{name: "KEPT_2_BodyComesBack", worn: plain, kept: jacketed, bodyWins: true, wholeBy: 1, end: plain},
		{name: "KEPT_3_UnderAHat", worn: hatted, kept: []string{shirt, trousers, hat, jacket}, wholeBy: 2, spawned: 2, end: hatted},
		{name: "KEPT_4_InAVehicle", worn: plain, body: bareless, kept: jacketed, rides: 2, wholeBy: 3, spawned: 1, end: plain},
		{name: "KEPT_5_AlreadyBroken", worn: plain, body: bareless, kept: plain, wholeBy: 1, spawned: 1, end: plain},
		{name: "KEPT_6_HatHidesHair", worn: plain, kept: hatted, hides: hat, wholeBy: 1, end: hatted},
		{name: "KEPT_7_AnotherLook", worn: plain, body: []string{keptOther, keptHair, keptHands}, kept: plain, end: plain},
		{name: "KEPT_8_NoLookKnown", worn: plain, body: bareless, kept: plain, noLook: true, end: plain},
		{name: "KEPT_9_HatComesBack", worn: hatted, look: plain, kept: []string{shirt, trousers, hat, jacket}, bodyWins: true, wholeBy: 2, end: hatted},
		{name: "KEPT_10_LostUnderAHidingHat", worn: plain, kept: hatted, hides: hat, breaks: 4, wholeBy: 1, spawned: 1, end: hatted},
		{name: "KEPT_11_CountStartsAgain", worn: plain, kept: plain, repaired: keptRepairs, breaks: 2, wholeBy: 1, spawned: 1, end: plain},
		{name: "KEPT_12_HatWithNoLookKnown", worn: hatted, look: plain, body: bareless, kept: hatted, noLook: true, end: hatted},
	}
	g := &keptGame{peds: map[string]*keptPed{}, person: map[string]*keptPerson{}, last: time.Now()}
	var peds []Ped
	old := currentWorld()
	npcMu.Lock()
	for i, c := range cases {
		c.id = strings.Repeat(string(rune('b'+i)), 32)
		c.who = &keptPerson{id: c.id, key: fmt.Sprintf("%024x", 0xabc0+i), own: own, first: c.worn, bodyWins: c.bodyWins, hides: c.hides}
		g.person[c.id] = c.who
		g.peds[c.id] = &keptPed{body: slices.Clone(own), clothes: slices.Clone(c.worn)}
		if c.body != nil {
			g.peds[c.id].body, g.peds[c.id].broken = c.body, true
		}
		peds = append(peds, Ped{ID: c.id, X: 2, Human: true, HP: 200, Follower: true, MK: "1", Veh: c.rides > 0})
		npcs[c.id] = &NPC{Key: c.id, ID: c.id, Name: c.name, Age: 30, LastSeen: time.Now(), Persistent: true, Following: true,
			ModelKey: "1", Outfit: c.who.key, OutfitMK: "1", OrigBody: own, KeptClothes: c.kept}
		if c.noLook {
			npcs[c.id].Outfit = ""
		}
		byEntity[c.id] = c.id
	}
	npcMu.Unlock()
	for _, c := range cases {
		if c.look != nil {
			c.who.first = c.look
		}
		keptRepaired[c.id] = c.repaired
	}
	setWorld(snap(peds...))
	stop, done := make(chan struct{}), make(chan struct{})
	for len(cmdCh) > 0 {
		<-cmdCh
	}
	go func() {
		defer close(done)
		for {
			select {
			case c := <-cmdCh:
				g.answer(c, jacket)
			case <-stop:
				return
			}
		}
	}()
	t.Cleanup(func() {
		close(stop)
		<-done
		npcMu.Lock()
		for _, c := range cases {
			delete(npcs, c.id)
			delete(byEntity, c.id)
			delete(byEntity, c.who.id)
			delete(keptTry, c.id)
			delete(keptRepaired, c.id)
			delete(keptHidden, c.id)
			keptBared.Delete(c.id)
			respawnLast.Delete(c.id)
		}
		npcMu.Unlock()
		setWorld(old)
	})
	const rounds = 6
	for round := 1; round <= rounds; round++ {
		s := snap(slices.Clone(currentWorld().Peds)...)
		g.mu.Lock()
		for _, c := range cases {
			delete(keptTry, c.id)
			respawnLast.Delete(c.id)
			clothChanged.Delete(c.who.id)
			c.who.sets = 0
			c.who.firsts = append(c.who.firsts, 0)
			if p := g.peds[c.who.id]; round == c.breaks {
				p.broken, p.body = true, slices.DeleteFunc(slices.Clone(p.body), func(it string) bool { return it == keptHead })
			}
			if i := slices.IndexFunc(s.Peds, func(p Ped) bool { return p.ID == c.who.id }); round > c.rides {
				s.Peds[i].Veh = false
			}
		}
		g.mu.Unlock()
		setWorld(s)
		outfitKeepTick(s)
		g.settle()
		g.mu.Lock()
		for _, c := range cases {
			p := g.peds[c.who.id]
			lost := bodyMissing(own, slices.Concat(p.body, p.clothes))
			if c.wholeBy > 0 && round >= c.wholeBy && len(lost) > 0 {
				t.Errorf("%s: check %d leaves %v missing", c.name, round, lost)
			}
			if round <= c.rides && c.who.sets > 0 {
				t.Errorf("%s: dressed %d times in a vehicle", c.name, c.who.sets)
			}
			if round == rounds && c.who.sets > 0 {
				t.Errorf("%s: check %d still sends %d changes", c.name, round, c.who.sets)
			}
		}
		g.mu.Unlock()
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g.mu.Lock()
			defer g.mu.Unlock()
			p, kept := g.peds[c.who.id], npcSnapshot(c.id).KeptClothes
			if !sameSet(p.clothes, c.end) || !sameSet(kept, c.end) {
				t.Errorf("wears %v and keeps %v, want %v", p.clothes, kept, c.end)
			}
			if c.who.spawned != c.spawned {
				t.Errorf("%d fresh copies, want %d", c.who.spawned, c.spawned)
			}
			if want := []int{2, 2, 2, 0, 0, 0}; c.noLook && !slices.Equal(c.who.firsts, want) {
				t.Errorf("the six checks put the body on %v times, want %v", c.who.firsts, want)
			}
		})
	}
}
