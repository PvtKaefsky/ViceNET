package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"time"
)

// (2.1.75) People change their clothes when they feel like it: when what they have on doesn't suit where they
// are or what they're doing. When the place changes (somewhere new for 20 s, inside or out, rain starting or
// stopping, night falling), one quick check looks at the companions near the player, and the people they're
// talking with, and what each has on. Most of the time nobody changes. When someone would, they say so in a
// line, in their own voice, and change: the game's own pieces, the same way as WearClothes and TakeOffClothes.
// The place rules (beach → swimwear) go first: someone a rule dressed is left alone. People can also change
// in conversation, asked or on their own (ChangeOutfitItem, WearClothes, TakeOffClothes).

var (
	ojPlace   string
	ojSince   time.Time
	ojDone    string
	ojLast    time.Time
	ojChanged = map[string]time.Time{} // person key -> when they last changed by themselves
)

// ojPlaceKey: where the player is, in the terms that matter for clothes.
func ojPlaceKey(s *Snapshot) string {
	k := describeLocation(s.Player.X, s.Player.Y, s.Player.Interior)
	if l := nearestPlaces(s.Player.X, s.Player.Y, 1, nil); len(l) > 0 && dist2(l[0].X, l[0].Y, s.Player.X, s.Player.Y) < 90*90 {
		k += "|" + l[0].Name
	}
	if s.Player.Interior != 0 {
		k += "|inside"
	}
	if _, raining := weatherNow(s); raining {
		k += "|rain"
	}
	if t, ok := gameNowT(); ok && (t.Hour() >= 21 || t.Hour() < 5) {
		k += "|night"
	}
	return k
}

// outfitJudgeTick: every 10 s from runOutfits.
func outfitJudgeTick(s *Snapshot, c Config) {
	if s.Player.Veh || s.Player.Combat || s.Player.Wanted > 0 || realFightRecent() {
		return
	}
	k := ojPlaceKey(s)
	if k != ojPlace {
		ojPlace, ojSince = k, time.Now()
		return
	}
	gap := time.Duration(c.OutfitJudgeGapMin * float64(time.Minute))
	if k == ojDone || time.Since(ojSince) < 20*time.Second || time.Since(ojLast) < gap {
		return
	}
	if speechBusy() || storyTalking() {
		return
	}
	ojDone, ojLast = k, time.Now()
	people := ojPeople(s)
	if len(people) == 0 {
		return
	}
	go outfitJudge(s, people, c)
}

// ojPeople: companions near the player on foot, and people they're talking with close by (up to 4).
func ojPeople(s *Snapshot) []Ped {
	var out []Ped
	envMu.Lock()
	dressed := map[string]bool{}
	for k, r := range envOn {
		if r != "" {
			dressed[k] = true
		}
	}
	envMu.Unlock()
	add := func(p Ped) {
		if len(out) >= 4 || p.Veh || p.Dead || p.Combat || statusTagOf(p.ID) != "" {
			return
		}
		n := npcSnapshot(p.ID)
		if n.Key == "" || dressed[n.Key] || time.Since(ojChanged[n.Key]) < 15*time.Minute || !hasWornList(p.ID) && wearingOf(p.ID) == "" {
			return
		}
		out = append(out, p)
	}
	for _, p := range companionPeds(s, 25) {
		add(p)
	}
	if C().OutfitJudgeOthers {
		for _, p := range s.Peds {
			if p.Human && !p.Follower && !p.Guard && p.PC == 0 && s.distToPlayer(p) <= 8 && hasPackage(pkgActor(p.ID), TalkPackage) {
				add(p)
			}
		}
	}
	return out
}

func outfitJudge(s *Snapshot, people []Ped, c Config) {
	var lines []string
	byName := map[string]Ped{}
	for _, p := range people {
		n := npcSnapshot(p.ID)
		w := wearingOf(p.ID)
		if w == "" {
			continue
		}
		byName[strings.ToLower(n.Name)] = p
		lines = append(lines, fmt.Sprintf("- %s (%s): %s\n  Wearing: %s\n  Doing: %s", n.Name, map[bool]string{true: "man", false: "woman"}[p.Male], truncate(describePersona(n), 220), w, pedState(p)))
	}
	if len(lines) == 0 {
		return
	}
	prompt := fmt.Sprintf(`%s

## Where and when
%s
Where: %s

## People here with %s
%s

## Recent conversation
%s

Does what any of them has on clearly not suit where they are or what they're doing, enough that THIS person (going by who they are) would change something right now? A suit at the beach, a bikini in a restaurant or a police station, a heavy coat in the heat, flip-flops for a club, gym clothes at a fancy bar. Clothes that are a bit off are fine: most people don't change, and someone who doesn't care about clothes never does. Answer only for real mismatches, at most one person.
Reply with JSON only: {"name": "exact name, or none", "wear": "the piece(s) they put on, described plainly and comma-separated (e.g. black dress, heels), or empty", "off": "what comes off: top, outerwear, bottom, shoes, hat, glasses, the outfit, or a piece's name; or empty", "why": "a few words: why it doesn't fit"}`,
		renderPrompt("setting", nil), worldContext(s), describeLocation(s.Player.X, s.Player.Y, s.Player.Interior), playerName(), strings.Join(lines, "\n"),
		dialogueText(heardAround(s.Player.X, s.Player.Y, s.Player.Z, 6, 5*time.Minute)))
	out, err := chatMin("meta", []Msg{{Role: "user", Content: prompt}}, "Outfit check", 300)
	if err != nil {
		return
	}
	var r struct{ Name, Wear, Off, Why string }
	_ = json.Unmarshal([]byte(jsonObjRe.FindString(out)), &r)
	p, ok := byName[strings.ToLower(strings.TrimSpace(r.Name))]
	if !ok || strings.TrimSpace(r.Wear) == "" && strings.TrimSpace(r.Off) == "" {
		return
	}
	if rand.Float64() >= c.OutfitJudgeChance {
		return
	}
	n := npcSnapshot(p.ID)
	ojChanged[n.Key] = time.Now()
	what := strings.TrimSpace(r.Wear)
	if what == "" {
		what = "fewer clothes (" + strings.TrimSpace(r.Off) + " off)"
	}
	docWrite("outfits", fmt.Sprintf("%s wants to change: %s (%s)", n.Name, what, strings.TrimSpace(r.Why)))
	young := youthRefused(p.ID) != ""
	if young {
		if err := changeOutfitItem(p.ID, r.Wear, r.Off); err != nil {
			docWrite("outfits", n.Name+": couldn't change: "+err.Error())
			return
		}
	}
	if c.OutfitJudgeSay {
		trig := fmt.Sprintf("(What you've got on doesn't suit this (%s), so you're changing: %s. Say so in one short, natural line, in your own words, to %s. No ACTION line: you're already doing it.)", strings.TrimSpace(r.Why), what, playerName())
		id := p.ID
		requestSpeak(P3Reaction, "outfit-self", trig, 0, func(t *SpeechTurn) { npcRespondT(id, "player", trig, 0, t) })
		time.Sleep(2500 * time.Millisecond)
	}
	if young {
		return
	}
	if err := changeOutfitItem(p.ID, r.Wear, r.Off); err != nil {
		docWrite("outfits", n.Name+": couldn't change: "+err.Error())
	}
}

// changeOutfitItem: off first (when asked), then the new pieces on (a piece of the same kind is swapped).
func changeOutfitItem(pid, wear, off string) error {
	if err := youthStyle(pid, wear); err != nil {
		return err
	}
	var errs []error
	if off = strings.TrimSpace(off); off != "" {
		if _, err := takeOff(pid, off); errors.Is(err, errYouthClothes) && strings.TrimSpace(wear) != "" {
			docWrite("outfits", npcName(pid)+": "+off+" not taken off first: "+err.Error())
		} else if err != nil {
			errs = append(errs, err)
		}
		if strings.TrimSpace(wear) != "" {
			time.Sleep(800 * time.Millisecond)
		}
	}
	if wear = strings.TrimSpace(wear); wear != "" {
		if _, err := wearDescribed(pid, strings.Split(wear, ",")); err != nil {
			errs = append(errs, err)
		}
	}
	return firstErr(errs...)
}
