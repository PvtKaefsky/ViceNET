package main

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Emotes: the NPC's reply may end with "EMOTE: <one word>". ViceNet searches the game's 1,424 scenario
// names for that word (synonyms, group names, gender), and the Meta LLM picks the best of the top matches
// for what was said (or the top match is used). Every search is logged (dashboard Emotes page, session log).

type EmoteHit struct {
	Hash  string `json:"hash"`
	Name  string `json:"name"`
	Group string `json:"group"`
	Score int    `json:"score"`
}

type EmoteSearch struct {
	ID         int64      `json:"id"`
	Time       time.Time  `json:"time"`
	Who        string     `json:"who"`
	Line       string     `json:"line"`
	Query      string     `json:"query"`
	Candidates []EmoteHit `json:"candidates"`
	Chosen     *EmoteHit  `json:"chosen"`
	Method     string     `json:"method"` // name match, meta LLM, none
	MS         int64      `json:"ms"`
	Note       string     `json:"note,omitempty"`
	Started bool `json:"started"`
}

var (
	emoteMu  sync.Mutex
	emoteLog []EmoteSearch
	emoteID  int64
)

// Synonyms: what a model might write -> words in the scenario names.
var emoteSyn = map[string][]string{
	"dance": {"dance", "twerk", "hiphop", "techno", "latin", "rock"}, "party": {"dance", "cheer", "drink"},
	"celebrate": {"cheer", "dance"}, "cheer": {"cheer"}, "happy": {"cheer", "dance"}, "excited": {"cheer"},
	"smoke": {"smoke", "cigarette", "cigar", "joint", "vape"}, "drink": {"drink", "beer", "coffee", "bottle", "cup"},
	"eat": {"eat", "food", "sandwich", "burger", "hotdog"}, "phone": {"phone", "text", "call", "selfie"},
	"text": {"phone", "text"}, "call": {"phone", "call"}, "selfie": {"selfie", "camera", "photo"}, "photo": {"camera", "photo", "selfie"},
	"sit": {"sit", "seat", "bench", "chair"}, "lean": {"lean"}, "lie": {"lying", "lie", "sunbathe"}, "relax": {"sunbathe", "lean", "sit", "lounge"},
	"sunbathe": {"sunbathe", "sun", "lotion"}, "tired": {"exhausted", "tired"}, "exhausted": {"exhausted"},
	"workout": {"workout", "dumbbell", "pushup", "situp", "yoga", "stretch", "jog"}, "exercise": {"workout", "dumbbell", "pushup", "yoga", "stretch"},
	"yoga": {"yoga"}, "stretch": {"stretch"}, "pushups": {"pushup"}, "flex": {"flex", "muscle", "dumbbell"},
	"cry": {"cry", "sad"}, "sad": {"cry", "sad", "upset"}, "scared": {"cower", "scared"}, "afraid": {"cower"}, "cower": {"cower"},
	"pray": {"pray"}, "kneel": {"kneel"}, "squat": {"squat", "crouch"}, "crouch": {"crouch", "squat"},
	"wait": {"generic", "arms crossed", "stand"}, "arms": {"arms crossed"}, "crossed": {"arms crossed"}, "impatient": {"impatient", "arms crossed"},
	"bored": {"generic", "lean", "impatient"}, "think": {"think", "generic"}, "browse": {"browse"}, "shop": {"browse"},
	"flirt": {"flirty", "flirt"}, "flirty": {"flirty"}, "sexy": {"sexy", "flirty"}, "gang": {"gang"}, "tough": {"gang", "arms crossed"},
	"guard": {"guard", "arms crossed"}, "map": {"map"}, "binoculars": {"binoculars"}, "fish": {"fishing"}, "clean": {"clean", "sweep", "mop"},
	"work": {"clean", "hammer", "clipboard", "sweep"}, "music": {"guitar", "dance", "drum"}, "guitar": {"guitar"}, "play": {"guitar", "basketball"},
	"basketball": {"basketball"}, "money": {"count", "cash", "money"}, "laugh": {"laugh", "cheer"}, "angry": {"impatient", "arms crossed"},
	"drunk": {"drunk", "drink"}, "beer": {"beer", "drink"}, "coffee": {"coffee"}, "umbrella": {"umbrella"}, "sweep": {"sweep"},
}

// Groups never offered: the protagonists' own animations, vehicles, swimming and animals.
var emoteSkipGroups = map[int]bool{9: true, 10: true, 15: true, 16: true, 17: true}

var wordRe = regexp.MustCompile(`[a-z]+`)

func searchEmotes(query string, male bool, limit int) []EmoteHit {
	q := strings.ToLower(strings.TrimSpace(query))
	words := wordRe.FindAllString(q, -1)
	if len(words) == 0 {
		return nil
	}
	terms := map[string]int{}
	for _, w := range words {
		terms[w] = 10
		for _, s := range emoteSyn[w] {
			if terms[s] < 7 {
				terms[s] = 7
			}
		}
		if strings.HasSuffix(w, "ing") && len(w) > 5 {
			terms[strings.TrimSuffix(w, "ing")] = 9
		}
	}
	var hits []EmoteHit
	for _, e := range emoteRows {
		if emoteSkipGroups[e.Group] {
			continue
		}
		label, wrong := emoteLabel(e)
		if wrong {
			continue // marked wrong (by hand or by the vision check): never played
		}
		name := strings.ToLower(label)
		// Names end in "(Male)", "(Female)" or "(Female, Male)".
		onlyFemale, onlyMale := strings.Contains(name, "(female)"), strings.Contains(name, "(male)")
		if (male && onlyFemale) || (!male && onlyMale) {
			continue
		}
		group := strings.ToLower(emoteGroups[e.Group])
		nameWords := wordRe.FindAllString(name, -1)
		score, bestTerm := 0, 0
		for t, w := range terms {
			best := 0
			if strings.Contains(t, " ") {
				if strings.Contains(name, t) {
					best = w + 2
				}
			}
			for _, nw := range nameWords {
				switch {
				case nw == t:
					best = max(best, w+3)
				case strings.HasPrefix(nw, t) && len(t) >= 3:
					best = max(best, w)
				case strings.Contains(nw, t) && len(t) >= 4:
					best = max(best, w-3)
				}
			}
			if strings.Contains(group, t) {
				best = max(best, w-1)
			}
			score += best
			bestTerm = max(bestTerm, best)
		}
		if score == 0 {
			continue
		}
		// The best matching word counts fully, extra matches only a little (no piling up).
		score = bestTerm*4 + (score - bestTerm)
		// Played in place, so emotes that need furniture (a bar, railing, bench, wall...) only when asked for.
		if !wantsFurniture(words) && needsFurniture(name) {
			score -= 30
		}
		if strings.HasPrefix(name, "stand") || e.Group == 0 {
			score += 4
		}
		if strings.Contains(name, "#") {
			score-- // numbered variants: keep the first ones first
		}
		// a phone emote the game itself showed ambient peds using while on their phone beats a name guess
		phoneQ := terms["phone"] > 0 || terms["cellphone"] > 0 || terms["text"] > 0 || terms["call"] > 0
		phoneName := strings.Contains(name, "phone") || strings.Contains(name, "text") || strings.Contains(name, "call") || strings.Contains(name, "selfie")
		if phoneQ {
			// (1.23) a phone emote is one that IS a phone emote (by its name or the Phone & Camera group), not a
			// plain "Stand Idle" the game happened to use while someone was on the phone
			switch {
			case phoneName || emoteGroups[e.Group] == "Phone & Camera":
				score += 25
				if isPhoneScenario(e.Hash) {
					score += 5
				}
			default:
				score -= 20
			}
		}
		hits = append(hits, EmoteHit{Hash: fmt.Sprintf("0x%08X", e.Hash), Name: label, Group: emoteGroups[e.Group], Score: score})
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

// playEmote: search, pick, play, log. dur is how long the NPC keeps it up.
func playEmote(npcID, who, line, query string, male bool, dur time.Duration) bool {
	// (2.0.72) no scenario in a fight: "crouch" mid-shootout picked a squat-rack workout and held a companion there
	if combatActive(npcID) {
		docWrite("emote", who+": no emote in a fight ("+query+")")
		return false
	}
	if s := currentWorld(); s != nil {
		if p, ok := s.ped(npcID); ok && (p.Combat || p.Shoot || p.Flee) {
			docWrite("emote", who+": no emote in a fight ("+query+")")
			return false
		}
		if s.Player.Shooting || s.Player.Wanted > 0 && s.Player.Speed > 3 {
			docWrite("emote", who+": no emote while you're shooting or on the run ("+query+")")
			return false
		}
	}
	t0 := time.Now()
	rec := EmoteSearch{Time: t0, Who: who, Line: line, Query: query}
	rec.Candidates = searchEmotes(query, male, 20)
	switch {
	case len(rec.Candidates) == 0:
		rec.Method = "none"
		rec.Note = "no emote name matches"
	case len(rec.Candidates) == 1 || !C().EmoteMetaPick || !roleUsable("meta"):
		rec.Chosen = &rec.Candidates[0]
		rec.Method = "name match"
	default:
		var list strings.Builder
		for i, h := range rec.Candidates {
			fmt.Fprintf(&list, "%d. [%s] %s\n", i+1, h.Group, h.Name)
		}
		posture := ""
		if w := currentWorld(); w != nil {
			if p, ok := w.ped(npcID); ok {
				posture = selfNow(p)
			}
		}
		out, err := chat("meta", []Msg{{Role: "user", Content: renderPrompt("emote_pick.tmpl", map[string]any{
			"Name": who, "Line": line, "Query": query, "List": strings.TrimSpace(list.String()), "Count": len(rec.Candidates), "Posture": posture,
		})}}, who)
		pick := 1
		if err == nil {
			if m := regexp.MustCompile(`\d+`).FindString(out); m != "" {
				if v, _ := strconv.Atoi(m); v >= 1 && v <= len(rec.Candidates) {
					pick = v
				}
			}
			rec.Method = "meta LLM"
		} else {
			rec.Method = "name match (meta LLM failed)"
		}
		rec.Chosen = &rec.Candidates[pick-1]
	}
	rec.MS = time.Since(t0).Milliseconds()
	emoteMu.Lock()
	emoteID++
	rec.ID = emoteID
	emoteMu.Unlock()
	chosen := "nothing"
	started := false
	if rec.Chosen != nil {
		chosen = rec.Chosen.Name + " " + rec.Chosen.Hash
		ms := dur.Milliseconds()
		minMS, maxMS := int64(6000), int64(20000)
		if line == "" { minMS, maxMS = 5000, 60000 }
		if ms < minMS { ms = minMS }
		if ms > maxMS { ms = maxMS }
		if needsFurniture(strings.ToLower(rec.Chosen.Name)) {
			// (2.0.54) a lean / sit / bar emote needs the wall or seat it's made for: played in place it doesn't
			// start at all. The nearest real spot for it (6 m); none there: a standing emote instead
			started = furnitureEmote(npcID, rec, ms)
		} else {
			started = executeNPCActivity(npcID, rec.Chosen.Hash, "", ms)
			if started { go verifyEmote(npcID, rec.Chosen.Hash, rec.Chosen.Name) }
		}
	}
	rec.Started = started
	if rec.Chosen != nil && !started { rec.Note = "native activity did not start" }
	emoteMu.Lock()
	emoteLog = append(emoteLog,rec)
	if len(emoteLog) > 500 { emoteLog = emoteLog[len(emoteLog)-500:] }
	emoteMu.Unlock()
	docWrite("emote", fmt.Sprintf("%s searched %q -> %s (%s, %d candidates, %d ms)", who, query, chosen, rec.Method, len(rec.Candidates), rec.MS))
	broadcast("emote", rec)
	publish("emote", who, fmt.Sprintf("emote %q → %s (started: %t)", query, chosen, started), map[string]any{"search": true}) // (2.5.14) tagged EMOTE SEARCH on the Live Feed
	return started
}

func emoteSearches() []EmoteSearch {
	emoteMu.Lock()
	defer emoteMu.Unlock()
	out := make([]EmoteSearch, len(emoteLog))
	copy(out, emoteLog)
	return out
}

var emoteLineRe = regexp.MustCompile(`(?mi)^\s*[*_` + "`" + `]*EMOTE[*_` + "`" + `]*:[*_` + "`" + `]*\s*` + "`?" + `([A-Za-z][A-Za-z\- ]{0,30}?)` + "`?" + `[*_.` + "`" + `]*\s*$`)

// splitEmote takes an "EMOTE: word" line out of a reply.
func splitEmote(reply string) (string, string) {
	m := emoteLineRe.FindStringSubmatchIndex(reply)
	if m == nil {
		return reply, ""
	}
	q := strings.ToLower(strings.TrimSpace(reply[m[2]:m[3]]))
	if f := strings.Fields(q); len(f) > 0 {
		q = f[0] // one word
	}
	return reply[:m[0]] + reply[m[1]:], q
}

var furnitureWords = []string{"lean", "sit", "lying", "lie", "item", "curb", "chair", "table", "bench", "steps", "railing", "bar ", "wall",
	"counter", "booth", "sofa", "bed", "desk", "officechair", "stool", "car", "bike", "pool"}

func needsFurniture(name string) bool {
	if strings.HasPrefix(name, "yasmani") {
		return true
	}
	for _, w := range furnitureWords {
		if strings.HasPrefix(name, w) || strings.Contains(name, " "+w) {
			return true
		}
	}
	return false
}

func wantsFurniture(words []string) bool {
	for _, w := range words {
		switch w {
		case "sit", "sitting", "lean", "leaning", "lie", "lying", "relax", "sunbathe", "bench", "chair", "bar", "wall", "rest":
			return true
		}
	}
	return false
}

// furnitureEmote (2.0.54): the nearest wall / seat / bar spot the game has within 6 m; if they aren't using one
// 2.5 s later, the best standing emote of the same search is played in place instead.
func furnitureEmote(npcID string, rec EmoteSearch, ms int64) bool {
	w := currentWorld()
	if w == nil { return false }
	p, ok := w.ped(npcID)
	if !ok { return false }
	if executeNPCActivity(npcID, rec.Chosen.Hash, fmt.Sprintf("%.1f,%.1f,%.1f", p.X, p.Y, p.Z), ms) { return true }
	// Do not substitute an unrelated animation for a furniture-dependent request.
	docWrite("emote", npcName(npcID)+": no matching scenario point started for "+rec.Chosen.Name)
	return false
}

func activityScenarioMatches(want uint64, actual int64) bool {
	if actual == 0 { return false }
	if want != 0 { return uint32(actual) == uint32(want) }
	return wantsFurniture(wordRe.FindAllString(strings.ToLower(scenarioName(actual)), -1))
}

// One activity start per live entity. The existing snapshots acknowledge the
// actual scenario instead of treating a command dispatch as execution.
var activityStarts sync.Map

func executeNPCActivity(id, hash, coords string, ms int64) bool {
	value, err := strconv.ParseUint(hash, 0, 32)
	if (hash != "" && (err != nil || value == 0)) || (hash == "" && coords == "") || ms <= 0 { return false }
	if _, loaded := activityStarts.LoadOrStore(id, true); loaded { return false }
	defer activityStarts.Delete(id)
	w := currentWorld()
	if w == nil { return false }
	p, ok := w.ped(id)
	if !ok || p.Dead || p.Combat || p.Flee || p.Veh || combatActive(id) { return false }
	// Do not replace a running activity selected by another caller.
	if p.Scen && uint32(p.Scnt) == uint32(value) {
		emotedAt.Store(id, time.Now())
		return true
	}
	releaseForAction(id, time.Duration(ms)*time.Millisecond+8*time.Second)
	if coords == "" {
		sendCmd("ACT", "scenario", id, noID, fmt.Sprintf("%s:%d", hash, ms))
	} else {
		sendCmd("ACT", "use_near", id, noID, fmt.Sprintf("%s,%d", coords, ms))
	}
	deadline := time.Now().Add(8*time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(250*time.Millisecond)
		w := currentWorld()
		if w == nil { continue }
		p, ok := w.ped(id)
		if !ok || p.Dead || p.Combat || p.Flee || p.Veh { break }
		if p.Scen && activityScenarioMatches(value,p.Scnt) {
			emotedAt.Store(id, time.Now())
			docWrite("emote", npcName(id)+": activity_started "+hash)
			return true
		}
	}
	sendCmd("ACT","activity_cancel",id,noID,"")
	unregisterPackage(id,InteractionPackage)
	docWrite("emote", npcName(id)+": activity_failed "+hash+" (no matching native scenario)")
	return false
}

var emotedAt sync.Map // entity -> when ViceNet last gave them an animation

// emotedRecently (2.2.15): ViceNet gave them an animation in the last 3 minutes.
func emotedRecently(id string) bool {
	if v, ok := emotedAt.Load(id); ok {
		return time.Since(v.(time.Time)) < 3*time.Minute
	}
	return false
}
