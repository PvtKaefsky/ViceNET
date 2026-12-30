package main

// (2.5.4) Living experiences: what people actually lived through, kept as facts, and how each of them took it.
//
// This is a layer over the existing memory system, not a new one:
//
//   - Every event gets a durable occurrence identity (the numeric event ID starts again with every run) and the
//     people who perceived it are captured when it happens (participant, passenger, direct witness, overheard), so
//     memories made later never pick up whoever happens to be standing there by then.
//   - An episode (ExperienceEpisode) is one meaningful thing as a whole: a journey, a fight or escape, a robbery, a
//     death. It holds facts only. Each person who was there has their own PersonalExperience of it: how they were
//     there, what it meant to them, how much it weighed (a deterministic appraisal from their traits, their history
//     and who was involved: no AI call).
//   - The narrative stays a Memory (storeMemory), one per person per episode (EpisodeID): the canonical record,
//     recalled as before.
//   - From experiences: learned beliefs (what they expect of someone: how they drive, how a job goes), an emotional
//     residue that fades, and a slow, bounded drift of personality (experience_*.go).
//   - Only what really happened, seen or legitimately told, is evidence. Nothing anyone says is.
//
// Lock order: expMu is taken alone (never while holding npcMu, memMu or wrMu), and nothing that takes another lock
// runs under it except reading the config.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ---------------------------------------------------------------- occurrences and perception

type ExperiencePerception struct {
	NPCKey     string  `json:"npcKey"`
	NPCUUID    string  `json:"npcUuid,omitempty"`
	Entity     string  `json:"entity,omitempty"`
	Role       string  `json:"role"`       // participant, victim, passenger, witness
	Perception string  `json:"perception"` // participant, direct_witness, passenger, victim, overheard, told_later, inferred, unaware
	Confidence float64 `json:"confidence"`
	Distance   float64 `json:"distance"`
}

var (
	expSession = fmt.Sprintf("%x", time.Now().UnixNano()&0xffffffffff)
	occSeq     atomic.Int64
)

func newEventOccurrenceID() string { return fmt.Sprintf("occ-%s-%d", expSession, occSeq.Add(1)) }

// eventOccurrenceKey: the occurrence (never its text, its people's names, a handle or the time alone).
func eventOccurrenceKey(e Event) string { return e.OccurrenceID }

// ensureEventIdentity: a new occurrence gets its own ID (once: an event handled again keeps it), its session and
// game time, and who perceived it, from the snapshot it happened in.
func ensureEventIdentity(e *Event, s *Snapshot) {
	if e.OccurrenceID != "" {
		return
	}
	e.OccurrenceID = newEventOccurrenceID()
	gs, _ := gameSess.Load().(string)
	e.SessionID = firstNonEmpty(gs, expSession)
	if s != nil {
		e.GameOccurredAt = clockText(s)
		if e.Perceivers == nil {
			e.Perceivers = captureEventPerceptions(s, *e)
		}
	}
}

// captureEventPerceptions: the people around when it happened, and how they perceived it. Hearing gunfire isn't
// seeing who fired; riding in a car isn't knowing everything outside it.
func captureEventPerceptions(s *Snapshot, e Event) []ExperiencePerception {
	if s == nil {
		return nil
	}
	r := C().HearingRadius
	if r <= 0 {
		r = 30
	}
	if e.Kind == "gunfire" || e.Type == "gunfire" {
		r = max(r, 150)
	}
	wit := map[string]bool{}
	for _, w := range e.Witnesses {
		wit[w] = true
	}
	var out []ExperiencePerception
	seen := map[string]bool{}
	add := func(id string, p ExperiencePerception) {
		if id == "" || id == "player" || id == noID || seen[id] {
			return
		}
		seen[id] = true
		p.Entity = id
		out = append(out, p)
	}
	for i, a := range []string{e.Originator, e.Target} {
		if a == "" {
			continue
		}
		role := "participant"
		if i == 1 {
			role = "victim"
		}
		add(a, ExperiencePerception{Role: role, Perception: role, Confidence: 1})
	}
	noPos := e.X == 0 && e.Y == 0
	for _, p := range s.Peds {
		if !p.Human || p.Dead {
			continue
		}
		d := 0.0
		if !noPos {
			d = dist(p.X, p.Y, p.Z, e.X, e.Y, e.Z)
			if d > r {
				continue
			}
		} else if s.distToPlayer(p) > 30 {
			continue
		}
		pr := ExperiencePerception{Role: "witness", Distance: d, Confidence: 0.9}
		switch {
		case p.Inpv && s.Player.Veh && (containsStr(e.Actors, "player") || noPos):
			pr.Role, pr.Perception, pr.Confidence = "passenger", "passenger", 1
		case wit[p.ID] || d <= 25:
			pr.Perception = "direct_witness"
		default:
			pr.Perception, pr.Confidence = "overheard", 0.6
		}
		add(p.ID, pr)
	}
	return out
}

// perceptionForActor: how this person perceived the event (unaware: they didn't).
func perceptionForActor(e Event, npcKey string) ExperiencePerception {
	for _, p := range e.Perceivers {
		if p.Entity == npcKey || memKey(p.Entity) == npcKey {
			return p
		}
	}
	return ExperiencePerception{Perception: "unaware"}
}

// canRememberEvent: they perceived it themselves.
func canRememberEvent(npcKey string, e Event) bool {
	if e.Perceivers == nil {
		return true // an event from before (no capture): as before
	}
	return perceptionForActor(e, npcKey).Perception != "unaware"
}

// ---------------------------------------------------------------- episodes

type ExperienceFact struct {
	ID           string   `json:"id"`
	Type         string   `json:"type"`
	SubjectKey   string   `json:"subjectKey,omitempty"`
	ObjectKey    string   `json:"objectKey,omitempty"`
	Text         string   `json:"text"`
	Confidence   float64  `json:"confidence"`
	Source       string   `json:"source"` // observed, telemetry, activity, situation, simulated, reported
	OccurrenceID string   `json:"occurrenceId,omitempty"`
	WitnessKeys  []string `json:"witnessKeys,omitempty"`
}

type ExperienceEpisode struct {
	ID                string            `json:"id"`
	Version           int               `json:"version"`
	Category          string            `json:"category"` // driving, robbery, death, danger, social
	Subcategory       string            `json:"subcategory,omitempty"`
	StartedAt         time.Time         `json:"startedAt"`
	EndedAt           time.Time         `json:"endedAt"`
	GameStartedAt     string            `json:"gameStartedAt,omitempty"`
	GameEndedAt       string            `json:"gameEndedAt,omitempty"`
	PlaceID           string            `json:"placeId,omitempty"`
	PlaceName         string            `json:"placeName,omitempty"`
	District          string            `json:"district,omitempty"`
	ActivityID        string            `json:"activityId,omitempty"`
	SituationID       string            `json:"situationId,omitempty"`
	QuestID           string            `json:"questId,omitempty"`
	ParentEpisodeID   string            `json:"parentEpisodeId,omitempty"`
	OccurrenceIDs     []string          `json:"occurrenceIds,omitempty"`
	ActorKeys         []string          `json:"actorKeys,omitempty"`
	ParticipantRoles  map[string]string `json:"participantRoles,omitempty"`
	Facts             []ExperienceFact  `json:"facts,omitempty"`
	Factors           map[string]bool   `json:"factors,omitempty"` // escalated, police, injured, escaped, completed...
	Outcome           string            `json:"outcome,omitempty"`
	OutcomeConfidence float64           `json:"outcomeConfidence"`
	Importance        float64           `json:"importance"`
	Resolved          bool              `json:"resolved"`
	Summary           string            `json:"summary"`           // the facts in one line (third person, no names)
	Subject           string            `json:"subject,omitempty"` // whose doing it mainly was (the driver, the robber): "player" or a key
}

type PersonalExperience struct {
	EpisodeID          string    `json:"episodeId"`
	NPCKey             string    `json:"npcKey"`
	NPCUUID            string    `json:"npcUuid,omitempty"`
	Role               string    `json:"role"`
	Perception         string    `json:"perception"`
	Source             string    `json:"source,omitempty"` // for told_later: who told them
	KnownFactIDs       []string  `json:"knownFactIds,omitempty"`
	Confidence         float64   `json:"confidence"`
	SubjectiveMeaning  string    `json:"subjectiveMeaning,omitempty"`
	Emotion            string    `json:"emotion,omitempty"`
	EmotionalImpact    float64   `json:"emotionalImpact"`
	PersonalImportance float64   `json:"personalImportance"`
	AppraisalVersion   int       `json:"appraisalVersion"`
	MemoryID           int64     `json:"memoryId,omitempty"`
	FirstKnownAt       time.Time `json:"firstKnownAt"`
	LastRecalledAt     time.Time `json:"lastRecalledAt,omitempty"`
	LastExposedAt      time.Time `json:"lastExposedAt,omitempty"`
	ExposedCount       int       `json:"exposedCount,omitempty"`
	LastDiscussedAt    time.Time `json:"lastDiscussedAt,omitempty"`
	TimesDiscussed     int       `json:"timesDiscussed,omitempty"`
	ReflectedRevision  int       `json:"reflectedRevision,omitempty"` // the episode version their diary covered
}

// ---------------------------------------------------------------- the store

type expStoreT struct {
	Version     int                                  `json:"version"`
	Episodes    map[string]*ExperienceEpisode        `json:"episodes"`
	Personal    map[string][]*PersonalExperience     `json:"personal"` // NPC key -> theirs
	Beliefs     map[string]map[string]*LearnedBelief `json:"beliefs"`  // NPC key -> "subject|dimension"
	Affect      map[string]*ExperienceAffectState    `json:"affect"`
	Development map[string]*PersonalityDevelopment   `json:"development"`
	Pending     []*PendingExperienceReaction         `json:"pending"`
	Applied     map[string]bool                      `json:"applied"` // idempotency: "episode|npc|what"
}

var (
	expMu    sync.Mutex
	expStore *expStoreT
	expPath  string
	expDirty bool
	expTimer *time.Timer
	expEpSeq atomic.Int64
)

func expFile() string { return filepath.Join(chainDir(), "experiences.json") }

func expOn() bool { return C().LivingExperiences }

// loadExperiencesLocked: the current save chain's (a new chain: its own, or empty).
func loadExperiencesLocked() {
	p := expFile()
	if expStore != nil && expPath == p {
		return
	}
	st := &expStoreT{}
	if b, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(b, st)
	}
	migrateExperienceState(st)
	expStore, expPath, expDirty = st, p, false
}

func loadExperiences() {
	expMu.Lock()
	loadExperiencesLocked()
	expMu.Unlock()
}

// migrateExperienceState: a missing or older file: everything there is kept, the rest starts empty (old saves
// get no invented history).
func migrateExperienceState(st *expStoreT) {
	if st.Episodes == nil {
		st.Episodes = map[string]*ExperienceEpisode{}
	}
	if st.Personal == nil {
		st.Personal = map[string][]*PersonalExperience{}
	}
	if st.Beliefs == nil {
		st.Beliefs = map[string]map[string]*LearnedBelief{}
	}
	if st.Affect == nil {
		st.Affect = map[string]*ExperienceAffectState{}
	}
	if st.Development == nil {
		st.Development = map[string]*PersonalityDevelopment{}
	}
	if st.Applied == nil {
		st.Applied = map[string]bool{}
	}
	if st.Version == 0 {
		st.Version = 1
	}
}

// saveExperiencesLocked: soon (a few seconds), not on every change; written whole, then renamed over the old.
func saveExperiencesLocked() {
	expDirty = true
	if expTimer == nil {
		expTimer = time.AfterFunc(4*time.Second, flushExperienceState)
	}
}

// flushExperienceState: written now. The dirty mark stays when writing fails.
func flushExperienceState() {
	expMu.Lock()
	expTimer = nil
	if expStore == nil || !expDirty {
		expMu.Unlock()
		return
	}
	b, err := json.MarshalIndent(expStore, "", " ")
	p := expPath
	expMu.Unlock()
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	tmp := p + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil && os.Rename(tmp, p) == nil {
		expMu.Lock()
		if expPath == p {
			expDirty = false
		}
		expMu.Unlock()
	}
}

func saveExperiences() { flushExperienceState() }

// resetExperienceRuntime: the next read loads the chain's file again (a save chain switch, a rollback).
func resetExperienceRuntime() {
	expMu.Lock()
	expStore, expPath, expDirty = nil, "", false
	expMu.Unlock()
}

// deleteExperiencesForNPC: someone removed for good (their own state; the episodes' facts stay for the others).
func deleteExperiencesForNPC(key string) {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	delete(expStore.Personal, key)
	delete(expStore.Beliefs, key)
	delete(expStore.Affect, key)
	delete(expStore.Development, key)
	keep := expStore.Pending[:0]
	for _, p := range expStore.Pending {
		if p.NPCKey != key {
			keep = append(keep, p)
		}
	}
	expStore.Pending = keep
	saveExperiencesLocked()
}

func newEpisodeID(cat string) string {
	return fmt.Sprintf("ep-%s-%s-%d", cat, expSession, expEpSeq.Add(1))
}

// experienceKeyOf: whose experience state this is: a kept person's key (never a model, a name or a handle).
func experienceKeyOf(id string) (NPC, bool) {
	n := npcSnapshot(id)
	if n.Key == "" || n.VNID == "" || n.Deceased {
		return NPC{}, false
	}
	return n, true
}

// ---------------------------------------------------------------- recording

// commitEpisode: the episode (facts) and each person's experience of it; then, outside the lock, each one's
// appraisal, memory, residue, learning and development, once each (idempotent by episode).
func commitEpisode(ep *ExperienceEpisode, people []PersonalExperience) {
	if !expOn() || ep == nil || len(people) == 0 {
		return
	}
	if ep.ID == "" {
		ep.ID = newEpisodeID(ep.Category)
	}
	if ep.EndedAt.IsZero() {
		ep.EndedAt = time.Now()
	}
	if ep.StartedAt.IsZero() {
		ep.StartedAt = ep.EndedAt
	}
	ep.Version++
	expMu.Lock()
	loadExperiencesLocked()
	expStore.Episodes[ep.ID] = ep
	pruneEpisodesLocked()
	var fresh []PersonalExperience
	for _, pe := range people {
		pe.EpisodeID = ep.ID
		if pe.FirstKnownAt.IsZero() {
			pe.FirstKnownAt = time.Now()
		}
		if existing := personalLocked(pe.NPCKey, ep.ID); existing != nil {
			continue // already theirs (an episode processed twice)
		}
		c := pe
		expStore.Personal[pe.NPCKey] = append(expStore.Personal[pe.NPCKey], &c)
		if l := expStore.Personal[pe.NPCKey]; len(l) > 300 {
			expStore.Personal[pe.NPCKey] = l[len(l)-300:]
		}
		fresh = append(fresh, c)
	}
	saveExperiencesLocked()
	epc := *ep
	expMu.Unlock()
	for _, pe := range fresh {
		processPersonalExperience(epc, pe)
	}
	expLog("experience", fmt.Sprintf("%s %s (%s): %d people", epc.ID, epc.Category, firstNonEmpty(epc.Outcome, "-"), len(fresh)))
}

func personalLocked(key, epID string) *PersonalExperience {
	for _, p := range expStore.Personal[key] {
		if p.EpisodeID == epID {
			return p
		}
	}
	return nil
}

func pruneEpisodesLocked() {
	if len(expStore.Episodes) <= 4000 {
		return
	}
	var l []*ExperienceEpisode
	for _, e := range expStore.Episodes {
		l = append(l, e)
	}
	sort.Slice(l, func(i, j int) bool {
		if l[i].Importance != l[j].Importance {
			return l[i].Importance < l[j].Importance
		}
		return l[i].EndedAt.Before(l[j].EndedAt)
	})
	for _, e := range l[:len(l)-3500] {
		delete(expStore.Episodes, e.ID)
	}
}

// processPersonalExperience: one person's appraisal, their memory of it (one per episode), the residue, the
// learning and the development, each applied once.
func processPersonalExperience(ep ExperienceEpisode, pe PersonalExperience) {
	n, ok := personaByKey(pe.NPCKey)
	if !ok || n.Deceased {
		return
	}
	ap := appraiseExperience(n, ep, pe)
	text := personalSummary(ep, pe, n, ap)
	imp := unit(0.35 + 0.55*ap.Significance)
	if ep.Importance > 0 {
		imp = unit(max(imp, ep.Importance*0.8))
	}
	var mid int64
	if text != "" && C().MemorySummaries {
		m := upsertEpisodeMemory(n.Key, ep, pe, text, imp, dominantExperienceEmotion(ap))
		if m != nil {
			mid = m.ID
		}
	}
	expMu.Lock()
	loadExperiencesLocked()
	if p := personalLocked(n.Key, ep.ID); p != nil {
		p.SubjectiveMeaning, p.Emotion, p.EmotionalImpact, p.PersonalImportance = ap.SubjectiveMeaning, dominantExperienceEmotion(ap), ap.Significance, imp
		p.AppraisalVersion, p.MemoryID = 1, mid
	}
	saveExperiencesLocked()
	expMu.Unlock()
	if C().ExpAffect {
		applyExperienceAffect(n, ep, ap)
	}
	if C().ExpLearning {
		learnFromExperience(n.Key, ep, pe)
	}
	if C().ExpDevelopment {
		updatePersonalityDevelopment(n, ep, ap)
	}
	if C().ExpDeferredReactions && ap.Significance >= 0.45 && pe.Perception != "told_later" {
		enqueueExperienceReaction(n.Key, ep, ap)
	}
}

// upsertEpisodeMemory: their one memory of this episode: made, or brought up to date when the episode was amended.
func upsertEpisodeMemory(key string, ep ExperienceEpisode, pe PersonalExperience, text string, imp float64, emotion string) *Memory {
	if m := memoryByEpisode(key, ep.ID); m != nil {
		memMu.Lock()
		m.Content, m.Importance = text, max(m.Importance, imp)
		if emotion != "" {
			m.Emotion = emotion
		}
		memDirty = true
		c := *m
		memMu.Unlock()
		return &c
	}
	return storeMemory(key, text, MemoryOpts{Importance: imp, Emotion: emotion, Tags: []string{"experience", ep.Category}, Source: "experience",
		Actors: ep.ActorKeys, EpisodeID: ep.ID, OccurrenceIDs: ep.OccurrenceIDs, Perception: pe.Perception, Confidence: pe.Confidence,
		Category: ep.Category, Subcategory: ep.Subcategory, Outcome: ep.Outcome, OccurredAt: ep.EndedAt, PlaceID: ep.PlaceID,
		District: ep.District, Location: ep.PlaceName, GameTime: ep.GameEndedAt})
}

// memoryByEpisode: their memory of this episode, if they have one.
func memoryByEpisode(key, epID string) *Memory {
	if epID == "" {
		return nil
	}
	memMu.Lock()
	defer memMu.Unlock()
	for _, m := range memories[key] {
		if m.EpisodeID == epID && m.Invalid == "" {
			return m
		}
	}
	return nil
}

// experienceForNPC / experienceParticipants / experienceFactsFor: reading back.
func experienceForNPC(key, epID string) (PersonalExperience, bool) {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	if p := personalLocked(key, epID); p != nil {
		return *p, true
	}
	return PersonalExperience{}, false
}

func experienceParticipants(epID string) []PersonalExperience {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	var out []PersonalExperience
	for _, l := range expStore.Personal {
		for _, p := range l {
			if p.EpisodeID == epID {
				out = append(out, *p)
			}
		}
	}
	return out
}

// experienceFactsFor: the facts of the episode this person could know: all of them for someone who was there, the
// ones told for someone who was told.
func experienceFactsFor(key, epID string) []ExperienceFact {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	p := personalLocked(key, epID)
	ep := expStore.Episodes[epID]
	if p == nil || ep == nil {
		return nil
	}
	if len(p.KnownFactIDs) == 0 {
		return append([]ExperienceFact{}, ep.Facts...)
	}
	known := map[string]bool{}
	for _, id := range p.KnownFactIDs {
		known[id] = true
	}
	var out []ExperienceFact
	for _, f := range ep.Facts {
		if known[f.ID] {
			out = append(out, f)
		}
	}
	return out
}

// episodesOf: their experiences with the episode, newest first (copies).
func episodesOf(key string) []struct {
	E ExperienceEpisode
	P PersonalExperience
} {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	var out []struct {
		E ExperienceEpisode
		P PersonalExperience
	}
	for _, p := range expStore.Personal[key] {
		if e := expStore.Episodes[p.EpisodeID]; e != nil {
			out = append(out, struct {
				E ExperienceEpisode
				P PersonalExperience
			}{*e, *p})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].E.EndedAt.After(out[j].E.EndedAt) })
	return out
}

// sharedEpisodesBetween: what both lived through (both there, not told).
func sharedEpisodesBetween(a, b string) []ExperienceEpisode {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	mine := map[string]bool{}
	for _, p := range expStore.Personal[a] {
		if p.Perception != "told_later" {
			mine[p.EpisodeID] = true
		}
	}
	var out []ExperienceEpisode
	for _, p := range expStore.Personal[b] {
		if p.Perception != "told_later" && mine[p.EpisodeID] {
			if e := expStore.Episodes[p.EpisodeID]; e != nil {
				out = append(out, *e)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].EndedAt.After(out[j].EndedAt) })
	return out
}

func experienceKnownByBoth(epID, a, b string) bool {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	return personalLocked(a, epID) != nil && personalLocked(b, epID) != nil
}

func experienceKnownByOne(epID, a, b string) bool {
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	return (personalLocked(a, epID) != nil) != (personalLocked(b, epID) != nil)
}

// reportExperience: someone told key about an episode (from source): a reported experience (never firsthand),
// as confident as the teller is reliable.
func reportExperience(key, epID, source string, reliability float64) {
	expMu.Lock()
	loadExperiencesLocked()
	ep := expStore.Episodes[epID]
	if ep == nil || personalLocked(key, epID) != nil {
		expMu.Unlock()
		return
	}
	expMu.Unlock()
	commitEpisode(ep, []PersonalExperience{{NPCKey: key, Role: "told", Perception: "told_later", Source: source, Confidence: unit(reliability)}})
}

// ---------------------------------------------------------------- words

func unit(f float64) float64 { return max(0, min(1, f)) }

func expLog(kind, text string) {
	if C().ExpDebug || kind == "experience" {
		docWrite(kind, text)
	}
}

// personalSummary: their memory of it, from where they were (deterministic: the facts, their part, how it hit
// them). The player is named; other people only by what they were to them.
func personalSummary(ep ExperienceEpisode, pe PersonalExperience, n NPC, ap ExperienceAppraisal) string {
	if ep.Summary == "" {
		return ""
	}
	var b strings.Builder
	switch pe.Perception {
	case "told_later":
		fmt.Fprintf(&b, "You heard from %s: %s", firstNonEmpty(npcName(pe.Source), "someone"), ep.Summary)
	case "overheard":
		fmt.Fprintf(&b, "You heard it nearby (you didn't see who did what): %s", ep.Summary)
	case "passenger":
		fmt.Fprintf(&b, "You were riding with them: %s", ep.Summary)
	default:
		b.WriteString(ep.Summary)
	}
	if ap.SubjectiveMeaning != "" {
		b.WriteString(" " + ap.SubjectiveMeaning)
	}
	return strings.TrimSpace(b.String())
}

// processStart: when this run began (the numeric event IDs before it were another run's).
var processStart = time.Now()
