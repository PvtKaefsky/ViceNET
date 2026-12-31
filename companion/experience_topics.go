package main

// (2.5.4) After something happened: who brings it up, when, and whether it was really talked about.
//
// Living through something, taking it in, and having a moment to say something about it are three separate
// things. A significant episode leaves its people a pending reaction (PendingExperienceReaction). It waits while
// there's danger, a fight or someone talking, and goes stale after a while; the Game Master's companion check-in
// (runGMFollowers) offers it as a topic before its generic line, through the existing speech queue (requestSpeak):
// no second scheduler, no second speech queue. A reaction counts as had only when a line from that person actually
// came out (the dialogue event) and it's about it (conservatively: words of the episode in the line). A turn that
// was called off, cut or never spoken leaves it pending. Silence stays a frequent, valid outcome.

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
	"time"
)

type PendingExperienceReaction struct {
	NPCKey       string    `json:"npcKey"`
	EpisodeID    string    `json:"episodeId"`
	OccurrenceID string    `json:"occurrenceId,omitempty"`
	Priority     float64   `json:"priority"`
	ReactionType string    `json:"reactionType"` // aftermath, reminded, reunion
	CreatedAt    time.Time `json:"createdAt"`
	ExpiresAt    time.Time `json:"expiresAt"`
	NotBefore    time.Time `json:"notBefore"`
	OfferedAt    time.Time `json:"offeredAt,omitempty"`
	Summary      string    `json:"summary"`
	Feeling      string    `json:"feeling,omitempty"`
	Keywords     []string  `json:"keywords,omitempty"`
}

// enqueueExperienceReaction: something they may want to say about it once things calm down (one per person per
// episode; the more it weighed, the longer it stays worth saying).
func enqueueExperienceReaction(key string, ep ExperienceEpisode, ap ExperienceAppraisal) {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	for _, p := range expStore.Pending {
		if p.NPCKey == key && p.EpisodeID == ep.ID {
			return
		}
	}
	if ep.Category == "death" && !ep.Factors["violent"] {
		offerNoteLocked(key, ep.ID) // a calm moment: they reacted on the spot already; that line, if it was about it, counts
		return
	}
	offerNoteLocked(key, ep.ID) // a line about it on the spot counts as having talked about it
	life := time.Duration(8+int(ap.Significance*22)) * time.Minute
	r := &PendingExperienceReaction{NPCKey: key, EpisodeID: ep.ID, Priority: ap.Significance, ReactionType: "aftermath",
		CreatedAt: time.Now(), NotBefore: time.Now().Add(15 * time.Second), ExpiresAt: time.Now().Add(life),
		Summary: ep.Summary, Feeling: ap.SubjectiveMeaning, Keywords: episodeKeywords(ep)}
	if len(ep.OccurrenceIDs) > 0 {
		r.OccurrenceID = ep.OccurrenceIDs[len(ep.OccurrenceIDs)-1]
	}
	expStore.Pending = append(expStore.Pending, r)
	if len(expStore.Pending) > 200 {
		expStore.Pending = expStore.Pending[len(expStore.Pending)-200:]
	}
	saveExperiencesLocked()
}

// expireExperienceReactions: stale ones go (an old moment isn't replayed).
func expireExperienceReactions() {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	keep := expStore.Pending[:0]
	for _, p := range expStore.Pending {
		if time.Now().Before(p.ExpiresAt) {
			keep = append(keep, p)
		}
	}
	if len(keep) != len(expStore.Pending) {
		expStore.Pending = keep
		saveExperiencesLocked()
	} else {
		expStore.Pending = keep
	}
}

// pendingExperienceReactionFor: their most pressing pending reaction, if one may be had now.
func pendingExperienceReactionFor(key string) (PendingExperienceReaction, bool) {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	var best *PendingExperienceReaction
	for _, p := range expStore.Pending {
		if p.NPCKey != key || time.Now().Before(p.NotBefore) || time.Now().After(p.ExpiresAt) {
			continue
		}
		if !p.OfferedAt.IsZero() && time.Since(p.OfferedAt) < 3*time.Minute {
			continue // offered a moment ago and not taken: not again at once
		}
		if best == nil || p.Priority > best.Priority {
			best = p
		}
	}
	if best == nil {
		return PendingExperienceReaction{}, false
	}
	return *best, true
}

// canDeliverExperienceReaction: no danger, no fight, nobody talking to them, the speaker free.
func canDeliverExperienceReaction(p Ped, s *Snapshot) bool {
	if s == nil || p.Combat || p.Dead || s.Player.Combat || s.Player.Wanted > 0 {
		return false
	}
	if gunfireLately() {
		return false
	}
	return !p.Flee
}

func gunfireLately() bool {
	evMu.Lock()
	defer evMu.Unlock()
	for i := len(events) - 1; i >= 0 && i >= len(events)-40; i-- {
		e := events[i]
		if (e.Kind == "gunfire" || e.Type == "gunfire") && time.Since(e.Time) < 60*time.Second {
			return true
		}
	}
	return false
}

// selectExperienceReaction: among the companions free to speak, the one whose pending reaction weighs most (a
// friend's death before a stranger's, the one closest to it before whoever stands nearest).
func selectExperienceReaction(comps []Ped, free map[string]bool, s *Snapshot) (Ped, PendingExperienceReaction, bool) {
	if !expOn() || !C().ExpDeferredReactions {
		return Ped{}, PendingExperienceReaction{}, false
	}
	expireExperienceReactions()
	var bp Ped
	var br PendingExperienceReaction
	found := false
	for _, p := range comps {
		if !free[p.ID] || !canDeliverExperienceReaction(p, s) {
			continue
		}
		n := npcSnapshot(p.ID)
		if n.Key == "" {
			continue
		}
		if r, ok := pendingExperienceReactionFor(n.Key); ok && (!found || r.Priority > br.Priority) {
			bp, br, found = p, r, true
		}
	}
	if !found || rand.Float64() > 0.35+0.6*br.Priority { // silence is still often right
		return Ped{}, PendingExperienceReaction{}, false
	}
	return bp, br, true
}

// experienceTriggerText: the line's instruction: a moment after, in their own way (never the heat-of-the-moment
// words again); saying nothing about it is allowed.
func experienceTriggerText(summary, feeling string, ago time.Duration, kind string) string {
	when := "a few minutes ago"
	if ago < 2*time.Minute {
		when = "just now"
	} else if ago > 20*time.Minute {
		when = "a while ago"
	}
	switch kind {
	case "reminded":
		return fmt.Sprintf("(Something now reminds you of what you lived through %s: %s%s. If it fits, bring it up naturally, in your own way, a line or two (or let it go: saying nothing is fine). It's over: no warnings or reactions as if it's still happening.)", when, summary, feelingTail(feeling))
	case "shared":
		return fmt.Sprintf("(You and the person with you both went through this %s: %s%s. You may bring it up with them, as you saw it (they may have seen it differently). A line or two, or nothing.)", when, summary, feelingTail(feeling))
	}
	return fmt.Sprintf("(It's over now. %s you went through this: %s%s. Now that things have calmed down, say something about it if you want to, in your own way: relief, a question about what happened, what it reminded you of, or nothing at all. One or two short lines, in the past tense (\"back there\", \"that drive\", \"earlier\"). It's over: never react as if it's still happening.)", capFirst(when), summary, feelingTail(feeling))
}

func feelingTail(f string) string {
	if f == "" {
		return ""
	}
	return " (" + strings.TrimSuffix(f, ".") + ")"
}

// markExperienceOffered: the trigger went to them (not discussed: the line has to come out first).
func markExperienceOffered(key, epID string) {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	for _, p := range expStore.Pending {
		if p.NPCKey == key && p.EpisodeID == epID {
			p.OfferedAt = time.Now()
		}
	}
	offerNoteLocked(key, epID)
	saveExperiencesLocked()
}

// offered: what was put before someone lately (the context or a trigger), to tell what their next line is about.
var offeredEps = map[string]map[string]time.Time{} // key -> episode -> when (under expMu)

func offerNoteLocked(key, epID string) {
	if offeredEps[key] == nil {
		offeredEps[key] = map[string]time.Time{}
	}
	offeredEps[key][epID] = time.Now()
}

// markMemoryExposed / markExperienceExposed: in a prompt (not discussed, not reinforced as recalled).
func markExperienceExposed(key string, epIDs []string) {
	if len(epIDs) == 0 {
		return
	}
	expMu.Lock()
	loadExperiencesLocked()
	for _, id := range epIDs {
		if p := personalLocked(key, id); p != nil {
			p.LastExposedAt = time.Now()
			p.ExposedCount++
		}
		offerNoteLocked(key, id)
	}
	saveExperiencesLocked()
	expMu.Unlock()
	markMemoryExposed(key, epIDs)
}

func markMemoryExposed(key string, epIDs []string) {
	set := map[string]bool{}
	for _, id := range epIDs {
		set[id] = true
	}
	memMu.Lock()
	for _, m := range memories[key] {
		if set[m.EpisodeID] {
			m.RecallExposureCount++
		}
	}
	memMu.Unlock()
}

// markExperienceDiscussed: they really talked about it (a pending reaction about it is done).
func markExperienceDiscussed(key, epID string) {
	expMu.Lock()
	loadExperiencesLocked()
	if p := personalLocked(key, epID); p != nil {
		p.LastDiscussedAt = time.Now()
		p.TimesDiscussed++
	}
	keep := expStore.Pending[:0]
	for _, p := range expStore.Pending {
		if !(p.NPCKey == key && p.EpisodeID == epID) {
			keep = append(keep, p)
		}
	}
	expStore.Pending = keep
	delete(offeredEps[key], epID)
	saveExperiencesLocked()
	expMu.Unlock()
	markMemoryDiscussed(key, epID)
	expLog("experience-topic", fmt.Sprintf("%s talked about %s", key, epID))
}

func markMemoryDiscussed(key, epID string) {
	memMu.Lock()
	for _, m := range memories[key] {
		if m.EpisodeID == epID {
			m.LastDiscussedAt = time.Now()
			m.DiscussedCount++
			memDirty = true
		}
	}
	memMu.Unlock()
}

// markExperienceReflected: their diary covered it (this version of it).
func markExperienceReflected(key, epID string, version int) {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	if p := personalLocked(key, epID); p != nil {
		p.ReflectedRevision = version
		saveExperiencesLocked()
	}
}

// experienceOnDialogue: a line that came out: if it's about something put before them in the last 3 minutes
// (at least two of its words, or one rare one), that one was talked about.
func experienceOnDialogue(e Event) {
	if !expOn() || e.Originator == "" || e.Originator == "player" {
		return
	}
	line, _ := e.Data["dialogue"].(string)
	if line == "" {
		return
	}
	n := npcSnapshot(e.Originator)
	if n.Key == "" {
		return
	}
	words := map[string]bool{}
	for _, w := range tokens(strings.ToLower(line)) {
		words[w] = true
	}
	expMu.Lock()
	loadExperiencesLocked()
	var hit []string
	for epID, at := range offeredEps[n.Key] {
		if time.Since(at) > 3*time.Minute {
			delete(offeredEps[n.Key], epID)
			continue
		}
		ep := expStore.Episodes[epID]
		if ep == nil {
			continue
		}
		c := 0
		for _, k := range episodeKeywords(*ep) {
			if words[k] {
				c++
			}
		}
		if c >= 2 {
			hit = append(hit, epID)
		}
	}
	expMu.Unlock()
	for _, id := range hit {
		markExperienceDiscussed(n.Key, id)
	}
}

// episodeKeywords: the words that show a line is about this episode (its place, its kind, its facts).
func episodeKeywords(ep ExperienceEpisode) []string {
	set := map[string]bool{}
	add := func(s string) {
		for _, w := range tokens(strings.ToLower(s)) {
			if len(w) >= 4 && !stopWords[w] && !expGenericWord[w] {
				set[w] = true
			}
		}
	}
	add(ep.PlaceName)
	add(ep.Summary)
	for _, w := range categoryWords[ep.Category] {
		set[w] = true
	}
	var out []string
	for w := range set {
		out = append(out, w)
	}
	sort.Strings(out)
	return out
}

var expGenericWord = map[string]bool{"jason": true, "with": true, "there": true, "your": true, "they": true, "were": true, "while": true, "near": true, "from": true, "into": true, "something": true, "someone": true, "just": true, "right": true}

var categoryWords = map[string][]string{
	"driving": {"crash", "crashed", "drive", "driving", "drove", "wreck", "hit", "car"},
	"robbery": {"robbery", "rob", "robbed", "job", "store", "shop", "cops", "police"},
	"death":   {"died", "dead", "death", "killed", "body"},
	"danger":  {"fight", "shooting", "shot", "chase", "cops", "escape", "close"},
}

// ---------------------------------------------------------------- topics (the Game Master's check-in)

type ExperienceTopic struct {
	ID             string    `json:"id"`
	SpeakerKey     string    `json:"speakerKey"`
	TargetKey      string    `json:"targetKey"`
	Category       string    `json:"category"`
	EpisodeIDs     []string  `json:"episodeIds"`
	MemoryIDs      []int64   `json:"memoryIds,omitempty"`
	Shared         bool      `json:"shared"`
	Relevance      float64   `json:"relevance"`
	Priority       float64   `json:"priority"`
	Freshness      float64   `json:"freshness"`
	TopicDirection string    `json:"topicDirection"`
	Trigger        string    `json:"trigger"`
	CreatedAt      time.Time `json:"createdAt"`
	ExpiresAt      time.Time `json:"expiresAt"`
}

// planExperienceTopic: for the check-in: a pending reaction first; else, now and then, a shared experience with
// another companion there that neither has talked about lately. nil: nothing grounded worth saying (the check-in
// goes on as before).
func planExperienceTopic(comps []Ped, free map[string]bool, s *Snapshot) (*ExperienceTopic, string, string) {
	if !expOn() {
		return nil, "", ""
	}
	if p, r, ok := selectExperienceReaction(comps, free, s); ok {
		n := npcSnapshot(p.ID)
		return &ExperienceTopic{ID: "react:" + r.EpisodeID, SpeakerKey: n.Key, TargetKey: "player", Category: "aftermath",
			EpisodeIDs: []string{r.EpisodeID}, Priority: r.Priority, TopicDirection: "aftermath",
			Trigger: experienceTriggerText(r.Summary, r.Feeling, time.Since(r.CreatedAt), "aftermath"), CreatedAt: time.Now(), ExpiresAt: r.ExpiresAt}, p.ID, "player"
	}
	if len(comps) >= 1 && rand.Float64() < 0.15 { // (2.5.5) one person alone can bring something up too
		for _, a := range comps {
			if !free[a.ID] || !canDeliverExperienceReaction(a, s) {
				continue
			}
			if tp := planPersonalExperienceTopic(npcSnapshot(a.ID), "player"); tp != nil {
				return tp, a.ID, "player"
			}
		}
	}
	if !C().ExpSharedRecall || len(comps) < 2 || rand.Float64() > 0.25 {
		return nil, "", ""
	}
	cool := time.Duration(max(60, C().ExpTopicCooldownS)) * time.Second
	for _, a := range comps {
		if !free[a.ID] || !canDeliverExperienceReaction(a, s) {
			continue
		}
		na := npcSnapshot(a.ID)
		for _, b := range comps {
			if b.ID == a.ID {
				continue
			}
			nb := npcSnapshot(b.ID)
			if na.Key == "" || nb.Key == "" {
				continue
			}
			for _, ep := range sharedEpisodesBetween(na.Key, nb.Key) {
				if ep.Importance < 0.5 || time.Since(ep.EndedAt) > 14*24*time.Hour || time.Since(ep.EndedAt) < 10*time.Minute {
					continue
				}
				pa, _ := experienceForNPC(na.Key, ep.ID)
				if time.Since(pa.LastDiscussedAt) < cool*6 || time.Since(pa.LastExposedAt) < cool {
					continue
				}
				return &ExperienceTopic{ID: "shared:" + ep.ID, SpeakerKey: na.Key, TargetKey: nb.Key, Category: ep.Category, EpisodeIDs: []string{ep.ID},
					Shared: true, Relevance: ep.Importance, TopicDirection: "shared",
					Trigger: experienceTriggerText(ep.Summary, pa.SubjectiveMeaning, time.Since(ep.EndedAt), "shared"), CreatedAt: time.Now()}, a.ID, b.ID
			}
		}
	}
	return nil, "", ""
}

// experienceTopicTrigger: the topic's line instruction.
func experienceTopicTrigger(t *ExperienceTopic) string { return t.Trigger }

// markExperienceTopicDiscussed: the topic was put before them (talked about only when the line is about it).
func markExperienceTopicDiscussed(t *ExperienceTopic) {
	for _, id := range t.EpisodeIDs {
		markExperienceOffered(t.SpeakerKey, id)
	}
}

// shouldDiscussExperience: is this episode still worth raising (significant, recent enough, not just talked about).
func shouldDiscussExperience(key, epID string) bool {
	p, ok := experienceForNPC(key, epID)
	if !ok {
		return false
	}
	return p.PersonalImportance >= 0.45 && time.Since(p.LastDiscussedAt) > time.Duration(max(60, C().ExpTopicCooldownS))*time.Second
}

// experienceTopicsFor / rankExperienceTopics / sharedExperienceTopics: for the dashboard (what could come up).
func experienceTopicsFor(key string) []PendingExperienceReaction {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	var out []PendingExperienceReaction
	for _, p := range expStore.Pending {
		if p.NPCKey == key && time.Now().Before(p.ExpiresAt) {
			out = append(out, *p)
		}
	}
	return rankExperienceTopics(out)
}

func rankExperienceTopics(l []PendingExperienceReaction) []PendingExperienceReaction {
	sort.SliceStable(l, func(i, j int) bool { return l[i].Priority > l[j].Priority })
	return l
}

func sharedExperienceTopics(a, b string) []ExperienceEpisode { return sharedEpisodesBetween(a, b) }

// completeExperienceReaction: a reaction had (the line came out and was about it).
func completeExperienceReaction(key, epID string) { markExperienceDiscussed(key, epID) }

// (2.5.5) topics for anyone (not only companions), each grounded in something real

// planPersonalExperienceTopic: something one person has a reason to bring up with target: a concern about them,
// what they lived through together, an opinion of them that changed, a place that means something.
func planPersonalExperienceTopic(n NPC, target string) *ExperienceTopic {
	if !expOn() || n.Key == "" {
		return nil
	}
	if t := planConcernTopic(n, target); t != nil {
		return t
	}
	if t := planSharedExperienceTopic(n, target); t != nil {
		return t
	}
	if t := planOpinionTopic(n, target); t != nil {
		return t
	}
	return planAssociationTopic(n, target)
}

func planConcernTopic(n NPC, target string) *ExperienceTopic {
	cool := time.Duration(max(60, C().ExpTopicCooldownS)) * time.Second
	for _, c := range relevantConcernsFor(n.Key, target) {
		if time.Since(c.LastAddressedAt) < cool*6 || c.Priority < 0.45 {
			continue
		}
		go markConcernAddressed(n.Key, c.ID)
		return &ExperienceTopic{ID: "concern:" + c.ID, SpeakerKey: n.Key, TargetKey: target, Category: "concern", EpisodeIDs: c.SupportingEpisodes,
			Priority: c.Priority, TopicDirection: "concern", CreatedAt: time.Now(),
			Trigger: fmt.Sprintf("(Something's been on your mind, from what really happened: %s. If it fits now, bring it up in your own way, a line or two; or let it go.)", c.Description)}
	}
	return nil
}

// planSharedExperienceTopic: something both lived through (target a key or "player"), not talked about lately.
func planSharedExperienceTopic(n NPC, target string) *ExperienceTopic {
	cool := time.Duration(max(60, C().ExpTopicCooldownS)) * time.Second
	var eps []ExperienceEpisode
	if target == "player" {
		for _, x := range episodesOf(n.Key) {
			if x.P.Perception != "told_later" && containsStr(x.E.ActorKeys, "player") {
				eps = append(eps, x.E)
			}
		}
	} else {
		eps = sharedEpisodesBetween(n.Key, target)
	}
	for _, ep := range eps {
		if ep.Importance < 0.45 || ep.Routine || time.Since(ep.EndedAt) > 21*24*time.Hour || time.Since(ep.EndedAt) < 10*time.Minute {
			continue
		}
		p, _ := experienceForNPC(n.Key, ep.ID)
		if time.Since(p.LastDiscussedAt) < cool*6 || time.Since(p.LastExposedAt) < cool {
			continue
		}
		summary := firstNonEmpty(renderPersonalExperienceSummary(n.Key, ep.ID), ep.Summary)
		if target != "player" {
			var shared []string
			for _, f := range knownExperienceFactsIntersection(ep.ID, n.Key, target) {
				shared = append(shared, strings.TrimSuffix(f.Text, "."))
			}
			if len(shared) > 0 {
				summary = strings.Join(shared, "; ") + "."
			}
		}
		go markExperienceOffered(n.Key, ep.ID)
		return &ExperienceTopic{ID: "shared:" + ep.ID, SpeakerKey: n.Key, TargetKey: target, Category: ep.Category, EpisodeIDs: []string{ep.ID}, Shared: true,
			Relevance: ep.Importance, TopicDirection: "shared", CreatedAt: time.Now(),
			Trigger: experienceTriggerText(summary, p.SubjectiveMeaning, time.Since(ep.EndedAt), "shared")}
	}
	return nil
}

// planOpinionTopic: their view of the other one became sure enough to show (a line about what they've noticed).
func planOpinionTopic(n NPC, target string) *ExperienceTopic {
	if rand.Float64() > 0.3 {
		return nil
	}
	name := speakerWords(target)
	for _, b := range learnedBeliefsAbout(n.Key, target) {
		if b.Confidence < 0.5 || math.Abs(b.Value) < 0.3 || time.Since(b.LastUpdatedAt) > 3*24*time.Hour {
			continue
		}
		if t := beliefText(b, name); t != "" {
			return &ExperienceTopic{ID: "opinion:" + target + ":" + b.Dimension, SpeakerKey: n.Key, TargetKey: target, Category: "opinion",
				EpisodeIDs: b.EvidenceEpisodeIDs, TopicDirection: "opinion", CreatedAt: time.Now(),
				Trigger: "(From what you've really seen, " + t + ". If it fits, let it show or say it, your way, in a line; you don't have to.)"}
		}
	}
	return nil
}

// planAssociationTopic: the place they're in means something to them (only with real support).
func planAssociationTopic(n NPC, target string) *ExperienceTopic {
	s := currentWorld()
	if s == nil || rand.Float64() > 0.2 {
		return nil
	}
	p, ok := s.ped(n.ID)
	if !ok {
		return nil
	}
	place := describeLocation(p.X, p.Y, intOf(p))
	for _, a := range associationForPlace(n.Key, place) {
		if a.Confidence < 0.5 || a.Significance < 0.3 || a.Theme == "familiarity" {
			continue
		}
		return &ExperienceTopic{ID: "assoc:" + a.EntityID, SpeakerKey: n.Key, TargetKey: target, Category: "association", EpisodeIDs: a.SupportingEpisodes,
			TopicDirection: "association", CreatedAt: time.Now(),
			Trigger: fmt.Sprintf("(Being here (%s) brings things back: it's tied to %s for you, from what happened here. If it fits, mention it, a line; or don't.)", a.Name, strings.ReplaceAll(a.Theme, "_", " "))}
	}
	return nil
}

// planOrdinaryLifeTopic: their own life (work, interests, people they know): no history needed; kept as the
// default so they don't constantly bring up the past.
func planOrdinaryLifeTopic(n NPC) string {
	return "(Talk about your own life if anything: your work, what you're into, people you know. Not the past unless it comes up.)"
}
