package main

import (
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Diaries (1.23, like SkyrimNet): people who've lived through something since their last entry write about it
// in their own diary, in their own words, with the Diary Generation role. Entries are kept on their record
// (the NPC page shows them), stored as memories (so what they wrote colours what they say), and announced as
// a diary_entry_created event for triggers.

type DiaryEntry struct {
	Time     time.Time `json:"time"`
	GameTime string    `json:"game_time,omitempty"`
	Text     string    `json:"text"`
}

func diaryRole() string {
	if roleUsable("DiaryGeneration") {
		return "DiaryGeneration"
	}
	return "memory"
}

// intelRole (2.2.38): the IntelEngine role when it can be used (a key for its provider), else the dialogue model
// (as before 2.2.38).
func intelRole() string {
	if roleUsable("IntelEngine") {
		return "IntelEngine"
	}
	return "default"
}

func translatorRole() string {
	switch {
	case roleUsable("UniversalTranslator"):
		return "UniversalTranslator"
	case roleUsable("meta"):
		return "meta"
	}
	return "default"
}

func addDiary(id, text string) {
	gt := ""
	if t, ok := gameNowT(); ok {
		gt = t.Format("Mon Jan 2, 3:04 PM")
	}
	withNPC(id, func(n *NPC) {
		n.Diary = append(n.Diary, DiaryEntry{Time: time.Now(), GameTime: gt, Text: text})
		if len(n.Diary) > 60 {
			n.Diary = n.Diary[len(n.Diary)-60:]
		}
	})
}

// runDiaries (2.2.38): someone writes an entry only when something meaningful happened to them since their last
// one (deterministic: no AI call to decide), at most once per diary interval; a significant event (a death, a
// fight, a quest, a gift, a job, being hurt) makes them eligible sooner (after a third of the interval, at
// least 10 minutes). Several new things go into one entry. Nothing new: no entry, no call.
func runDiaries() {
	for {
		time.Sleep(90 * time.Second)
		c := C()
		if !c.Diaries || !gameActive() {
			continue
		}
		every := time.Duration(c.DiaryMinutes) * time.Minute
		if every < 5*time.Minute {
			every = 5 * time.Minute
		}
		type cand struct {
			n      NPC
			weight float64
		}
		var best *cand
		for _, n := range allNPCs() {
			if n.Police || isAnimalModel(n.ModelName) || n.Deceased || n.Key == "" {
				continue
			}
			last := time.Time{}
			if len(n.Diary) > 0 {
				last = n.Diary[len(n.Diary)-1].Time
			}
			sig, w, urgent := diaryNews(n)
			if len(sig) == 0 {
				continue
			}
			wait := every
			if urgent {
				wait = max(time.Duration(max(c.DiaryUrgentMin, 5))*time.Minute, min(every, 15*time.Minute))
			}
			if diaryBusy(n.Key) {
				continue // (2.3.0) theirs is still being written: never a second one at the same time
			}
			if time.Since(last) < wait || w < 1.2 {
				continue
			}
			if n.Persistent || n.Following || n.Guard {
				w += 0.5
			}
			if best == nil || w > best.weight {
				best = &cand{n, w}
			}
		}
		if best == nil {
			continue
		}
		if !diaryReserve(best.n.Key) {
			continue
		}
		go func(n NPC) {
			defer diaryRelease(n.Key)
			diaryFor(npcSnapshot(n.Key)) // re-read: what's new is checked again right before the call
		}(best.n)
	}
}

// (2.3.0) diary writing: diary_concurrency entries at once overall, one per person.
var (
	dyMu     sync.Mutex
	dyBusy   = map[string]bool{}
	dyActive int
)

func diaryBusy(key string) bool {
	dyMu.Lock()
	defer dyMu.Unlock()
	return dyBusy[key]
}

func diaryReserve(key string) bool {
	lim := C().DiaryConcurrency
	if lim <= 0 {
		lim = 1
	}
	dyMu.Lock()
	defer dyMu.Unlock()
	if dyBusy[key] || dyActive >= lim {
		return false
	}
	dyBusy[key] = true
	dyActive++
	return true
}

func diaryRelease(key string) {
	dyMu.Lock()
	if dyBusy[key] {
		delete(dyBusy, key)
		dyActive--
	}
	dyMu.Unlock()
}

// diaryMeaningful: memory tags / sources / words that make a day worth writing about.
var diaryTagRe = regexp.MustCompile(`(?i)\b(died|dead|killed|shot|fight|fought|attack|hurt|bleed|hospital|arrest|cops|quest|job|hired|fired|paid|money|gift|gave me|bought me|kissed|date|love|broke up|argued|betray|trust|promise|scared|afraid|threat|robbed|stole|wedding|funeral|birthday|moved|new home|business|deal|first time|never forget)\b`)

// diaryNews: the significant memories since their last processed one (never re-sent), how much they weigh, and
// whether one of them is the kind that can't wait (a death, a fight, being hurt).
func diaryNews(n NPC) (sig []Memory, weight float64, urgent bool) {
	unref := map[string]bool{}
	if expOn() {
		for _, id := range unreflectedExperiencesFor(n.Key) {
			unref[id] = true
		}
	}
	for _, m := range memoriesOf(n.Key) {
		if m.Source == "diary" || m.Source == "thought" {
			continue
		}
		// (2.5.5) an experience their diary hasn't reflected on (at its current version) counts, whatever its
		// memory's number: a revised episode, or one an earlier entry skipped
		if m.ID <= n.DiaryUpTo && !(m.EpisodeID != "" && unref[m.EpisodeID]) {
			continue
		}
		tag := strings.Join(m.Tags, " ")
		strong := diaryTagRe.MatchString(m.Content + " " + tag)
		lived := m.Source == "experience" && m.EpisodeID != "" && m.Importance >= 0.45 // (2.5.4) something they lived through
		if m.Importance < 0.6 && !strong && !lived {
			continue // routine: walking around, greetings, the weather
		}
		w := m.Importance
		if strong {
			w += 0.4
		}
		if regexp.MustCompile(`(?i)\b(died|dead|killed|shot|hurt|hospital|attack|fight)\b`).MatchString(m.Content) || memRuUrgentRe.MatchString(m.Content) {
			urgent = true
		}
		sig = append(sig, m)
		weight += w
	}
	return sig, weight, urgent
}

// diaryFor: one entry from what's new (incremental: only memories after the last one covered), their previous
// entry, and the relevant part of who they are; in the same call, any lasting change it showed (mood, opinion,
// goal). Nothing new: skipped.
func diaryFor(n NPC) {
	sig, _, _ := diaryNews(n)
	if len(sig) == 0 {
		return
	}
	sig = selectReflectionExperiences(sig, 8) // (2.5.5) the oldest unreflected first: nothing is skipped for good
	var lines []string
	upto := n.DiaryUpTo
	for _, m := range sig {
		lines = append(lines, "- "+m.Content+" ("+firstNonEmpty(m.GameTime, m.Time.Format("Jan 2 3:04 PM"))+")")
		if m.ID > upto {
			upto = m.ID
		}
	}
	prev := ""
	if len(n.Diary) > 0 {
		prev = truncate(n.Diary[len(n.Diary)-1].Text, 500)
	}
	situation := "What happened since their last entry (their own memories):\n" + strings.Join(lines, "\n")
	if expOn() { // (2.5.5) what it meant: themes coming back, beliefs settling, what's unresolved (their records, not invented)
		if r := reflectOnLifeChanges(n.Key); len(r) > 0 {
			situation += "\n\nAbout their life lately (from what really happened; reflect on what it meant to them, whether it fit or went against what came before, whether it changed how they see someone or their situation; never invent events):\n- " + strings.Join(r, "\n- ")
		}
	}
	// (2.2.40) the smaller things kept since (diary notes, no memory of their own): background for the entry.
	// (2.3.0) only the notes read here are cleared afterwards: one that arrives while the entry is written waits
	notesUpTo := time.Now()
	var notes []diaryNote
	for _, x := range diaryNotesOf(n.Key) {
		if !x.Time.After(notesUpTo) {
			notes = append(notes, x)
		}
	}
	if len(notes) > 0 {
		var nl []string
		for _, x := range notes {
			nl = append(nl, "- "+truncate(x.Text, 200))
		}
		situation += "\n\nSmaller things since then (only if they fit; don't make more of them than they were):\n" + strings.Join(nl, "\n")
	}
	waitPlayerFirst(30 * time.Second) // (2.2.40) never alongside a reply to the player
	if prev != "" {
		situation += "\n\nTheir last entry (don't repeat it; carry on from it):\n" + prev
	}
	id := n.ID
	if id == "" {
		id = n.Key
	}
	if _, err := writeDiary(id, situation); err != nil {
		logf("diary for %s: %v", n.Name, err)
		return
	}
	withNPC(n.Key, func(x *NPC) {
		if upto > x.DiaryUpTo {
			x.DiaryUpTo = upto
		}
	})
	clearDiaryNotes(n.Key, notesUpTo)
	if expOn() { // (2.5.4) the episodes this entry covered are reflected on; (2.5.5) at their current version
		for _, m := range sig {
			if m.EpisodeID != "" {
				markExperienceReflected(n.Key, m.EpisodeID, episodeVersion(m.EpisodeID))
			}
		}
	}
}

// (2.2.38) refreshPublic is retired: it was a second AI call after every diary entry to rewrite the public profile.
// A diary entry now returns, in the same reply, a short MOOD line when their mood really changed (applied to what
// people can see on their face), and OPINION / GOAL lines when those changed (kept as memories); factual things
// (age, job, looks, clothes) come from their records and the game, never from the model.

var diaryFieldRe = regexp.MustCompile(`(?im)^\s*(MOOD|OPINION|GOAL)\s*:\s*(.+)$`)

// splitDiaryReply: the entry, and the optional MOOD / OPINION / GOAL lines after it.
func splitDiaryReply(out string) (entry, mood, opinion, goal string) {
	for _, m := range diaryFieldRe.FindAllStringSubmatch(out, -1) {
		v := strings.TrimSpace(m[2])
		if strings.EqualFold(v, "none") || strings.EqualFold(v, "unchanged") || v == "-" {
			v = ""
		}
		switch strings.ToUpper(m[1]) {
		case "MOOD":
			mood = v
		case "OPINION":
			opinion = v
		case "GOAL":
			goal = v
		}
	}
	entry = strings.TrimSpace(diaryFieldRe.ReplaceAllString(out, ""))
	return
}

// applyDiaryChanges: the validated changes go to the systems that own them (no extra call).
func applyDiaryChanges(id, mood, opinion, goal string) {
	n := npcSnapshot(id)
	if n.Key == "" {
		return
	}
	if mood != "" && len(mood) <= 60 {
		withNPC(n.Key, func(x *NPC) {
			if x.Bio != nil && x.Bio.Public != nil {
				x.Bio.Public.FaceMood = mood
			} else if x.Quick != nil && x.Quick.Public != nil {
				x.Quick.Public.FaceMood = mood
			}
		})
	}
	// (2.3.0) a changed opinion or goal replaces the one on their record (bounded, no embedding, no memory)
	opinion, goal = strings.TrimSpace(opinion), strings.TrimSpace(goal)
	if (opinion != "" && len(opinion) <= 200) || (goal != "" && len(goal) <= 200) {
		withNPC(n.Key, func(x *NPC) {
			if opinion != "" && len(opinion) <= 200 {
				x.Opinion = opinion
			}
			if goal != "" && len(goal) <= 200 {
				x.CurrentGoal = goal
			}
			x.StateAt = time.Now()
		})
	}
}

// compactWhere: one line of when and where (for background prompts that don't need the world report).
func compactWhere() string {
	s := currentWorld()
	if s == nil {
		return ""
	}
	return clockText(s) + ", " + describeLocation(s.Player.X, s.Player.Y, s.Player.Interior)
}

// unreflectedExperiencesFor (2.5.5): their episodes their diary hasn't covered at the current version
// (significant ones only).
func unreflectedExperiencesFor(key string) []string {
	var out []string
	for _, x := range episodesOf(key) {
		if x.P.PersonalImportance >= 0.45 && x.P.ReflectedRevision < max(1, x.E.Version) && !x.E.Routine {
			out = append(out, x.E.ID)
		}
	}
	return out
}

// selectReflectionExperiences (2.5.5): at most n, oldest first (the rest wait for the next entry; never skipped).
func selectReflectionExperiences(sig []Memory, n int) []Memory {
	sort.SliceStable(sig, func(i, j int) bool { return sig[i].ID < sig[j].ID })
	if len(sig) > n {
		sig = sig[:n]
	}
	return sig
}

// consolidateRecurringThemes / reflectOnLifeChanges (2.5.5): what the diary entry is told about their life lately:
// themes that keep coming back and how their beliefs changed (from the records, for the existing diary call).
func reflectOnLifeChanges(key string) []string {
	var out []string
	a := autobiographicalStateFor(key)
	type kv struct {
		k string
		v float64
	}
	var l []kv
	for k, v := range a.RecurringThemes {
		if v >= 0.3 {
			l = append(l, kv{k, v})
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].v > l[j].v })
	if len(l) > 0 {
		var t []string
		for _, x := range l[:min(3, len(l))] {
			t = append(t, strings.ReplaceAll(x.k, "_", " "))
		}
		out = append(out, "Themes that keep coming back in your life lately: "+strings.Join(t, ", ")+".")
	}
	for _, c := range relevantConcernsFor(key, "") {
		out = append(out, "Still unresolved: "+c.Description+".")
		break
	}
	return out
}

func consolidateRecurringThemes(key string) []string { return reflectOnLifeChanges(key) }

// episodeVersion: an episode's current version (1 when unknown).
func episodeVersion(id string) int {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	if e := expStore.Episodes[id]; e != nil && e.Version > 0 {
		return e.Version
	}
	return 1
}
