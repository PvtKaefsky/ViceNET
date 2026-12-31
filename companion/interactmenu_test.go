package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Who has "Interact": the calm ones who aren't with the player, the nearest first when there are too many.
func TestInteractWho(t *testing.T) {
	ok := func(id string, x float64) Ped { return Ped{ID: id, Human: true, HP: 200, X: x} }
	with := func(p Ped, f func(*Ped)) Ped { f(&p); return p }
	s := snap(ok("im-near", 2), with(ok("im-crew", 3), func(p *Ped) { p.Follower = true }),
		ok("im-far", companionMenuRange+1), with(ok("im-dead", 1), func(p *Ped) { p.Dead = true }), with(ok("im-story", 1), func(p *Ped) { p.Prot = true }),
		with(ok("im-car", 1), func(p *Ped) { p.Veh = true }), with(ok("im-flee", 1), func(p *Ped) { p.Flee = true }),
		with(ok("im-fight", 1), func(p *Ped) { p.Combat = true }), with(ok("im-after-him", 1), func(p *Ped) { p.Tgt = "player" }),
		with(ok("im-down", 1), func(p *Ped) { p.Down = true }), with(ok("im-named", 1), func(p *Ped) { p.PC = 5 }))
	if got := strings.Join(interactPeople(s, menuPeopleMax), ","); got != "~im-car,~im-near" { // (2.5.7) in a car too
		t.Error(got)
	}
	if got := strings.Join(companionMenuPeople(s), ","); got != "im-crew" {
		t.Error("companions: ", got)
	}
	s.Player.Combat = true
	if l := interactPeople(s, menuPeopleMax); l != nil {
		t.Error("in the player's fight: ", l)
	}
	var crowd []Ped
	for i := 0; i < 30; i++ {
		crowd = append(crowd, ok(fmt.Sprintf("im-%02d", 29-i), 0.3*float64(30-i)))
	}
	l := interactPeople(snap(crowd...), menuPeopleMax)
	if len(l) != menuPeopleMax || l[0] != "~im-00" || l[len(l)-1] != "~im-15" {
		t.Error(l)
	}
}

// Nothing of a companion's beyond Give Item and Anims; no Anims for somebody under 18.
func TestInteractPages(t *testing.T) {
	all := func(string) bool { return true }
	if got := strings.Join(menuPage(menuOthers, true, false, all), "|"); got != "Give Item|Follow Me|Get Contact||Anims" { // (2.5.7)
		t.Error(got)
	}
	if got := strings.Join(menuPage(menuOthers, false, false, all), "|"); got != "Give Item" {
		t.Error(got)
	}
	for _, x := range []string{menuGives, menuTakes, menuHold} {
		if menuNext(menuOthers, x) != "" {
			t.Error(x)
		}
	}
	s := snap(Ped{ID: "im-a", Human: true}, Ped{ID: "im-b", Human: true, Guard: true})
	if menuRoot(s, "im-a") != menuOthers || menuRoot(s, "im-b") != menuTop {
		t.Error("the wrong first page")
	}
}

// Every animation of the menu either plays at once or has its own words, which come back as that very animation; none is both.
func TestInteractAsk(t *testing.T) {
	says := map[string]bool{}
	for page, l := range menuAnims {
		for _, x := range l {
			if x[1] == "" { // a page of its own (Dance)
				continue
			}
			a := menuAskFor(x[1])
			if (a != nil) == greetAnims[x[1]] {
				t.Errorf("%s / %s: asked %v, at once %v", page, x[0], a != nil, greetAnims[x[1]])
			}
			if a == nil {
				continue
			}
			if says[a.says] || len(beatRe.FindAllString(a.says, -1)) != 1 {
				t.Errorf("%q", a.says)
			}
			says[a.says] = true
			if trig := `V says to you: "` + a.says + `"`; askedInMenu(playerWordsIn(trig)) != a {
				t.Errorf("not known again: %q", a.says)
			}
		}
	}
	if askedInMenu("I kiss you") != nil || askedInMenu("") != nil {
		t.Error("only the menu's own lines")
	}
}

// Their answer decides: a warm one plays it, a cold one or a kind no doesn't.
func TestInteractAnswer(t *testing.T) {
	const kiss, hug = "*I kiss you on the cheek*", "*I give you a playful hug*"
	for _, c := range []struct {
		said, reply string
		vibe        int
		want        string
	}{
		{kiss, "*smiles, leaning in* Well, hello to you too.", 2, "kiss on the cheek"},
		{kiss, "Ha, you're sweet. Maybe another time.", 1, ""},
		{kiss, "Do I know you?", 0, ""},
		{kiss, "*steps back* Back off, creep.", -3, ""},
		{hug, "*laughs* Okay, okay!", 1, "playful hug"},
		{hug, "*pushes you off* The hell?", 1, ""},
		{"nice weather", "*laughs* Sure is.", 2, ""},
	} {
		if got := menuAskTaken(c.said, c.reply, c.vibe); got != c.want {
			t.Errorf("%q %d: %q", c.reply, c.vibe, got)
		}
	}
}

func TestInteractPrompt(t *testing.T) {
	const id = "im-dana"
	worldMu.Lock()
	old := world
	world = snap(Ped{ID: id, Human: true, HP: 200, X: 1})
	worldMu.Unlock()
	defer func() { worldMu.Lock(); world = old; worldMu.Unlock() }()
	acts := []*ActionDef{actionByName("PairedAnimWithPlayer")}
	trig := playerName() + ` says to you: "*I give you a playful hug*"`
	getNPC(id)
	withNPC(id, func(n *NPC) { n.Age = 30 })
	note := menuAskNote(id, trig, acts)
	if !strings.Contains(note, " just hugged you. ") || !strings.Contains(note, `{"anim": "playful hug"}`) || !strings.Contains(note, "turn it down") {
		t.Errorf("%q", note)
	}
	if menuAskNote(id, trig, nil) != "" {
		t.Error("told of an action they don't have")
	}
	if got := withMenuAsk(map[string]any{"MenuAsk": note}, "prompt"); got != "prompt\n\n"+note {
		t.Errorf("%q", got)
	}
	if got := withMenuAsk(map[string]any{"MenuAsk": note, "Combat": true}, "prompt"); got != "prompt" {
		t.Errorf("in a fight: %q", got)
	}
	withNPC(id, func(n *NPC) { n.Age = 17 })
	if p := menuAskNote(id, trig, acts); p != "" {
		t.Errorf("under 18: %q", p)
	}
}

// Somebody serving a customer, and the customer: a hug or a kiss asked for in the menu is theirs to answer, for a short while and
// to the player only. Nothing else opens it.
func TestInteractAtTheCounter(t *testing.T) {
	const emp, cust, ask = "im-emp", "im-cust", "*I give you a playful hug*"
	s := snap(Ped{ID: emp, Human: true, HP: 200, X: 1}, Ped{ID: cust, Human: true, HP: 200, X: 2})
	worldMu.Lock()
	old := world
	world = s
	worldMu.Unlock()
	custMu.Lock()
	custLive[cust] = &customer{ID: cust, EmpID: emp, Stage: "talking", Spawned: time.Now()}
	custMu.Unlock()
	defer func() {
		worldMu.Lock()
		world = old
		worldMu.Unlock()
		custMu.Lock()
		delete(custLive, cust)
		custMu.Unlock()
	}()
	pair := actionByName("PairedAnimWithPlayer")
	open := func(id string) bool {
		p, _ := s.ped(id)
		ok, _ := evalRules(parseRuleDSL(builtinRules[pair.Name]), id)
		if own := pair.eligible(p, NPC{ID: id, Key: id}, s); own != ok {
			t.Fatalf("%s: the rules say %v, the action itself %v", id, ok, own)
		}
		return ok
	}
	for _, id := range []string{emp, cust} {
		other := map[string]string{emp: cust, cust: emp}[id]
		if open(id) {
			t.Error(id, "open with nothing from the player")
		}
		notePlayerLineTo(id, "How's the day going?")
		if open(id) {
			t.Error(id, "open after small talk")
		}
		notePlayerLineTo(id, ask)
		if !open(id) {
			t.Error(id, "not open when asked in the menu")
		}
		if open(other) && id == emp {
			t.Error("open for the other one too")
		}
		acts := []*ActionDef{pair}
		if len(actionsForTarget(acts, id, other)) != 0 || len(actionsForTarget(acts, id, "player")) != 1 {
			t.Error(id, "offered between the two of them, or not in the answer to the player")
		}
		lastToMu.Lock()
		v := lastTo[intentKeyOf(id)]
		v.at = time.Now().Add(-2 * menuAskedFor)
		lastTo[intentKeyOf(id)] = v
		lastToMu.Unlock()
		if open(id) {
			t.Error(id, "still open long after")
		}
	}
}

// (2.5.7) in a car: the menu is there, with only what works through a car
func TestMenuInCar256(t *testing.T) {
	s := snap(Ped{ID: "car-a", Human: true, Veh: true, X: 3}, Ped{ID: "car-b", Human: true, Guard: true, Veh: true, X: 3})
	if !menuReach(s, s.Peds[0]) {
		t.Fatal("someone in a car out of reach")
	}
	all := func(string) bool { return true }
	if got := strings.Join(menuCarPage(menuPage(menuOthers, true, false, all)), "|"); got != "|Follow Me|Get Contact||" {
		t.Error(got)
	}
	if got := strings.Join(menuCarPage(menuPage(menuTop, true, false, all)), "|"); !strings.Contains(got, menuOrders) || strings.Contains(got, menuItem) || strings.Contains(got, menuSocial) {
		t.Error(got)
	}
	if menuCarPageFor(menuAnim, menuPage(menuAnim, true, false, all)) != nil {
		t.Error("animations offered in a car")
	}
	if !menuInCar(s, "car-a") {
		t.Error("not seen as in a car")
	}
}
