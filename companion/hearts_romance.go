package main

// (2.2.66) Vice Hearts on ViceNet's own records. Before, it kept its own pairs, its own affection score, its own
// date detector and its own gift and text counters. Now:
//   - who is with whom is the bond (partner, spouse, ex; a casual lover is a bond in words), with a small Romance
//     on it for what a bond can't say: the stage, what was agreed (exclusive, open), secrets, dates, a live concern;
//   - how they feel is the relationship ViceNet already has (affinity, trust, familiarity) and its romantic interest;
//   - living together is a household, outings are hangouts, gifts are the gifts, memories are ViceNet's memories.
// What is Vice Hearts' own is only: attraction that flirting has moved (one direction, stored when it moved) and the
// romantic preferences someone set by hand. Everything else is worked out when it's needed, never for every pair.

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Romance: what two people have, apart from the bond's kind. On one side of the bond (the lower key).
type Romance struct {
	Stage       string    `json:"stage,omitempty"` // casual | dating | committed | engaged | separated (married: the spouse bond says it)
	Exclusive   bool      `json:"exclusive,omitempty"`
	Open        bool      `json:"open,omitempty"`     // agreed to see other people
	Secret      bool      `json:"secret,omitempty"`   // behind the back of someone one of them is exclusive with
	KnownBy     []string  `json:"known_by,omitempty"` // who knows a secret one
	StartedAt   time.Time `json:"started_at,omitzero"`
	StartedGame time.Time `json:"started_game,omitzero"`
	StageGame   time.Time `json:"stage_game,omitzero"`
	EngagedAt   time.Time `json:"engaged_at,omitzero"`
	MarriedAt   time.Time `json:"married_at,omitzero"`
	MarriedGame time.Time `json:"married_game,omitzero"`
	EndedAt     time.Time `json:"ended_at,omitzero"`
	Ended       string    `json:"ended,omitempty"`   // broke up | engagement called off | divorced | died
	Was         string    `json:"was,omitempty"`     // the stage it ended (or was separated) at
	Concern     string    `json:"concern,omitempty"` // what's between them now, in words
	ConcernOf   string    `json:"concern_of,omitempty"`
	ConcernAt   time.Time `json:"concern_at,omitzero"`
	Discussed   bool      `json:"discussed,omitempty"` // they've talked about it: not brought up again
	FedUpGame   time.Time `json:"fed_up_game,omitzero"`
	Settle      int       `json:"settle,omitempty"`
	HowMet      string    `json:"how_met,omitempty"`
	Together    string    `json:"together,omitempty"`
}

// romPair: a romance as it is now: the bond's kind and what's on it.
type romPair struct {
	A, B, Kind string
	Label      string
	R          Romance
}

var romKinds = map[string]int{"spouse": 4, "partner": 3, "other": 2, "ex": 1}

const romLover = "casual lover" // the label of a casual one (its bond kind is "other")

// Stage: where it stands: casual, dating, committed, engaged, married, separated, former.
func (p romPair) Stage() string {
	switch {
	case p.A == "": // nothing between them
		return ""
	case p.Kind == "ex" || p.R.Ended != "":
		return "former"
	case p.R.Stage == "separated":
		return "separated"
	case p.Kind == "spouse":
		return "married"
	case p.Kind == "other":
		return "casual"
	case p.R.Stage == "" || p.R.Stage == "casual":
		return "committed" // a partner on record from the dashboard or a mod
	}
	return p.R.Stage
}

func (p romPair) Active() bool { s := p.Stage(); return s != "" && s != "former" && s != "separated" }

func (p romPair) Other(me string) string {
	if p.A == me {
		return p.B
	}
	return p.A
}

func (p romPair) has(k string) bool { return p.A == k || p.B == k }

var romRank = map[string]int{"former": 0, "separated": 1, "casual": 2, "dating": 3, "committed": 4, "engaged": 5, "married": 6}

var romWords = map[string]string{"casual": "casual lovers", "dating": "dating", "committed": "a couple", "engaged": "engaged",
	"married": "married", "separated": "separated", "former": "exes"}

func romKey(a, b string) (string, string) {
	if b < a {
		a, b = b, a
	}
	return a, b
}

func isRomBond(b *Bond) bool {
	return b != nil && (b.Kind == "spouse" || b.Kind == "partner" || b.Kind == "ex" || (b.Kind == "other" && (b.Rom != nil || strings.Contains(b.Label, romLover))))
}

// romAllLocked: every romance on record (bondMu held).
func romAllLocked() map[string]romPair {
	bondLoadLocked()
	out := map[string]romPair{}
	for _, x := range bondData.Bonds {
		if !isRomBond(x) {
			continue
		}
		a, b := romKey(x.A, x.B)
		k := a + "|" + b
		p, ok := out[k]
		if !ok || romKinds[x.Kind] > romKinds[p.Kind] {
			r := p.R
			p = romPair{A: a, B: b, Kind: x.Kind, Label: x.Label, R: r}
		}
		if x.Rom != nil {
			p.R = *x.Rom
		}
		if p.R.StartedAt.IsZero() {
			p.R.StartedAt = x.Since
		}
		out[k] = p
	}
	return out
}

func romGet(a, b string) (romPair, bool) {
	bondMu.Lock()
	defer bondMu.Unlock()
	x, y := romKey(a, b)
	p, ok := romAllLocked()[x+"|"+y]
	return p, ok
}

// romList: the romances of one person ("" everyone's), the closest first.
func romList(key string) []romPair {
	bondMu.Lock()
	m := romAllLocked()
	bondMu.Unlock()
	var out []romPair
	for _, p := range m {
		if key == "" || p.has(key) {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if a, b := romRank[out[i].Stage()], romRank[out[j].Stage()]; a != b {
			return a > b
		}
		return out[i].A+out[i].B < out[j].A+out[j].B
	})
	return out
}

func romPartners(key string) []romPair {
	var out []romPair
	for _, p := range romList(key) {
		if p.Active() {
			out = append(out, p)
		}
	}
	return out
}

func romWith(a, b string) string { // the stage between two people, "" none
	if p, ok := romGet(a, b); ok {
		return p.Stage()
	}
	return ""
}

func romMale(key string) bool {
	if key == "player" {
		return playerMale()
	}
	n, _ := personaByKey(key)
	return n.Male
}

// romLabel: what `of` is to the other one.
func romLabel(p romPair, of string) string {
	m := romMale(of)
	w := func(man, woman string) string { return map[bool]string{true: man, false: woman}[m] }
	switch p.Stage() {
	case "casual":
		return romLover
	case "dating":
		return w("boyfriend", "girlfriend")
	case "committed":
		return w("boyfriend", "girlfriend")
	case "engaged":
		return w("fiancé", "fiancée")
	case "married":
		return w("husband", "wife")
	case "separated":
		return "separated " + map[bool]string{true: w("husband", "wife"), false: "partner"}[p.Kind == "spouse"]
	}
	if p.R.Ended == "died" {
		return "late " + map[bool]string{true: w("husband", "wife"), false: w("boyfriend", "girlfriend")}[p.Kind == "spouse" || p.R.Was == "married"]
	}
	switch p.R.Was {
	case "married":
		return w("ex-husband", "ex-wife")
	case "engaged":
		return w("ex-fiancé", "ex-fiancée")
	}
	return "ex"
}

// romPut: the bond and its romance written (both directions of the bond, the romance once). Affinity isn't touched.
func romPut(a, b string, f func(kind *string, r *Romance)) romPair {
	bondMu.Lock()
	defer bondMu.Unlock()
	x, y := romKey(a, b)
	p, ok := romAllLocked()[x+"|"+y]
	if !ok {
		p = romPair{A: x, B: y}
	}
	f(&p.Kind, &p.R)
	var keep []*Bond
	since := p.R.StartedAt
	if since.IsZero() {
		since = time.Now()
	}
	for _, q := range bondData.Bonds {
		if isRomBond(q) && ((q.A == x && q.B == y) || (q.A == y && q.B == x)) {
			continue
		}
		keep = append(keep, q)
	}
	r := p.R
	keep = append(keep, &Bond{A: x, B: y, Kind: p.Kind, Label: "your " + romLabel(p, y), By: "hearts", Since: since, Rom: &r},
		&Bond{A: y, B: x, Kind: p.Kind, Label: "your " + romLabel(p, x), By: "hearts", Since: since})
	bondData.Bonds = keep
	bondSaveLocked()
	return p
}

// ---------------------------------------------------------------- who can, who would

type romPrefs struct {
	Orientation string `json:"orientation"` // women | men | both | none
	Seeks       string `json:"seeks"`       // casual | committed | either
	Exclusivity string `json:"exclusivity"` // exclusive | open | either
	Initiates   bool   `json:"initiates"`
	Pace        string `json:"pace"` // slow | normal | fast
	By          string `json:"by"`   // assigned | bio | dashboard
}

var romBioSameRe = regexp.MustCompile(`(?i)\b(gay|lesbian|queer)\b`)
var romBioBothRe = regexp.MustCompile(`(?i)\b(bisexual|pansexual)\b`)

// romPrefsOf: someone's preferences: what was set by hand, else worked out once and for all from who they are (their
// own id and traits, what their bio says, who they're with): the same every time, so nothing has to be stored. Never
// from how they look.
func romPrefsOf(n NPC) romPrefs {
	hrtMu.Lock()
	hrtLoad()
	set, ok := hrt.Prefs[n.Key]
	hrtMu.Unlock()
	if ok {
		return set
	}
	t := traitsOf(n)
	h := hashStr("romance|" + firstNonEmpty(n.UUID, n.VNID, n.Key))
	p := romPrefs{Seeks: "either", Exclusivity: "either", Pace: "normal", By: "assigned"}
	opposite, same := "women", "men"
	if !n.Male {
		opposite, same = same, opposite
	}
	switch r := h % 100; {
	case r < 82:
		p.Orientation = opposite
	case r < 90:
		p.Orientation = same
	default:
		p.Orientation = "both"
	}
	if n.Bio != nil {
		txt := n.Bio.Summary + " " + n.Bio.Background
		switch {
		case romBioBothRe.MatchString(txt):
			p.Orientation, p.By = "both", "bio"
		case romBioSameRe.MatchString(txt):
			p.Orientation, p.By = same, "bio"
		}
	}
	switch v := t["romantic"] - t["sexual"] + int(h>>8%41) - 20; {
	case v > 35:
		p.Seeks = "committed"
	case v < -35:
		p.Seeks = "casual"
	}
	switch v := int(h >> 14 % 100); {
	case v < 55:
		p.Exclusivity = "exclusive"
	case v > 88 && t["romantic"] < 40:
		p.Exclusivity = "open"
	}
	p.Initiates = t["flirtatious"]+t["romantic"]+int(h>>20%60) > 40
	switch v := t["romantic"]/2 + t["sexual"]/3 + int(h>>5%50) - 25; {
	case v > 30:
		p.Pace = "fast"
	case v < -25:
		p.Pace = "slow"
	}
	return p
}

func romLikes(p romPrefs, male bool) bool {
	switch p.Orientation {
	case "both":
		return true
	case "men":
		return male
	case "women":
		return !male
	}
	return false
}

func romAdult(n NPC) bool {
	if n.Age > 0 && n.Age < 18 {
		return false
	}
	if a := ageOnDate(npcDOB(n), time.Now()); a >= 0 && a < 18 {
		return false
	}
	return ageOf(n) >= 18
}

var romFamily = map[string]bool{"parent": true, "child": true, "sibling": true, "family": true}

// romCan: two people could be together at all ("" = yes): grown, alive, not family. b may be the player.
func romCan(a, b string) error {
	if a == b || a == "" || b == "" {
		return errors.New("two different people")
	}
	for _, k := range []string{a, b} {
		if k == "player" {
			continue
		}
		n, ok := personaByKey(k)
		switch {
		case !ok || n.Key == "":
			return errors.New("no such person")
		case n.Deceased:
			return errors.New(n.Name + " is dead")
		case !romAdult(n):
			return errors.New(n.Name + " isn't an adult")
		}
	}
	if a != "player" && b != "player" && (romFamily[bondBetween(a, b)] || romFamily[bondBetween(b, a)]) {
		return errors.New("they're family")
	}
	return nil
}

// romFits: romCan, and each is someone the other could want.
func romFits(a, b string) error {
	if err := romCan(a, b); err != nil {
		return err
	}
	if p := pluginByID("hearts"); p != nil && !p.on("orientation") {
		return nil
	}
	if p, ok := romGet(a, b); ok && p.Stage() != "" {
		return nil // they already have been
	}
	for _, x := range [][2]string{{a, b}, {b, a}} {
		if x[0] == "player" {
			continue
		}
		n, _ := personaByKey(x[0])
		if !romLikes(romPrefsOf(n), romMale(x[1])) {
			return fmt.Errorf("%s isn't into %s", n.Name, map[bool]string{true: "men", false: "women"}[romMale(x[1])])
		}
	}
	return nil
}

// romInterest: how interested a is in b, 0..100: for the player ViceNet's own romantic interest; between others what
// flirting has made of it. 0 when nothing ever happened. Only a's side.
func romInterest(a, b string) float64 {
	if b == "player" {
		raMu.Lock()
		defer raMu.Unlock()
		raLoadLocked()
		if x := raData.Attrs[a]; x != nil {
			return x.Romantic
		}
		return 0
	}
	hrtMu.Lock()
	defer hrtMu.Unlock()
	hrtLoad()
	if v, ok := hrt.Desire[desireKey(a, b)]; ok {
		return v
	}
	return 0
}

func romInterested(a, b string) bool {
	v := romInterest(a, b)
	return (b == "player" && v >= 40) || (b != "player" && v >= 70)
}

func hrtClass(n NPC) int {
	switch wealthOf(n, 0) {
	case "none":
		return 0
	case "low":
		return 1
	case "high":
		return 3
	}
	return 2
}

func hrtTemper(n NPC) string {
	t := strings.ToLower(strings.Join(n.Traits, " "))
	switch {
	case strings.Contains(t, "flirty") || strings.Contains(t, "romantic"):
		return "romantic"
	case strings.Contains(t, "suspicious") || strings.Contains(t, "short-tempered") || strings.Contains(t, "jealous"):
		return "jealous"
	case strings.Contains(t, "boastful") || strings.Contains(t, "snob"):
		return "proud"
	case strings.Contains(t, "laid-back") || strings.Contains(t, "independent"):
		return "independent"
	}
	return "humble"
}

// romOdds: how willing someone is to take a step (casual | dating | committed | engaged | married | movein | back) with the
// player, 0..1, and why: from ViceNet's own numbers. It says how they lean: nothing happens by itself because of it.
func romOdds(n NPC, step string) (float64, []string) {
	if romFits(n.Key, "player") != nil {
		return 0, []string{"not your type of thing with them"}
	}
	r := getRelation(n.Key, "player")
	v := relView(n.Key)
	pf := romPrefsOf(n)
	o := map[string]float64{"casual": 0.3, "dating": 0.3, "committed": 0.2, "engaged": 0.05, "married": 0.5, "movein": 0.1, "back": 0.1}[step]
	var why []string
	say := func(d float64, s string) {
		o += d
		if s != "" && len(why) < 3 {
			why = append(why, s)
		}
	}
	say(v.Affinity/200, map[bool]string{true: "you like them", false: ""}[v.Affinity >= 25])
	say(v.Romantic/250, map[bool]string{true: "you're drawn to them", false: ""}[v.Romantic >= 40])
	if romRank[step] >= 4 || step == "movein" || step == "back" {
		say((v.Trust-40)/200, map[bool]string{true: "you trust them", false: "you're not sure you can trust them"}[v.Trust >= 40])
	}
	switch relationLevel(r) {
	case "confidant":
		say(0.25, "")
	case "close friend":
		say(0.15, "")
	case "friend":
		say(0.1, "")
	case "enemy":
		say(-0.5, "you can't stand them")
	case "stranger", "met once", "":
		say(-0.15, "you barely know them")
	}
	switch {
	case pf.Seeks == "casual" && romRank[step] >= 4:
		say(-0.25, "you're not after anything serious")
	case pf.Seeks == "committed" && step == "casual":
		say(-0.3, "you don't do casual")
	}
	if p, ok := romGet(n.Key, "player"); ok {
		if p.Active() && !p.R.StartedAt.IsZero() && time.Since(p.R.StartedAt) > 2*time.Hour {
			say(0.1, "")
		} else if step == "engaged" {
			say(-0.2, "it's too soon")
		}
		if p.R.Concern != "" && p.R.ConcernOf == n.Key && !p.R.Discussed {
			say(-0.25, p.R.Concern)
		}
	} else if step == "engaged" || step == "movein" {
		say(-0.4, "you're not together")
	}
	if pf.Pace == "slow" {
		say(-0.1, "you take things slowly")
	} else if pf.Pace == "fast" {
		say(0.08, "")
	}
	if step != "casual" && hrtTemper(n) == "independent" {
		say(-0.08, "")
	}
	for _, q := range romPartners(n.Key) {
		if !q.has("player") && q.R.Exclusive {
			say(-0.35, "you're with "+hrtName(q.Other(n.Key)))
		}
	}
	return math.Max(0.02, math.Min(0.97, o)), why
}

// ---------------------------------------------------------------- a stage begins, or it's over

// romSet: two people are now casual, dating, committed, engaged, married or separated: agreed between them (an action,
// a choice, the dashboard, a mod's confirmed event). Checked first; nothing advances by itself.
func romSet(a, b, stage, why string) (romPair, error) {
	if _, ok := romWords[stage]; !ok || stage == "former" {
		return romPair{}, fmt.Errorf("stage: casual, dating, committed, engaged, married or separated")
	}
	if err := romCan(a, b); err != nil {
		return romPair{}, err
	}
	old, had := romGet(a, b)
	was := ""
	if had {
		was = old.Stage()
	}
	if was == stage {
		return old, nil
	}
	if stage == "separated" && !(had && old.Active()) {
		return romPair{}, errors.New("they aren't together")
	}
	// behind someone's back: one of them has agreed to be exclusive with somebody else
	secret, known := false, []string(nil)
	if !had || !old.Active() {
		for _, who := range []string{a, b} {
			for _, q := range romPartners(who) {
				if !(q.has(a) && q.has(b)) && q.R.Exclusive {
					secret, known = true, []string{a, b}
				}
			}
		}
	}
	g, _ := gameNowT()
	now := time.Now()
	p := romPut(a, b, func(kind *string, r *Romance) {
		if !had || was == "former" {
			keep := *r
			*r = Romance{StartedAt: now, StartedGame: g, HowMet: keep.HowMet, Settle: 0}
			r.Secret, r.KnownBy = secret, known
		}
		if was != "separated" || stage == "separated" {
			r.StageGame = g
		}
		if stage == "separated" {
			r.Was = was
		} else {
			r.Was = ""
		}
		r.Stage = stage
		r.Ended, r.EndedAt = "", time.Time{}
		switch stage {
		case "casual":
			*kind = "other"
		case "married":
			*kind = "spouse"
			r.Stage, r.MarriedAt, r.MarriedGame, r.Secret = "", now, g, false
		case "engaged":
			*kind = "partner"
			r.EngagedAt, r.Secret = now, false
		case "separated":
			if *kind == "other" || *kind == "" {
				*kind = "partner"
			}
		default:
			*kind = "partner"
		}
	})
	romAnnounce(p, was, why)
	return p, nil
}

// romEnd: it's over (how: broke up, engagement called off, divorced, died). The bond stays, as an ex (or as the late
// husband or wife); so do the memories.
func romEnd(a, b, how string) (romPair, error) {
	old, had := romGet(a, b)
	if !had || old.Stage() == "former" {
		return old, errors.New("they aren't together")
	}
	was := old.Stage()
	if was == "separated" && old.R.Was != "" {
		was = old.R.Was
	}
	if how == "" {
		how = map[string]string{"married": "divorced", "engaged": "engagement called off"}[was]
		if how == "" {
			how = "broke up"
		}
	}
	p := romPut(a, b, func(kind *string, r *Romance) {
		if !(how == "died" && *kind == "spouse") {
			*kind = "ex"
		}
		r.Ended, r.EndedAt, r.Was = how, time.Now(), was
		r.Exclusive, r.Open, r.Secret, r.KnownBy = false, false, false, nil
		r.Concern, r.ConcernOf, r.Discussed, r.FedUpGame = "", "", false, time.Time{}
	})
	if how != "died" {
		romMoveOut(a, b)
		romAnnounce(p, was, how)
	}
	return p, nil
}

// romAnnounce: one memory each and one event, for a change that matters.
func romAnnounce(p romPair, was, why string) {
	st := p.Stage()
	words := romWords[st]
	if st == "former" {
		words = map[string]string{"divorced": "divorced", "engagement called off": "not engaged any more: it was called off", "died": "widowed"}[p.R.Ended]
		if words == "" {
			words = "not together any more"
		}
	}
	an, bn := hrtName(p.A), hrtName(p.B)
	text := fmt.Sprintf("%s and %s are now %s", an, bn, words)
	if p.R.Secret {
		text += " (secretly)"
	}
	hrtNote(text + map[bool]string{true: " (" + why + ")", false: ""}[why != ""])
	for _, who := range []string{p.A, p.B} {
		if who != "player" {
			addMemory(who, fmt.Sprintf("You and %s are now %s.", hrtName(p.Other(who)), words))
		}
	}
	if !p.R.Secret {
		go emitEvent("relationship_changed", map[string]any{"a": an, "b": bn, "status": st, "was": was, "romance": true, "remembered": true}, entOf(p.A), entOf(p.B), EmitOpts{Text: text, Importance: 4})
	}
}

// romConcern: something is between them, on one side (of). Kept until they talk about it.
func romConcern(a, b, of, what string) bool {
	p, ok := romGet(a, b)
	if !ok || !p.Active() {
		return false
	}
	romPut(a, b, func(_ *string, r *Romance) {
		r.Concern, r.ConcernOf, r.ConcernAt, r.Discussed = what, of, time.Now(), false
	})
	hrtNote(hrtName(of) + ": " + what)
	return true
}

// ---------------------------------------------------------------- an affair comes out

// romCaught: victim learns cheater is seeing other: only where the two had agreed to be exclusive. how: saw it | was
// told. Once per pair and day.
func romCaught(victim, cheater, other, how string) bool {
	q, ok := romGet(victim, cheater)
	if !ok || !q.Active() || !q.R.Exclusive || other == victim {
		return false
	}
	what := fmt.Sprintf("found out %s is seeing %s", hrtName(cheater), hrtName(other))
	if q.R.Concern == what && time.Since(q.R.ConcernAt) < 24*time.Hour {
		return false
	}
	romConcern(victim, cheater, victim, what)
	if p, ok := romGet(cheater, other); ok && p.R.Secret {
		romPut(cheater, other, func(_ *string, r *Romance) { r.Secret, r.KnownBy = false, nil })
	}
	text := fmt.Sprintf("%s has been cheating on %s with %s", hrtName(cheater), hrtName(victim), hrtName(other))
	switch {
	case victim == "player":
	case cheater == "player":
		applyRel(victim, "affair:"+other+":"+time.Now().Format("2006-01-02"), "betrayed", "penalty", "you cheated on them", nil, RewardCtx{})
	default:
		bumpRelation(victim, cheater, 0, -30, "cheated")
	}
	if victim != "player" {
		addMemory(victim, "You "+how+": "+text+".")
		if n, ok := personaByKey(victim); ok && n.ID != "" {
			trig := fmt.Sprintf("(You just found out (you %s) that %s has been seeing %s behind your back. React.)", how, hrtName(cheater), hrtName(other))
			go requestSpeak(P1Directed, "hearts-caught", trig, 0, func(ts *SpeechTurn) { npcRespondT(n.ID, relTargetID(cheater), trig, 2, ts) })
		}
	}
	if victim == "player" || cheater == "player" {
		go uiBig("BUSTED", text)
	}
	go emitEvent("affair_revealed", map[string]any{"cheater": hrtName(cheater), "with": hrtName(other), "partner": hrtName(victim), "how": how, "remembered": true}, entOf(cheater), entOf(victim), EmitOpts{Text: text, Importance: 5})
	return true
}

// romTell: what someone knows about a secret romance reaches whoever was wronged (a confession, or somebody who
// knows it tells). about "" = any secret the teller knows.
func romTell(about, teller, how string) int {
	n := 0
	for _, p := range romPartners("") {
		if !p.R.Secret || (about != "" && !p.has(about)) || (teller != "" && !hrtIn(p.R.KnownBy, teller)) {
			continue
		}
		for _, who := range []string{p.A, p.B} {
			for _, q := range romPartners(who) {
				if !(q.has(p.A) && q.has(p.B)) && q.R.Exclusive && romCaught(q.Other(who), who, p.Other(who), how) {
					n++
				}
			}
		}
	}
	return n
}

func hrtIn(l []string, k string) bool {
	for _, x := range l {
		if x == k {
			return true
		}
	}
	return false
}

func relTargetID(key string) string {
	if key == "player" {
		return "player"
	}
	if n, ok := personaByKey(key); ok && n.ID != "" {
		return n.ID
	}
	return "player"
}

// ---------------------------------------------------------------- what happened between people (the event bus)

var (
	romSeenMu sync.Mutex
	romSeen   = map[string]time.Time{} // an event or activity already taken into account
)

func romOnce(id string) bool {
	romSeenMu.Lock()
	defer romSeenMu.Unlock()
	if _, ok := romSeen[id]; ok {
		return false
	}
	if len(romSeen) > 500 {
		for k, t := range romSeen {
			if time.Since(t) > time.Hour {
				delete(romSeen, k)
			}
		}
	}
	romSeen[id] = time.Now()
	return true
}

var romActRe = regexp.MustCompile(`(?i)\b(kiss\w*|make ?out|making out|intimate|sex|romantic|love ?making)\b`)

func evStrs(e Event, keys ...string) []string {
	var out []string
	for _, k := range keys {
		switch v := e.Data[k].(type) {
		case string:
			if v != "" {
				out = append(out, v)
			}
		case []string:
			out = append(out, v...)
		case []any:
			for _, x := range v {
				switch y := x.(type) {
				case string:
					out = append(out, y)
				case map[string]any:
					if s, ok := y["id"].(string); ok {
						out = append(out, s)
					}
				}
			}
		}
	}
	return out
}

// romEventOf: a romantic moment that really happened, from the bus: who, its own id, and who saw it. A hug, holding
// hands, sitting together or talking is never one. Other mods' events count when they're over (or they say who saw it).
func romEventOf(e Event) (who []string, id string, saw []string, ok bool) {
	id = firstNonEmpty(append(evStrs(e, "sceneId", "activityId", "activity_id", "eventId"), fmt.Sprintf("ev%d", e.ID))...)
	who = append(evStrs(e, "participants", "participantIds"), e.Originator, e.Target)
	switch {
	case e.Type == "paired_anim":
		ok = romActRe.MatchString(e.Text + " " + strings.Join(evStrs(e, "animation", "clip", "what"), " "))
		saw = e.Witnesses
	case strings.HasPrefix(e.Type, "ostim."):
		switch e.Type {
		case "ostim.relationship.interaction_completed", "ostim.scene.ended":
			ok = true
		case "ostim.witness.interrupted_scene", "ostim.witness.reacted", "ostim.witness.detected":
			ok = true
			saw = append(evStrs(e, "witness", "actor"), e.Originator)
			who = evStrs(e, "participants", "participantIds")
			id += "|saw"
		}
	case e.Type == "ext_interaction" || e.Type == "mod_event" || e.Type == "activity_completed":
		what := strings.Join(evStrs(e, "activity", "activityType", "category", "tags", "interaction"), " ")
		phase := strings.Join(evStrs(e, "phase", "outcome", "status"), " ")
		ok = romActRe.MatchString(what) && (e.Type == "activity_completed" || strings.Contains(phase, "complet") || strings.Contains(phase, "confirm"))
		saw = append(evStrs(e, "witnesses", "witnessIds"), e.Witnesses...)
	}
	return who, id, saw, ok
}

// romObserve: every event passes here; almost all of them leave at the first line.
func romObserve(e Event) {
	if !pluginEnabled("hearts") {
		return
	}
	switch e.Type {
	case "item_handed":
		romGift(e)
		return
	case "relationship_confirmed": // another mod: both agreed to something
		romConfirmed(e)
		return
	}
	if e.Type != "paired_anim" && e.Type != "ext_interaction" && e.Type != "mod_event" && e.Type != "activity_completed" && !strings.HasPrefix(e.Type, "ostim.") {
		return
	}
	who, id, saw, ok := romEventOf(e)
	if !ok || !romOnce("moment|"+id) {
		return
	}
	var ks []string
	for _, w := range who {
		if k := relKey(w); k != "" && indexOf(ks, k) < 0 {
			ks = append(ks, k)
		}
	}
	if len(ks) < 2 {
		return
	}
	day := time.Now().Format("2006-01-02")
	if g, ok := gameNowT(); ok {
		day = g.Format("2006-01-02")
	}
	if indexOf(ks, "player") >= 0 { // their interest in the player: once a game day (affinity is what the moment's own system gave)
		for _, k := range ks {
			if k != "player" && romCan(k, "player") == nil {
				applyRel(k, "romantic-moment:"+k+":"+day, "romantic_moment", "romance", "a romantic moment together", nil, RewardCtx{Romantic: true})
			}
		}
	}
	if !pluginByID("hearts").on("affairs") {
		return
	}
	for _, w := range saw {
		wk := relKey(w)
		if wk == "" || indexOf(ks, wk) >= 0 {
			continue
		}
		for i, a := range ks {
			for j, b := range ks {
				if i == j {
					continue
				}
				if p, ok := romGet(a, b); ok && p.R.Secret && !hrtIn(p.R.KnownBy, wk) {
					romPut(a, b, func(_ *string, r *Romance) { r.KnownBy = append(r.KnownBy, wk) }) // they know now
				}
				romCaught(wk, a, b, "saw it")
			}
		}
	}
}

// romConfirmed: {"stage","participantIds","eventId"} from another mod: checked like anything else, applied once.
func romConfirmed(e Event) {
	who, _, _, _ := romEventOf(e)
	var ks []string
	for _, w := range who {
		if k := relKey(w); k != "" && indexOf(ks, k) < 0 {
			ks = append(ks, k)
		}
	}
	st, _ := e.Data["stage"].(string)
	id := firstNonEmpty(evStrs(e, "eventId", "activityId")...)
	if len(ks) != 2 || id == "" || !romOnce("confirmed|"+id) {
		return
	}
	var err error
	if st == "former" || st == "ended" {
		_, err = romEnd(ks[0], ks[1], "")
	} else {
		_, err = romSet(ks[0], ks[1], st, "reported by "+firstNonEmpty(e.Source, "a mod"))
	}
	if err != nil {
		docWrite("hearts", "a mod's relationship change wasn't applied: "+err.Error())
	}
}

var romGiftRe = regexp.MustCompile(`(?i)\b(flowers?|roses?|bouquet|jewel\w*|necklace|bracelet|earrings?|ring|perfume|chocolates?|teddy)\b`)

// romGift: a present that says something, really handed over (the gift itself is ViceNet's): their interest, if they
// have any for the player. An expensive one buys nothing more.
func romGift(e Event) {
	item, _ := e.Data["item"].(string)
	k := relKey(e.Target)
	if e.Originator != "player" || k == "" || !romGiftRe.MatchString(item) {
		return
	}
	if romWith(k, "player") == "" && !romInterested(k, "player") || romFits(k, "player") != nil {
		return
	}
	n, _ := personaByKey(k)
	kind := "romantic_gift"
	if traitsOf(n)["romantic"] < -30 {
		return // not that kind of person: it's a gift like any other
	}
	applyRel(k, "romantic-gift:"+k+":"+strings.ToLower(item)+":"+time.Now().Format("2006-01-02"), kind, "romance", "you gave them "+item, nil, RewardCtx{Romantic: true})
}

// romDeath: a partner died: the one left behind keeps the bond (their late husband), free to love again someday.
func romDeath(key string) {
	n, _ := personaByKey(key)
	for _, p := range romPartners(key) {
		o := p.Other(key)
		label := romLabel(p, key)
		_, _ = romEnd(key, o, "died")
		if o == "player" {
			continue
		}
		if getRelation(o, key).Familiarity < 0.3 { // ViceNet's own death memory goes to those who knew them by the numbers
			addMemory(o, fmt.Sprintf("%s, your %s, died.", n.Name, label))
			rememberDeath(o, n.Name, firstNonEmpty(strings.TrimPrefix(n.DiedHow, "was "), "died"))
		}
	}
}

// romRevived: they didn't die after all (Adrenaline): it's as it was.
func romRevived(key string) {
	for _, p := range romList(key) {
		if p.R.Ended != "died" {
			continue
		}
		romPut(p.A, p.B, func(kind *string, r *Romance) {
			r.Ended, r.EndedAt = "", time.Time{}
			switch r.Was {
			case "married":
				*kind, r.Stage = "spouse", ""
			case "casual":
				*kind, r.Stage = "other", "casual"
			default:
				*kind, r.Stage = "partner", r.Was
			}
			r.Was = ""
		})
	}
}

// ---------------------------------------------------------------- living together (ViceNet's households)

// romMoveIn: they live together from now on: at their place, or at a home the World Registry says is the player's.
// Nobody comes to own anything by it.
func romMoveIn(n NPC, where string) (string, error) {
	p, ok := romGet(n.Key, "player")
	if !ok || !p.Active() || p.Stage() == "casual" {
		return "", errors.New("you're not together")
	}
	home := homeOf(n)
	if strings.Contains(strings.ToLower(where), "player") || strings.Contains(strings.ToLower(where), "yours") {
		if home = playerResidence(); home == nil {
			return "", errors.New(playerName() + " has no home on record (World Registry: a residence they own)")
		}
	}
	if home == nil {
		return "", errors.New(n.Name + " has no home on record")
	}
	h := setHousehold("", n.Name+" and "+playerName(), "couple", "hearts", []string{n.Key, "player"}, home)
	return h.Home.Text, nil
}

func playerResidence() *Address {
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	for _, id := range wrSortedPropIDsLocked() {
		var p WRProperty
		if effectiveLocked("property", id, &p) && p.OwnerID == "player" && p.Type == "residence" {
			return &Address{Text: strings.TrimSuffix(p.Name+", "+p.District, ", "), Building: p.Name, X: p.X, Y: p.Y}
		}
	}
	return nil
}

// romMoveOut: a couple that lived together doesn't: each back to the home they had.
func romMoveOut(a, b string) {
	h := householdOf(a)
	if h == nil || indexOf(h.Members, b) < 0 || h.Kind != "couple" {
		return
	}
	leaver := b
	if b == "player" || (h.Home != nil && a != "player" && !romHomeIsOf(a, h.Home)) {
		leaver = a
	}
	if a == "player" {
		leaver = b
	}
	bondMu.Lock()
	bondLoadLocked()
	for _, x := range bondData.Households {
		if x.ID == h.ID {
			var keep []string
			for _, m := range x.Members {
				if m != leaver && m != "player" {
					keep = append(keep, m)
				}
			}
			x.Members = keep
		}
	}
	bondSaveLocked()
	bondMu.Unlock()
	if leaver != "player" {
		_, _ = resetHome(leaver)
	}
}

func romHomeIsOf(key string, home *Address) bool {
	n, _ := personaByKey(key)
	return n.HomeOrig == nil || n.HomeOrig.Text == home.Text
}

// ---------------------------------------------------------------- from the old Vice Hearts (once per save chain)

type hrtOldPair struct {
	A, B       string
	Status     string    `json:"status"`
	Open       bool      `json:"open"`
	Secret     bool      `json:"secret"`
	KnownBy    []string  `json:"known_by"`
	Affection  float64   `json:"affection"`
	Since      time.Time `json:"since"`
	SinceGame  time.Time `json:"since_game"`
	Settle     int       `json:"settle"`
	HowMet     string    `json:"how_met"`
	Together   string    `json:"together"`
	LastTouch_ time.Time `json:"last_touch"`
}

const romVersion = 1

// romMigrate: the old pairs into the bonds. A romantic bond that's there already is the truth: only what it doesn't
// say is added. The files are copied first; the old one is renamed, never deleted. Runs once (the version).
func romMigrate(old string) (moved, conflicts int, err error) {
	b, err := os.ReadFile(old)
	if err != nil {
		return 0, 0, err
	}
	var st struct {
		Pairs  map[string]*hrtOldPair `json:"pairs"`
		Desire map[string]float64     `json:"desire"`
		Log    []string               `json:"log"`
	}
	if err = json.Unmarshal(b, &st); err != nil {
		return 0, 0, err
	}
	dir := filepath.Join(chainDir(), "before_vicehearts_2.2.66")
	if err = os.MkdirAll(dir, 0o755); err != nil {
		return 0, 0, err
	}
	for _, f := range []string{old, bondPath(), raFile(), relFile()} {
		if c, e := os.ReadFile(f); e == nil {
			if e = os.WriteFile(filepath.Join(dir, filepath.Base(f)), c, 0o644); e != nil {
				return 0, 0, e
			}
		}
	}
	for k, v := range st.Desire { // what flirting made of it; the starting values are worked out again
		a, bb, _ := strings.Cut(k, "|")
		if math.Abs(v-desireBase(a, bb)) >= 1 {
			hrt.Desire[k] = v
		}
	}
	hrt.Log = st.Log
	ended := map[string]string{"ex_lover": "broke up", "ex": "broke up", "jilted": "engagement called off", "divorced": "divorced"}
	was := map[string]string{"ex_lover": "casual", "ex": "committed", "jilted": "engaged", "divorced": "married"}
	kinds := map[string]string{"hookup": "other", "dating": "partner", "engaged": "partner", "married": "spouse"}
	stages := map[string]string{"hookup": "casual", "dating": "committed", "engaged": "engaged"} // the old "dating" was going steady
	keys := make([]string, 0, len(st.Pairs))
	for k := range st.Pairs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		o := st.Pairs[k]
		if o == nil || o.A == "" || o.B == "" || (kinds[o.Status] == "" && ended[o.Status] == "") {
			continue
		}
		cur, has := romGet(o.A, o.B)
		if has && kinds[o.Status] != "" && cur.Kind != kinds[o.Status] && !(cur.Kind == "other" && cur.R.Stage == "") {
			conflicts++
			hrtLogLine(fmt.Sprintf("kept the bond on record for %s and %s (%s); the old Vice Hearts said %s", hrtName(o.A), hrtName(o.B), cur.Kind, o.Status))
		}
		if has && ended[o.Status] != "" && cur.Active() {
			conflicts++
			continue // together on record: not split up by old data
		}
		romPut(o.A, o.B, func(kind *string, r *Romance) {
			if !has {
				*kind = kinds[o.Status]
				if *kind == "" {
					*kind = "ex"
				}
			}
			r.StartedAt, r.StartedGame, r.StageGame = o.Since, o.SinceGame, o.SinceGame
			r.HowMet, r.Together, r.Settle = firstNonEmpty(r.HowMet, o.HowMet), firstNonEmpty(r.Together, o.Together), o.Settle
			if w := ended[o.Status]; w != "" {
				r.Ended, r.Was, r.EndedAt = w, was[o.Status], o.LastTouch_
				return
			}
			if r.Stage == "" && *kind != "spouse" {
				r.Stage = stages[o.Status]
			}
			r.Open, r.Secret, r.KnownBy = o.Open, o.Secret, o.KnownBy
			r.Exclusive = !o.Open && !o.Secret && o.Status != "hookup" // what the old rules held them to
			if o.Status == "engaged" {
				r.EngagedAt = o.Since
			}
			if o.Status == "married" {
				r.MarriedAt, r.MarriedGame = o.Since, o.SinceGame
			}
		})
		// the old affection only where ViceNet has nothing of its own on the two
		if r := getRelation(o.A, o.B); r.Interactions == 0 && r.Familiarity == 0 && kinds[o.Status] != "" {
			bumpRelation(o.A, o.B, 12, math.Round((o.Affection-35)*1.2), "together")
		}
		if n := map[bool]string{true: o.B, false: o.A}[o.A == "player"]; (o.A == "player" || o.B == "player") && kinds[o.Status] != "" {
			raMu.Lock()
			raLoadLocked()
			if a := raAttrsLocked(n); a.Romantic < o.Affection*0.8 {
				a.Romantic = o.Affection * 0.8
				raSaveLocked()
			}
			raMu.Unlock()
		}
		moved++
	}
	return moved, conflicts, nil
}
