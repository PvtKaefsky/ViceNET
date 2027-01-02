package main

// "Companion" beside the game's own Greet / Taunt while the player focuses (right mouse button, LT) on someone who is with
// them (plugin/src/companionmenu.h draws the pages and says what was chosen). Inside it: Give Item, Give... (Give
// Weapon, Give Bag, Zombix), Take... (Take Weapon, Take Bag), Handhold, Anims. Somebody down or dead has "Revive"
// (Adrenaline) instead: aidmenu.go. The setting is "companion_menu". The hand-overs are in
// handover.go and baghandover.go. Everybody else has "Interact" in its place: interactmenu.go.

import (
	"encoding/json"
	"strings"
	"sync"
	"time"
)

const (
	companionMenuRange = 12.0 // the game's focus reaches about this far

	menuTop     = "Companion"
	menuItem    = "Give Item"
	menuGives   = "Give..."
	menuTakes   = "Take..."
	menuGive    = "Give Weapon"
	menuTake    = "Take Weapon"
	menuGiveBag = "Give Bag"
	menuTakeBag = "Take Bag"
	menuHold    = "Handhold"
	menuFree    = "Let Go"
	menuAnim    = "Anims"
	menuBack    = "Back"

	// (2.5.7) on somebody who isn't with the player (Interact)
	menuFollow  = "Follow Me"
	menuContact = "Get Contact"

	// (2.5.3) the Orders and Social pages (companionorders.go)
	menuOrders = "Orders"
	menuSocial = "Social..."
	menuLoot   = "Loot & Bags" // (2.5.8) no longer in the menu (its orders stay for F3 and the API)
	// (2.5.8) Orders → Activities... (companionactivities.go): answered out loud by the companion
	menuActivities = "Activities..."
	menuMingle     = "Mingle"
	menuSandbox    = "Sandbox"
	menuMakePlan   = "Make a Plan"
	menuInvite     = "Invite Friend"
	menuVehicles   = "Vehicles"
	menuDriving    = "Driving"
	menuAnimations = "Animations" // Social's way into the page of animations (menuAnim)
)

// menuOrderPages (2.5.3): what each Orders page holds (labels from orderLabel), in order.
var menuOrderPages = map[string][]string{
	menuVehicles: {OrderBringMyCar, OrderOrderMyCar, OrderSellCar},
	menuDriving:  {OrderFollowByCar, OrderTakeWheel},
}

// menuOrderOf: the order a menu choice on that page is ("" none).
func menuOrderOf(page, pick string) string {
	if page == menuOrders && pick == orderLabel[OrderComeBack] {
		return OrderComeBack
	}
	for _, t := range menuOrderPages[page] {
		if orderLabel[t] == pick {
			return t
		}
	}
	return ""
}

// the pages of Anims: what is read on the screen, and the animation it plays
var menuAnims = map[string][][2]string{
	"Hugs":      {{"Hug", "hug"}, {"Supportive Hug", "supportive hug"}, {"Playful Hug", "playful hug"}, {"Holding Hug", "holding hug"}},
	"Kisses":    {{"Kiss", "kiss"}, {"Passionate Kiss", "passionate kiss"}, {"Long Kiss", "long kiss"}, {"Cheek Kiss", "kiss on the cheek"}},
	"Greetings": {{"Fist Bump", "fist bump"}, {"Long Fist Bump", "long fist bump"}, {"Dap Up", "dap up"}},
	"Fun":       {{"Celebrate", "celebrate"}, {"Play Around", "play around"}, {"Playful Touch", "playful touch"}, {menuDance, ""}},
	menuDance:   {{"Twirl and Drop", "dance twirl"}, {"Show Off", "dance show off"}, {"Sway and Embrace", "dance embrace"}, {"Slow Dance", "dance slow"}},
}

const menuDance = "Dance" // a page of Fun (dance.go)

var (
	cmMu     sync.Mutex
	cmSent   string
	cmSentAt time.Time
	cmUp     bool   // the menu is on the screen: MANAGE, in the same corner on the same keys, stays away meanwhile
	cmHand   string // whose hand the player holds
	cmAsked  string // who the player asked it of in the menu: why it failed is told to the player then
	cmNoted  = map[string]time.Time{}
)

// companionMenuReset: a fresh ViceNet.asi knows nothing of all this.
func companionMenuReset() {
	cmMu.Lock()
	cmSent, cmUp, cmHand, cmAsked = "", false, "", ""
	cmMu.Unlock()
}

func companionMenuUp() bool {
	cmMu.Lock()
	defer cmMu.Unlock()
	return cmUp
}

// onCompanionMenuUp: {"t":"pmenu_on","on":..}
func onCompanionMenuUp(line []byte) {
	var m struct{ On bool }
	if json.Unmarshal(line, &m) != nil {
		return
	}
	cmMu.Lock()
	cmUp = m.On
	cmMu.Unlock()
	if m.On {
		syncPrompt2("") // the next snapshot after it closes brings MANAGE back
	}
}

// companionMenuPeople: who has the option: those with the player, near. In a fight too, theirs or the player's:
// then the menu holds the hand-overs only (the plugin says so with each choice, "fight"). (2.5.7) In a car too, theirs
// or the player's: then only what can be done from a car (menuInCar).
func companionMenuPeople(s *Snapshot) []string {
	if s == nil {
		return nil
	}
	var l []string
	for _, p := range s.Peds {
		if !menuReach(s, p) || !isCompanionNow(s, p.ID) || aidDownHere(s, p) {
			continue
		}
		if l = append(l, p.ID); len(l) == 8 {
			break
		}
	}
	return append(l, aidDownPeople(s, 8-len(l))...) // down or dead: "Revive" (aidmenu.go)
}

// menuReach: near, and nobody the story needs. (2.5.7) Sitting in a car counts (the plugin opens the menu on someone
// in a car when he aims at them with the focus button held).
func menuReach(s *Snapshot, p Ped) bool {
	return !p.Dead && !p.Prot && p.Human && p.PC == 0 && s.distToPlayer(p) <= companionMenuRange
}

// menuInCar (2.5.7): they or the player are in a vehicle: hand-overs, holding hands and the two-person animations
// can't be done through a car, so those buttons stay empty; orders, Follow Me and Get Contact stay.
func menuInCar(s *Snapshot, id string) bool {
	if s == nil {
		return false
	}
	p, ok := s.ped(id)
	return s.Player.Veh || (ok && p.Veh)
}

// menuRidingTogether (2.5.13): they sit in the car the player is in (Zombix works from a seat: nothing changes hands)
func menuRidingTogether(s *Snapshot, id string) bool {
	if s == nil || !s.Player.Veh {
		return false
	}
	p, ok := s.ped(id)
	return ok && p.Veh && p.Inpv
}

// (2.5.8) Give... and Take... stay in a car: a gun changes hands without the hand-over animation (menuMoveGun), and
// Take Bag waits until you're both out of the car (the bag is a carried object: the game carries it on foot only).
var menuNotInCar = map[string]bool{menuItem: true, menuSocial: true, menuAnim: true, menuAnimations: true,
	menuHold: true, menuFree: true, aidZombix: true, menuGiveBag: true,
	menuMingle: true, menuSandbox: true} // (2.5.8) on foot only; Make a Plan and Invite Friend work from a seat

func menuCarPage(l []string) []string { return menuCarPageFor("", l) }

// menuCarPageFor: the page as it is in a car (nil: nothing on it can be done from there).
func menuCarPageFor(page string, l []string) []string {
	if page == menuAnim || menuAnims[page] != nil || page == menuSocial {
		return nil
	}
	out := make([]string, len(l))
	any := false
	for i, x := range l {
		if !menuNotInCar[x] {
			out[i] = x
			any = any || (x != "" && x != menuBack)
		}
	}
	if !any {
		return nil
	}
	return out
}

// syncCompanionMenu: with every snapshot; said again every 10 s, for a plugin that was loaded anew.
func syncCompanionMenu(s *Snapshot) {
	aidTrack(s)     // who is with him, and since when anybody is down (aidmenu.go)
	bagQueueTick(s) // (2.5.8) a Take Bag asked for in a car
	var l []string
	if C().CompanionMenu {
		l = companionMenuPeople(s)
	}
	if C().InteractMenu {
		l = append(l, interactPeople(s, menuPeopleMax-len(l))...)
	}
	want := companionMenuOffer(l)
	cmMu.Lock()
	send := want != cmSent || want != "" && time.Since(cmSentAt) > 10*time.Second
	if send {
		cmSent, cmSentAt = want, time.Now()
	}
	cmMu.Unlock()
	if send {
		sendCmd("PMENU", want)
	}
}

// menuPage: what a page holds, top to bottom, "" = that button stays empty. adult: may take part in the two-person
// animations and hold hands; never in a fight. has: does this game have the animation.
func menuPage(page string, adult, holding bool, has func(string) bool) []string {
	var anims func(p string) []string // Fun has the page of dances in it
	anims = func(p string) (l []string) {
		for _, x := range menuAnims[p] {
			if x[1] != "" && has(x[1]) || x[1] == "" && x[0] == menuDance && p != menuDance && len(anims(menuDance)) > 0 {
				l = append(l, x[0])
			}
		}
		return l
	}
	pad := func(l []string) []string { // Back always on the last button
		for len(l) < 4 {
			l = append(l, "")
		}
		return append(l, menuBack)
	}
	switch {
	case page == menuTop: // (2.5.3) Give Item | Give... | Take... | Orders | Social...
		l := []string{menuItem, menuGives, menuTakes, menuOrders}
		if !adult {
			return l
		}
		return append(l, menuSocial)
	case page == menuSocial && adult:
		if holding {
			return pad([]string{menuFree, menuAnimations})
		}
		return pad([]string{menuHold, menuAnimations})
	case page == menuOrders: // (2.5.8) Activities... in place of Loot & Bags
		return []string{menuActivities, menuVehicles, menuDriving, orderLabel[OrderComeBack], menuBack}
	case page == menuActivities: // (2.5.8) requests answered in words, not plain orders
		return []string{menuMingle, menuSandbox, menuMakePlan, menuInvite, menuBack}
	case menuOrderPages[page] != nil:
		var l []string
		for _, t := range menuOrderPages[page] {
			l = append(l, orderLabel[t])
		}
		return pad(l)
	case page == menuOthers: // Anims on the same button as in the other one; (2.5.7) Follow Me and Get Contact
		if !adult {
			return []string{menuItem}
		}
		return []string{menuItem, menuFollow, menuContact, "", menuAnim}
	case page == aidPage: // somebody down or dead (aidmenu.go)
		return []string{aidAdrenaline}
	case page == menuGives:
		return pad([]string{menuGive, menuGiveBag})
	case page == menuTakes:
		return pad([]string{menuTake, menuTakeBag})
	case page == menuAnim && adult:
		var l []string
		for _, p := range []string{"Hugs", "Kisses", "Greetings", "Fun"} {
			if len(anims(p)) > 0 {
				l = append(l, p)
			}
		}
		return pad(l)
	case menuAnims[page] != nil && adult:
		return pad(anims(page))
	}
	return nil
}

// menuNext: the page a choice opens, "" when it is something to do.
func menuNext(page, pick string) string {
	switch {
	case page == "" && pick == menuOthers:
		return menuOthers
	case page == "" && pick == aidPage:
		return aidPage
	case page == "" && pick == menuTop, pick == menuBack && (page == menuAnim || page == menuGives || page == menuTakes || page == menuOrders || page == menuSocial):
		return menuTop
	case page == menuTop && (pick == menuGives || pick == menuTakes || pick == menuOrders || pick == menuSocial):
		return pick
	case page == menuOrders && menuOrderPages[pick] != nil:
		return pick
	case page == menuOrders && pick == menuActivities: // (2.5.8)
		return menuActivities
	case page == menuActivities && pick == menuBack:
		return menuOrders
	case pick == menuBack && menuOrderPages[page] != nil:
		return menuOrders
	case page == menuSocial && pick == menuAnimations:
		return menuAnim
	case pick == menuBack && page == menuGive:
		return menuGives
	case pick == menuBack && page == menuTake:
		return menuTakes
	case page == "Fun" && pick == menuDance:
		return menuDance
	case page == menuDance && pick == menuBack:
		return "Fun"
	case pick == menuAnim && (page == menuTop || page == menuOthers), pick == menuBack && menuAnims[page] != nil:
		return menuAnim
	case page == menuAnim && menuAnims[pick] != nil:
		return pick
	}
	return ""
}

// menuShown (2.5.14): a button that opens another page ends in "..." (Orders..., Vehicles..., Driving..., Animations...,
// Anims..., Hugs..., Dance...), so the player knows more options follow. The pages keep their own names.
func menuShown(page string, l []string) []string {
	out := make([]string, len(l))
	for i, x := range l {
		out[i] = x
		if x != "" && x != menuBack && !strings.HasSuffix(x, "...") && menuNext(page, x) != "" {
			out[i] = x + "..."
		}
	}
	return out
}

// menuUnshown (2.5.14): the button's text back to the choice it stands for. "Give...", "Social..." and the like have the
// dots in their own names and stay as they are; "Companion...", "Interact..." and "Revive..." are the game focus menu's
// options (companionmenu.h).
func menuUnshown(page, pick string) string {
	t, ok := strings.CutSuffix(pick, "...")
	if !ok || menuNext(page, pick) != "" {
		return pick
	}
	if menuNext(page, t) != "" {
		return t
	}
	return pick
}

func menuPicked(page, pick string) string {
	for _, x := range menuAnims[page] {
		if x[0] == pick {
			return x[1]
		}
	}
	return ""
}

// menuAnimation: one of the menu's animations by its own name: from the list in use, else as ViceNet ships it. A list saved
// before the menu existed hasn't got them all, and it stays as it is.
func menuAnimation(name string) (pairedAnim, bool) {
	known := false
	for _, l := range menuAnims {
		for _, x := range l {
			known = known || x[1] == name
		}
	}
	if !known || name == "" {
		return pairedAnim{}, false
	}
	if danceKey(name) != "" { // dance.go: the next of them is taken when it plays
		if danceHave(danceKey(name)) {
			return pairedAnim{Name: name}, true
		}
		return pairedAnim{}, false
	}
	for _, a := range append(pairedAnims(), pairedList(defaultPairedAnims)...) {
		if a.Name != name {
			continue
		}
		paMu.Lock()
		have := paHave[animHash(a.DictA)] && paHave[animHash(a.DictB)]
		paMu.Unlock()
		if have {
			return a, true
		}
	}
	return pairedAnim{}, false
}

// onCompanionMenu: {"t":"pmenu","id":..,"page":..,"pick":..,"fight":..}
func onCompanionMenu(line []byte) {
	var m struct {
		ID, Page, Pick string
		Fight          bool
	}
	if json.Unmarshal(line, &m) != nil || m.ID == "" {
		return
	}
	m.Pick = menuUnshown(m.Page, companionMenuPick(m.Page, m.Pick)) // (2.5.14) "Orders..." on the button is Orders
	if m.Page == menuTakes && m.Pick == menuTake || m.Page == menuGives && m.Pick == menuGive {
		go menuGuns(m.ID, m.Pick) // handover.go: which of the guns; the plugin waits for the page
		return
	}
	root := menuRoot(currentWorld(), m.ID)
	if next := menuNext(m.Page, m.Pick); next != "" {
		if next == menuTop || next == menuOthers { // as they are now: they may have joined or left meanwhile
			next = root
		}
		if next == menuTop && m.Page == menuAnim { // (2.5.3) a companion's animations are on Social: Back goes there
			next = menuSocial
		}
		cmMu.Lock()
		holding := cmHand == m.ID
		cmMu.Unlock()
		has := func(name string) bool { _, ok := menuAnimation(name); return ok }
		l := aidPageFor(currentWorld(), next, menuPage(next, !m.Fight && pairedAgeOK(m.ID) == "", holding, has))
		if l != nil && menuInCar(currentWorld(), m.ID) {
			l = menuCarPageFor(next, l) // (2.5.7) only what works through a car
			if l != nil && next == menuGives && menuRidingTogether(currentWorld(), m.ID) {
				l = aidPageFor(currentWorld(), next, l) // (2.5.13) Zombix in the same car: no hand-over to do
			}
		}
		if l != nil {
			l = menuShown(next, l) // (2.5.14) what opens more options says so
			sendCmd("PMPAGE", m.ID, next, companionMenuLabels(next, l))
			docWrite("ui", root+" menu on "+shortName(m.ID)+": page "+next+" ["+strings.Join(l, " | ")+"]") // (2.5.11) what each button held
			if root == menuOthers {
				sendCmd("ACT", "face", m.ID, noID, "") // a passer-by stops and turns to the player; who sits or leans only looks
			}
			return
		}
	}
	sendCmd("PMPAGE", m.ID, "", "")
	docWrite("ui", root+" menu on "+shortName(m.ID)+": "+m.Pick)
	go menuDo(m.ID, m.Page, m.Pick)
}

func menuDo(id, page, pick string) {
	if pick == aidZombix || pick == aidAdrenaline { // aidmenu.go
		aidUse(id, pick)
		return
	}
	s := currentWorld()
	if s != nil && !isCompanionNow(s, id) {
		interactDo(s, id, page, pick)
		return
	}
	n := npcSnapshot(id)
	if s == nil || n.Key == "" {
		return
	}
	if page == menuActivities { // (2.5.8) asked of them in words: they answer, and only a heard yes starts it
		if isCompanionActivityPick(pick) {
			if !isCompanionNow(s, id) || n.ID != id {
				return // a reused handle: never someone else
			}
			requestCompanionActivity(n, pick)
		}
		return
	}
	if a := menuPicked(page, pick); a != "" {
		menuPlay(s, n, a)
		return
	}
	if page == menuTake || page == menuGive {
		menuMoveGun(n, page, menuGunPicked(id, page, pick))
		return
	}
	if pick == menuTakeBag && menuInCar(s, id) { // (2.5.8) in a car: once you're both out
		queueBagBack(n)
		return
	}
	if t := menuOrderOf(page, pick); t != "" {
		menuExecuteCompanionOrder(n, id, t)
		return
	}
	switch pick {
	case menuItem:
		if err := gameHandover(n, true, "item", nil, ""); err != nil {
			menuSay(n, err.Error())
		}
	case menuGiveBag, menuTakeBag:
		startBag(n, pick == menuGiveBag)
	case menuHold:
		if pairedAgeOK(id) != "" {
			return
		}
		cmMu.Lock()
		cmAsked = id
		cmMu.Unlock()
		sendCmd("HHOLD", id, "on")
	case menuFree:
		sendCmd("HHOLD", id, "off")
	}
}

func menuPlay(s *Snapshot, n NPC, anim string) {
	a := actionByName("PairedAnimWithPlayer")
	if a == nil || a.run == nil {
		return
	}
	prm := map[string]string{"anim": anim, "_forced": "1"}
	pairedViaMenu.Store(n.ID, time.Now()) // (2.2.26) the paired_anim event says it came from the menu
	runActionQuiet(a, s, n, prm)
	if why := prm["_failed"]; why != "" {
		menuSay(n, why)
	} else if notedNow(n.Key + "|" + anim) {
		addMemory(n.Key, "You and "+playerName()+" did this together: "+anim+".")
	}
}

// menuSay: why nothing happened, in words for the player.
func menuSay(n NPC, why string) {
	docWrite("ui", "The menu on "+n.Name+": not done: "+why)
	uiToast(menuWhy(n.Name, why))
}

func menuWhy(name, why string) string {
	has := func(l ...string) bool {
		for _, w := range l {
			if strings.Contains(why, w) {
				return true
			}
		}
		return false
	}
	gun := func(after string) string {
		_, g, _ := strings.Cut(why, after+": ")
		return firstNonEmpty(g, "gun")
	}
	switch {
	case has(aiOffWhy):
		return name + " can't answer that with ViceNet's AI off"
	case has("nothing in the hand"):
		return "You have nothing in your hand to give"
	case has("you have no gun", "no gun in the hand"):
		return "You have no gun to give"
	case has("they have no gun"):
		return name + " has no gun to give you"
	case has("the player carries no bag"):
		return "You carry no bag to give"
	case has("they carry no bag"):
		return name + " carries no bag"
	case has("the player already carries something"):
		return "You already carry something"
	case has("they already carry something"):
		return name + " already carries something"
	case has(sameGunWhy):
		return name + " already carries a " + gun(sameGunWhy)
	case has(sameGunYouWhy):
		return "You already carry a " + gun(sameGunYouWhy)
	case has(onlyPistolWhy):
		return "The game doesn't let anyone hand over their only pistol"
	case has(gameSaysNo + ": "):
		return "The game doesn't allow handing over the " + gun(gameSaysNo) + " right now"
	case has("can't be done now"):
		return "The game doesn't allow handing that over right now"
	case has("a fight", "busy", "under way"):
		return "Not now: " + name + " is busy, or there is a fight"
	case has("vehicle", "not on foot"):
		return "Not in a vehicle"
	case has("too far"):
		return name + " is too far away"
	}
	return "That didn't work with " + name + " now"
}

// notedNow: one memory of a thing per 10 minutes, however often it is done.
func notedNow(what string) bool {
	cmMu.Lock()
	defer cmMu.Unlock()
	if time.Since(cmNoted[what]) < 10*time.Minute {
		return false
	}
	cmNoted[what] = time.Now()
	return true
}

// ---- hand in hand

// onHandhold: {"t":"handhold","id":..,"on":..,"why":..}
func onHandhold(line []byte) {
	var m struct {
		ID, Why string
		On      bool
	}
	if json.Unmarshal(line, &m) != nil || m.ID == "" {
		return
	}
	cmMu.Lock()
	had, asked := cmHand == m.ID, cmAsked == m.ID
	if m.On {
		cmHand = m.ID
	} else if had {
		cmHand = ""
	}
	if asked {
		cmAsked = ""
	}
	cmMu.Unlock()
	n := npcSnapshot(m.ID)
	switch {
	case m.On:
		if notedNow(n.Key + "|hands") {
			addMemory(n.Key, "You walked hand in hand with "+playerName()+".")
		}
		docWrite("action", "holding hands with "+n.Name)
		if !had { // (2.2.26) for triggers (nothing about the holding itself changes)
			emitEvent("hand_hold", map[string]any{"via_menu": asked}, "player", m.ID, EmitOpts{Text: playerName() + " took " + n.Name + "'s hand", ShortLived: true, Importance: 3})
		}
	case had:
		docWrite("action", "no longer holding hands with "+n.Name+" "+m.Why)
		emitEvent("hand_hold_end", map[string]any{"why": m.Why}, "player", m.ID, EmitOpts{Text: playerName() + " and " + n.Name + " let go of each other's hands", ShortLived: true, Importance: 2})
	case asked:
		menuSay(n, m.Why)
	default:
		docWrite("action", "not holding hands with "+n.Name+": "+m.Why)
	}
}

func handHeldNow() string {
	cmMu.Lock()
	defer cmMu.Unlock()
	return cmHand
}

// holdNote: for the prompt of the one whose hand the player holds.
func holdNote(id string) []string {
	if id == "" || handHeldNow() != id {
		return nil
	}
	return []string{"RIGHT NOW you and " + playerName() + " are holding hands, side by side. It is still going on: don't take their hand again. HoldHands with \"no\" lets go."}
}

var handNo = map[string]bool{"no": true, "off": true, "false": true, "let go": true, "stop": true, "0": true}

func holdActions() []*ActionDef {
	return []*ActionDef{{Name: "HoldHands", Category: "Gestures", DefaultOn: true, Params: `{"hold": "yes to take the player's hand, no to let go of it"}`,
		Description: "Take the player's hand and walk hand in hand with them, or let go again. When they ask for it or reach for your hand and you want to, or on your own when you two are close enough for that.",
		Effect:      "the game's own hand holding, until a fight, a car or one of you lets go", When: "you are with the player, both on foot, no fight",
		eligible: func(p Ped, n NPC, s *Snapshot) bool {
			return (n.Following || p.Follower) && onFoot(p) && !s.Player.Veh && !p.Combat
		},
		run: func(s *Snapshot, n NPC, prm map[string]string) string {
			held := handHeldNow() == n.ID
			if handNo[strings.ToLower(strings.TrimSpace(prm["hold"]))] {
				if held {
					sendCmd("HHOLD", n.ID, "off")
				}
				return ""
			}
			if held {
				return ""
			}
			if why := pairedAgeOK(n.ID); why != "" {
				prm["_failed"] = "holding hands refused: " + why
				return ""
			}
			sendCmd("HHOLD", n.ID, "on")
			return ""
		}}}
}

func init() { actionDefs = append(actionDefs, holdActions()...) }

// menuExecuteCompanionOrder (2.5.3): an order picked in the menu, for the very person it was picked on (their record
// still has that body: a handle the game gave to someone else meanwhile is nobody's order).
func menuExecuteCompanionOrder(n NPC, id, typ string) {
	if n.ID != id || n.Key == "" {
		docWrite("ui", "The menu's order "+orderLabel[typ]+": that person's body changed meanwhile: not done")
		return
	}
	if _, err := startCompanionOrder(n.Key, typ, OrderParameters{Source: "menu"}); err != nil {
		docWrite("ui", "The menu on "+n.Name+": "+orderLabel[typ]+": not done: "+err.Error())
		uiToast(orderLabel[typ] + ": " + shortWhy(err.Error()))
	}
}

// shortWhy: the first part of a reason, short enough for a notice (the whole of it is on F3 and the dashboard).
func shortWhy(why string) string {
	if strings.HasPrefix(why, "not possible") {
		if i := strings.Index(why, ":"); i > 0 {
			return why[:i]
		}
	}
	if len(why) > 110 {
		if i := strings.LastIndex(why[:110], " "); i > 40 {
			return why[:i] + "..."
		}
	}
	return why
}
