package main

import (
	"regexp"
	"sort"
	"strings"
	"time"
)

// "Interact": the menu of companionmenu.go on everybody else, with Give Item and Anims. Guns, bags and holding hands stay with
// companions. A greeting plays at once, as for a companion. A hug, a kiss or a touch is asked for: it becomes the player's
// *beat* in talk, and they answer it for themselves. The setting is "interact_menu".

const (
	menuOthers    = "Interact"
	menuPeopleMax = 16 // the plugin holds as many (g_fmFor)
)

// greetAnims: the ones nobody has to be asked for
var greetAnims = map[string]bool{"fist bump": true, "long fist bump": true, "handshake": true, "dap up": true, "celebrate": true}

// menuAsk: what choosing it on somebody who isn't a companion says in talk. did: what their prompt says the player just did.
type menuAsk struct{ anim, says, did string }

var menuAsks = []menuAsk{
	{"hug", "*I hug you*", "hugged you"},
	{"supportive hug", "*I give you a supportive hug*", "hugged you"},
	{"playful hug", "*I give you a playful hug*", "hugged you"},
	{"holding hug", "*I give you a long hug, holding you*", "hugged you"},
	{"kiss", "*I kiss you*", "kissed you"},
	{"passionate kiss", "*I give you a passionate kiss*", "kissed you"},
	{"long kiss", "*I give you a long kiss*", "kissed you"},
	{"kiss on the cheek", "*I kiss you on the cheek*", "kissed you"},
	{"play around", "*I start playing around with you*", "started playing around with you"},
	{"playful touch", "*I give you a playful touch*", "touched you playfully"},
	{"dance twirl", "*I ask you for a dance, a lively one with twirls*", "asked you to dance, a lively one with twirls"},
	{"dance show off", "*I ask you for a dance, to show off our moves*", "asked you to dance, a loose one to show off your moves"},
	{"dance embrace", "*I ask you for a dance, swaying close together*", "asked you to dance, swaying close together"},
	{"dance slow", "*I ask you for a slow dance*", "asked you for a slow dance"},
}

// askedInMenu: the player's line is one the menu says.
func askedInMenu(said string) *menuAsk {
	said = strings.TrimSpace(said)
	for i := range menuAsks {
		if menuAsks[i].says == said {
			return &menuAsks[i]
		}
	}
	return nil
}

func menuAskFor(anim string) *menuAsk {
	for i := range menuAsks {
		if menuAsks[i].anim == anim {
			return &menuAsks[i]
		}
	}
	return nil
}

// menuRoot: the first page on this person.
func menuRoot(s *Snapshot, id string) string {
	if aidIsDown(s, id) { // aidmenu.go
		return aidPage
	}
	if isCompanionNow(s, id) {
		return menuTop
	}
	return menuOthers
}

// interactCan: somebody who isn't with the player: calm, on their feet or seated, nothing against the player, who isn't in a fight.
func interactCan(s *Snapshot, p Ped) bool {
	return menuReach(s, p) && !s.Player.Combat && !p.Down && !p.Wr && !p.Ragdoll && !p.Combat && !p.Flee && !p.Shoot && !p.Aimg &&
		!isCompanionNow(s, p.ID) && !contactBlockedNow(s, npcSnapshot(p.ID))
}

// interactPeople: the nearest max of them, "~" before the id; in the order of their ids, so that a step taken doesn't make it
// another list.
func interactPeople(s *Snapshot, max int) []string {
	if s == nil || max <= 0 { // (2.5.7) in a car too, theirs or the player's
		return nil
	}
	var near []Ped
	for _, p := range s.Peds {
		if interactCan(s, p) {
			near = append(near, p)
		}
	}
	sort.SliceStable(near, func(i, j int) bool { return s.distToPlayer(near[i]) < s.distToPlayer(near[j]) })
	if len(near) > max {
		near = near[:max]
	}
	var l []string
	for _, p := range near {
		l = append(l, "~"+p.ID)
	}
	sort.Strings(l)
	return l
}

func interactDo(s *Snapshot, id, page, pick string) {
	p, here := s.ped(id)
	if !here || !interactCan(s, p) {
		menuSay(npcSnapshot(id), "busy")
		return
	}
	if getNPC(id) == nil { // someone new: as when talk begins
		return
	}
	n := npcSnapshot(id)
	switch { // (2.5.7) Follow Me: they become a companion; Get Contact: their number in the player's phone
	case page == menuOthers && pick == menuFollow:
		if pairedAgeOK(id) != "" {
			return
		}
		runAction(s, n, "FollowPlayer", map[string]string{"_byuser": "1"}) // as asked; someone who came to hurt him still never joins
		return
	case page == menuOthers && pick == menuContact:
		if pairedAgeOK(id) != "" {
			return
		}
		if hasContact(id) {
			menuSay(n, "you already have their number")
			return
		}
		runAction(s, n, "GiveContactToPlayer", map[string]string{"_forced": "1"}) // his choice in the menu: as from the dashboard (interactCan already left out anyone against him)
		return
	}
	if page == menuOthers && pick == menuItem {
		sendCmd("ACT", "face", id, noID, "")
		if err := gameHandover(n, true, "item", nil, ""); err != nil {
			menuSay(n, err.Error())
		}
		return
	}
	anim := menuPicked(page, pick)
	if anim == "" || pairedAgeOK(id) != "" {
		return
	}
	if greetAnims[anim] {
		menuPlay(s, n, anim)
		return
	}
	a := menuAskFor(anim)
	switch {
	case a == nil:
	case !C().AIOn:
		menuSay(n, aiOffWhy)
	default:
		playerSays(id, a.says, "menu")
	}
}

const aiOffWhy = "the AI is off"

// ---- their answer

const menuAskedFor = 45 * time.Second // from the player's line to the animation: their answer, and a few steps

// menuAskedNow: the last thing the player said to them, just now, was asked for in the menu.
func menuAskedNow(id string) bool {
	said, at := lastPlayerLineTo(id)
	return time.Since(at) < menuAskedFor && askedInMenu(said) != nil
}

func init() {
	deco("Actor", "asked_in_menu", "actor", "bool", "The player just asked them for a hug, a kiss or a touch in the Interact menu.", "", func(a []any) (any, error) {
		return menuAskedNow(actorID(argOr(a, 0))), nil
	})
}

// menuAskNote: the end of their prompt when the player just asked for one in the menu and the action is theirs to use. Adults
// only, as in the action.
func menuAskNote(id, trigger string, acts []*ActionDef) string {
	a := askedInMenu(playerWordsIn(trigger))
	offered := false
	for _, x := range acts {
		offered = offered || x.Name == "PairedAnimWithPlayer"
	}
	if a == nil || !offered || id == "" || pairedAgeOK(id) != "" {
		return ""
	}
	return "## Their move, right now\n" + playerName() + " just " + a.did + ". The game only shows it if you add the line for it. If you go along with it, write your line and then: " +
		"ACTION: PairedAnimWithPlayer PARAMS: {\"anim\": \"" + a.anim + "\"} (or another from its list that fits better). If you don't want it, leave the ACTION out and turn it down in your line."
}

// withMenuAsk: the user part of the prompt with that note at its end; not in a fight.
func withMenuAsk(data map[string]any, last string) string {
	if note, _ := data["MenuAsk"].(string); note != "" && data["Combat"] != true {
		last += "\n\n" + note
	}
	if note, _ := data["ActivityAsk"].(string); note != "" { // (2.5.8) a companion menu Activities request (companionactivities.go)
		last += "\n\n" + note
	}
	return last
}

var (
	askBadRe = regexp.MustCompile(`(?i)\b(push\w*|shov\w*|slap\w*|jerk\w*|yank\w*|flinch\w*|recoil\w*|stiffen\w*|turn\w* away|turn\w* (her|his|their) (head|face|cheek)|shak\w* (her|his|their) head|disgust\w*|grimac\w*|glar\w+|scowl\w*|frown\w*|back of (her|his|their) (hand|wrist|sleeve)|lips? (tight|pressed|thin|curl\w*)|(tight|pressed|thin)\w* lips?)\b`)
	askOffRe = regexp.MustCompile(`(?i)\b(not (here|now|today|like (this|that)|in front)|get off|back off|hands off|stop (it|that)|quit (it|that)|don'?t (you|do|touch|kiss)|the hell|the fuck|what are you doin\w*|i'?m (workin\w*|at work|on the clock|married|taken|with a customer))\b`)
)

// menuAskTaken: they answered it in words, with no ACTION: the animation, if by their own VIBE they liked it and nothing in the
// reply turns it down.
func menuAskTaken(said, reply string, vibe int) string {
	a := askedInMenu(said)
	beats := strings.Join(beatRe.FindAllString(reply, -1), " ")
	if a == nil || vibe < 1 || beatNoRe.MatchString(beats) || askBadRe.MatchString(beats) || askOffRe.MatchString(reply) || soundsLikeDecline(reply) {
		return ""
	}
	return a.anim
}
