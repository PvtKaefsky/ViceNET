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
		// (2.5.5) who they are, settled now: a ped handle reused later never turns into someone else's experience
		if k := memKey(id); k != "" {
			p.NPCKey = k
			if n := npcSnapshot(k); n.UUID != "" {
				p.NPCUUID = n.UUID
			}
		}
		out = append(out, p)
	}
	evIn := int64(0)
	if e.X == s.Player.X && e.Y == s.Player.Y {
		evIn = s.Player.Interior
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
		// (2.5.5) walls and car doors: inside a different place than it happened (or the other way round) they
		// perceive it only right beside it; in a car that isn't where it happened, at most they hear it
		sameSpace := noPos || intOf(p) == evIn || d <= 8
		inOtherCar := p.Veh && !p.Inpv && d > 12
		switch {
		case p.Inpv && s.Player.Veh && (containsStr(e.Actors, "player") || noPos):
			pr.Role, pr.Perception, pr.Confidence = "passenger", "passenger", 1
		case !sameSpace:
			continue
		case wit[p.ID] || (d <= 25 && !inOtherCar && (noPos || seesSpot(p, e.X, e.Y, evIn))):
			pr.Perception = "direct_witness"
		case inOtherCar && d > r*0.5:
			continue // too far to hear through a car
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
		if p.NPCKey == npcKey || (p.NPCKey == "" && (p.Entity == npcKey || memKey(p.Entity) == npcKey)) { // (2.5.5) the identity captured then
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
	// (2.5.5) what it was, beyond its category: the semantic dimensions and themes it carries (deterministic)
	Dimensions ExperienceDimensions `json:"dimensions,omitempty"`
	Themes     []string             `json:"themes,omitempty"`
	Routine    bool                 `json:"routine,omitempty"`   // ordinary (kept as an aggregate, not a story)
	Count      int                  `json:"count,omitempty"`     // an aggregate: how many times
	SourceIDs  []string             `json:"sourceIds,omitempty"` // the activity, situation, offer, quest or meeting it came from (correlation)
	Speech     []SpeechAct          `json:"speech,omitempty"`    // a conversation: the acts in it (said, not claimed facts)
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
	// (2.5.5) how it was for them (their own appraisal), and what they were told and by whom
	Appraisal      *ExperienceAppraisal `json:"appraisal,omitempty"`
	AppliedVersion int                  `json:"appliedVersion,omitempty"` // the episode version its effects were applied for
	ReportedAt     time.Time            `json:"reportedAt,omitempty"`
	KnewBefore     bool                 `json:"knewBefore,omitempty"`   // told something they partly saw themselves
	FactsUnknown   bool                 `json:"factsUnknown,omitempty"` // told without specifics: none of the episode's facts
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
	// (2.5.5)
	Autobio   map[string]*AutobiographicalState          `json:"autobiography,omitempty"`
	Assoc     map[string]map[string]*PersonalAssociation `json:"associations,omitempty"` // NPC key -> "type|id|theme"
	Worldview map[string]map[string]*WorldviewBelief     `json:"worldview,omitempty"`
	Concerns  map[string][]*ExperienceConcern            `json:"concerns,omitempty"`
	Expect    map[string][]*SocialCommitment             `json:"commitments,omitempty"` // NPC key -> open expectations
	Revision  int64                                      `json:"revision"`
	IDMap     map[string]string                          `json:"idMap,omitempty"` // old record key -> current (identity migration)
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
	if b, err := readSave(p); err == nil {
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
	if st.Autobio == nil {
		st.Autobio = map[string]*AutobiographicalState{}
	}
	for _, a := range st.Autobio { // saved without its themes when it had none, so nil once read: the next theme would end the program
		if a != nil && a.RecurringThemes == nil {
			a.RecurringThemes = map[string]float64{}
		}
	}
	if st.Assoc == nil {
		st.Assoc = map[string]map[string]*PersonalAssociation{}
	}
	if st.Worldview == nil {
		st.Worldview = map[string]map[string]*WorldviewBelief{}
	}
	if st.Concerns == nil {
		st.Concerns = map[string][]*ExperienceConcern{}
	}
	if st.Expect == nil {
		st.Expect = map[string][]*SocialCommitment{}
	}
	if st.IDMap == nil {
		st.IDMap = map[string]string{}
	}
	if st.Version < 2 {
		st.Version = 2 // (2.5.5) the generalized layer: everything before is kept as it was
	}
}

// saveExperiencesLocked: soon (a few seconds), not on every change; written whole, then renamed over the old.
// (2.5.5) Every change bumps a revision: a write only clears the dirty mark if nothing changed while it was being
// written (a change during a save is never lost).
func saveExperiencesLocked() {
	expDirty = true
	expRevision++
	if expStore != nil {
		expStore.Revision = expRevision
	}
	if expTimer == nil {
		expTimer = time.AfterFunc(4*time.Second, flushExperienceState)
	}
}

var (
	expRevision  int64
	expWriteMu   sync.Mutex // one writer at a time (each with its own temp file)
	expFlushHook func()     // tests: runs between the copy and the write
)

// flushExperienceState: written now. The dirty mark stays when writing fails, or when something changed while
// it was written; a write for a save chain that's no longer the current one is never done.
func flushExperienceState() {
	expWriteMu.Lock()
	defer expWriteMu.Unlock()
	expMu.Lock()
	expTimer = nil
	if expStore == nil || !expDirty {
		expMu.Unlock()
		return
	}
	b, err := json.MarshalIndent(expStore, "", " ")
	p, rev := expPath, expRevision
	expMu.Unlock()
	if err != nil {
		return
	}
	if expFlushHook != nil {
		expFlushHook()
	}
	if p != expFile() {
		return // the chain changed since: this state was flushed (or dropped) at the switch
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	f, err := os.CreateTemp(filepath.Dir(p), "experiences-*.tmp")
	if err != nil {
		return
	}
	tmp := f.Name()
	_, werr := f.Write(b)
	if werr == nil {
		werr = f.Sync() // savesafe.go
	}
	f.Close()
	if werr != nil || renameOver(tmp, p) != nil {
		os.Remove(tmp)
		return // kept dirty: tried again on the next change or flush
	}
	expMu.Lock()
	if expPath == p && expRevision == rev {
		expDirty = false
	} else if expPath == p && expTimer == nil {
		expTimer = time.AfterFunc(4*time.Second, flushExperienceState) // changed meanwhile: written again soon
	}
	expMu.Unlock()
}

// flushExperienceStateForChain (2.5.5): before a save chain switch or a shutdown: what's in memory is written
// to its own chain's file now, then the runtime state is dropped (the next read loads the new chain's).
func flushExperienceStateForChain() {
	flushExperienceState()
	expMu.Lock()
	if expTimer != nil {
		expTimer.Stop()
		expTimer = nil
	}
	expMu.Unlock()
	resetExperienceRuntime()
	resetExperienceTransient()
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
	delete(expStore.Assoc, key) // (2.5.5)
	delete(expStore.Worldview, key)
	delete(expStore.Autobio, key)
	delete(expStore.Concerns, key)
	delete(expStore.Expect, key)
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
	if ep.Version == 0 {
		ep.Version = 1
	}
	expMu.Lock()
	loadExperiencesLocked()
	if old := expStore.Episodes[ep.ID]; old != nil && old.Version >= ep.Version {
		ep.Version = old.Version // the same episode again (processed twice): no new version, no double effects
	}
	stored := copyEpisode(ep) // (2.5.5) the store keeps its own copy: nothing shared with the caller's goroutine
	expStore.Episodes[ep.ID] = &stored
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
			expStore.Personal[pe.NPCKey] = retainPersonalLocked(pe.NPCKey, l, 300) // (2.5.5) the least significant go, not the oldest
		}
		fresh = append(fresh, c)
	}
	saveExperiencesLocked()
	epc := copyEpisode(ep)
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
	// (2.5.5) an episode someone still holds (or that supports a belief, a milestone, a concern) is never pruned
	held := protectedEpisodesLocked()
	for _, l := range expStore.Personal {
		for _, p := range l {
			held[p.EpisodeID] = true
		}
	}
	var l []*ExperienceEpisode
	for _, e := range expStore.Episodes {
		if !held[e.ID] {
			l = append(l, e)
		}
	}
	sort.Slice(l, func(i, j int) bool {
		if l[i].Importance != l[j].Importance {
			return l[i].Importance < l[j].Importance
		}
		return l[i].EndedAt.Before(l[j].EndedAt)
	})
	over := len(expStore.Episodes) - 3500
	for i := 0; i < over && i < len(l); i++ {
		delete(expStore.Episodes, l[i].ID)
	}
}

// protectedEpisodesLocked (2.5.5): episodes that must stay: evidence for beliefs, worldview, associations,
// development, milestones, chapters, open concerns.
func protectedEpisodesLocked() map[string]bool {
	p := map[string]bool{}
	for _, m := range expStore.Beliefs {
		for _, b := range m {
			for _, id := range b.EvidenceEpisodeIDs {
				p[id] = true
			}
		}
	}
	for _, m := range expStore.Worldview {
		for _, b := range m {
			for _, id := range b.EvidenceIDs {
				p[id] = true
			}
		}
	}
	for _, d := range expStore.Development {
		for _, id := range d.SupportingEpisodes {
			p[id] = true
		}
	}
	for _, a := range expStore.Autobio {
		for _, m := range a.PersonalMilestones {
			p[m.EpisodeID] = true
		}
		for _, ch := range a.LifeChapters {
			for _, id := range ch.EpisodeIDs {
				p[id] = true
			}
		}
		for _, id := range a.SignificantEpisodes {
			p[id] = true
		}
	}
	for _, l := range expStore.Concerns {
		for _, c := range l {
			if !c.Resolved {
				for _, id := range c.SupportingEpisodes {
					p[id] = true
				}
			}
		}
	}
	return p
}

// retainPersonalLocked (2.5.5): a person's experiences trimmed to n: protected ones (milestones, losses, defining
// moments, evidence, concerns) stay; of the rest, the ordinary go first, then the least significant, then the
// oldest. Routine repeats are already aggregates.
func retainPersonalLocked(key string, l []*PersonalExperience, n int) []*PersonalExperience {
	prot := protectedEpisodesLocked()
	type sc struct {
		p *PersonalExperience
		s float64
	}
	var all []sc
	for _, p := range l {
		v := p.PersonalImportance
		if prot[p.EpisodeID] {
			v += 10
		}
		if e := expStore.Episodes[p.EpisodeID]; e != nil {
			if e.Routine {
				v -= 0.2
			}
			v += 0.0001 * float64(e.EndedAt.Unix()%100000) / 100000 // newer a hair ahead on ties
		}
		all = append(all, sc{p, v})
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].s > all[j].s })
	if len(all) > n {
		all = all[:n]
	}
	out := make([]*PersonalExperience, 0, len(all))
	for _, x := range all {
		out = append(out, x.p)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].FirstKnownAt.Before(out[j].FirstKnownAt) })
	return out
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
	if pe.MemoryID != 0 && linkCanonicalMemory(n.Key, pe.MemoryID, ep.ID) {
		mid = pe.MemoryID // (2.5.5) an existing memory of it (a Fight Summary) is the canonical one: no second memory
	} else if text != "" && C().MemorySummaries {
		m := upsertEpisodeMemory(n.Key, ep, pe, text, imp, dominantExperienceEmotion(ap))
		if m != nil {
			mid = m.ID
		}
	}
	expMu.Lock()
	loadExperiencesLocked()
	if p := personalLocked(n.Key, ep.ID); p != nil {
		p.SubjectiveMeaning, p.Emotion, p.EmotionalImpact, p.PersonalImportance = ap.SubjectiveMeaning, dominantExperienceEmotion(ap), ap.Significance, imp
		p.AppraisalVersion, p.MemoryID = 2, mid
		apc := ap
		p.Appraisal = &apc
		p.AppliedVersion = ep.Version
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
	subj := experienceSubjectFor(ep, pe)
	// (2.5.5) what it leaves beyond the moment: associations, their life story, broader attitudes, concerns
	updatePersonalAssociations(n.Key, ep, ap, pe)
	if pe.Perception != "told_later" {
		updateAutobiography(n.Key, ep, ap)
		updateWorldviewFromExperiences(n.Key, ep, ap, subj)
		updatePersonalConcerns(n.Key, deriveExperienceConcern(n.Key, ep, ap, subj))
	}
	if C().ExpDeferredReactions && ap.Significance >= 0.45 && pe.Perception != "told_later" && !ep.Routine {
		enqueueExperienceReaction(n.Key, ep, ap)
	}
}

// reviseExperienceEpisode (2.5.5): an episode amended (more facts, a known outcome): its facts replaced, each
// person's memory of it brought up to date (their own appraisal kept per person), and effects never applied twice.
func reviseExperienceEpisode(ep *ExperienceEpisode) {
	if ep == nil || ep.ID == "" {
		return
	}
	expMu.Lock()
	loadExperiencesLocked()
	old := expStore.Episodes[ep.ID]
	if old == nil {
		expMu.Unlock()
		return
	}
	ep.Version = old.Version + 1
	cp := copyEpisode(ep)
	expStore.Episodes[ep.ID] = &cp
	var people []PersonalExperience
	for _, l := range expStore.Personal {
		for _, p := range l {
			if p.EpisodeID == ep.ID {
				people = append(people, *p)
			}
		}
	}
	saveExperiencesLocked()
	expMu.Unlock()
	reconcilePersonalExperience(cp, people)
}

// reconcilePersonalExperience: each person's memory and appraisal of the revised episode (effects keyed by the
// episode, so learning and development don't count twice).
func reconcilePersonalExperience(ep ExperienceEpisode, people []PersonalExperience) {
	for _, pe := range people {
		n, ok := personaByKey(pe.NPCKey)
		if !ok {
			continue
		}
		ap := appraiseExperience(n, ep, pe)
		text := personalSummary(ep, pe, n, ap)
		if text != "" {
			upsertEpisodeMemory(n.Key, ep, pe, text, unit(0.35+0.55*ap.Significance), dominantExperienceEmotion(ap))
		}
		expMu.Lock()
		if p := personalLocked(n.Key, ep.ID); p != nil {
			apc := ap
			p.Appraisal, p.AppliedVersion = &apc, ep.Version
			p.SubjectiveMeaning, p.Emotion = ap.SubjectiveMeaning, dominantExperienceEmotion(ap)
		}
		saveExperiencesLocked()
		expMu.Unlock()
	}
}

// copyEpisode (2.5.5): a deep copy (facts, maps and slices): asynchronous work never shares them.
func copyEpisode(e *ExperienceEpisode) ExperienceEpisode {
	c := *e
	c.OccurrenceIDs = append([]string(nil), e.OccurrenceIDs...)
	c.ActorKeys = append([]string(nil), e.ActorKeys...)
	c.Facts = append([]ExperienceFact(nil), e.Facts...)
	for i := range c.Facts {
		c.Facts[i].WitnessKeys = append([]string(nil), e.Facts[i].WitnessKeys...)
	}
	c.Themes = append([]string(nil), e.Themes...)
	c.SourceIDs = append([]string(nil), e.SourceIDs...)
	c.Speech = append([]SpeechAct(nil), e.Speech...)
	c.ParticipantRoles = map[string]string{}
	for k, v := range e.ParticipantRoles {
		c.ParticipantRoles[k] = v
	}
	c.Factors = map[string]bool{}
	for k, v := range e.Factors {
		c.Factors[k] = v
	}
	return c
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
	if p.FactsUnknown || (p.Perception == "told_later" && len(p.KnownFactIDs) == 0) {
		return nil // (2.5.5) told without specifics: nothing of it is known (never the whole episode by default)
	}
	if len(p.KnownFactIDs) == 0 {
		var out []ExperienceFact
		for _, f := range ep.Facts {
			// a fact only some saw (its witnesses listed): only theirs, unless they were in the middle of it
			if len(f.WitnessKeys) > 0 && !containsStr(f.WitnessKeys, key) && p.Perception != "participant" && p.Role != "participant" {
				continue
			}
			out = append(out, f)
		}
		return out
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
	communicateExperienceFacts(source, key, epID, nil, reliability)
}

// communicateExperienceFacts (2.5.5): teller tells listener about an episode: only facts the teller knows (factIDs
// narrows it further; nil: all the teller knows). The listener gets reported knowledge (never firsthand), with the
// source, the facts actually told, how sure they can be and when; someone who partly saw it themselves keeps their
// own perception and just learns the new facts.
func communicateExperienceFacts(teller, listener, epID string, factIDs []string, reliability float64) {
	tk := teller
	known := experienceFactsFor(tk, epID)
	if tk == "" || len(known) == 0 {
		return // they can't tell what they don't know
	}
	var ids []string
	for _, f := range known {
		if factIDs == nil || containsStr(factIDs, f.ID) {
			ids = append(ids, f.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	recordReportedKnowledge(listener, epID, teller, ids, reliability)
}

// recordReportedKnowledge: the listener's side of it.
func recordReportedKnowledge(listener, epID, source string, factIDs []string, reliability float64) {
	expMu.Lock()
	loadExperiencesLocked()
	ep := expStore.Episodes[epID]
	if ep == nil {
		expMu.Unlock()
		return
	}
	if p := personalLocked(listener, epID); p != nil {
		if p.Perception != "told_later" { // they were there: their own perception stays; they learn what they didn't see
			p.KnewBefore = true
			if len(p.KnownFactIDs) > 0 {
				for _, id := range factIDs {
					if !containsStr(p.KnownFactIDs, id) {
						p.KnownFactIDs = append(p.KnownFactIDs, id)
					}
				}
			}
		} else {
			for _, id := range factIDs {
				if !containsStr(p.KnownFactIDs, id) {
					p.KnownFactIDs = append(p.KnownFactIDs, id)
				}
			}
			p.FactsUnknown = false
		}
		saveExperiencesLocked()
		expMu.Unlock()
		return
	}
	epc := copyEpisode(ep)
	expMu.Unlock()
	commitEpisode(&epc, []PersonalExperience{{NPCKey: listener, Role: "told", Perception: "told_later", Source: source, Confidence: unit(reliability),
		KnownFactIDs: append([]string(nil), factIDs...), ReportedAt: time.Now()}})
}

// knownExperienceFactsIntersection: the facts both know (what they can talk about as shared knowledge).
func knownExperienceFactsIntersection(epID, a, b string) []ExperienceFact {
	fb := map[string]bool{}
	for _, f := range experienceFactsFor(b, epID) {
		fb[f.ID] = true
	}
	var out []ExperienceFact
	for _, f := range experienceFactsFor(a, epID) {
		if fb[f.ID] {
			out = append(out, f)
		}
	}
	return out
}

// renderPersonalExperienceSummary: their account of it from only what they know.
func renderPersonalExperienceSummary(key, epID string) string {
	pe, ok := experienceForNPC(key, epID)
	if !ok {
		return ""
	}
	fs := experienceFactsFor(key, epID)
	if len(fs) == 0 {
		return ""
	}
	var l []string
	for _, f := range fs {
		t := f.Text
		if f.Confidence < 0.8 {
			t = "probably " + t
		}
		l = append(l, strings.TrimSuffix(t, "."))
	}
	lead := ""
	if pe.Perception == "told_later" {
		lead = "From what " + firstNonEmpty(speakerWords(pe.Source), "someone") + " told you: "
	}
	return lead + strings.Join(l, "; ") + "."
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
		told := ep.Summary
		if len(pe.KnownFactIDs) > 0 && len(pe.KnownFactIDs) < len(ep.Facts) { // (2.5.5) only what they were told
			var l []string
			for _, f := range ep.Facts {
				if containsStr(pe.KnownFactIDs, f.ID) {
					l = append(l, strings.TrimSuffix(f.Text, "."))
				}
			}
			told = strings.Join(l, "; ") + "."
		}
		fmt.Fprintf(&b, "You heard from %s (you weren't there): %s", firstNonEmpty(speakerWords(pe.Source), "someone"), told)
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

// linkCanonicalMemory (2.5.5): an existing memory becomes the episode's (its EpisodeID set).
func linkCanonicalMemory(key string, id int64, epID string) bool {
	memMu.Lock()
	defer memMu.Unlock()
	for _, m := range memories[key] {
		if m.ID == id {
			if m.EpisodeID == "" {
				m.EpisodeID = epID
				memDirty = true
			}
			return true
		}
	}
	return false
}

// rollbackExperiences (2.5.5): an earlier save loaded and "what hasn't happened yet" wiped: the episodes after cut
// go, and everything derived from experiences (beliefs, development, associations, worldview, life story,
// concerns, commitments, feelings) is rebuilt from the ones that remain, from each person's stored appraisal (no
// new memories, no AI call).
func rollbackExperiences(cut time.Time) {
	expMu.Lock()
	loadExperiencesLocked()
	for id, e := range expStore.Episodes {
		if e.EndedAt.After(cut) {
			delete(expStore.Episodes, id)
		}
	}
	var replay []expReplay
	for k, l := range expStore.Personal {
		keep := l[:0]
		for _, p := range l {
			if e := expStore.Episodes[p.EpisodeID]; e != nil {
				keep = append(keep, p)
				replay = append(replay, expReplay{k, *p, copyEpisode(e)})
			}
		}
		expStore.Personal[k] = keep
	}
	expStore.Beliefs = map[string]map[string]*LearnedBelief{}
	expStore.Affect = map[string]*ExperienceAffectState{}
	expStore.Development = map[string]*PersonalityDevelopment{}
	expStore.Assoc = map[string]map[string]*PersonalAssociation{}
	expStore.Worldview = map[string]map[string]*WorldviewBelief{}
	expStore.Autobio = map[string]*AutobiographicalState{}
	expStore.Concerns = map[string][]*ExperienceConcern{}
	for k, l := range expStore.Expect {
		keep := l[:0]
		for _, c := range l {
			if !c.CreatedAt.After(cut) {
				if c.Resolved != "" {
					c.Resolved = "" // resolved after the cut: open again
				}
				keep = append(keep, c)
			}
		}
		expStore.Expect[k] = keep
	}
	keepPending := expStore.Pending[:0]
	for _, p := range expStore.Pending {
		if !p.CreatedAt.After(cut) {
			keepPending = append(keepPending, p)
		}
	}
	expStore.Pending = keepPending
	expStore.Applied = map[string]bool{}
	saveExperiencesLocked()
	expMu.Unlock()
	reconcileExperienceEffects(replay)
}

// reconcileExperienceEffects: the derived state replayed from experiences, in the order they happened.
type expReplay struct {
	key string
	p   PersonalExperience
	e   ExperienceEpisode
}

func reconcileExperienceEffects(items []expReplay) {
	sort.Slice(items, func(i, j int) bool { return items[i].e.EndedAt.Before(items[j].e.EndedAt) })
	for _, it := range items {
		n, ok := personaByKey(it.key)
		if !ok {
			continue
		}
		ap := ExperienceAppraisal{EpisodeID: it.e.ID, NPCKey: it.key, Significance: it.p.EmotionalImpact}
		if it.p.Appraisal != nil {
			ap = *it.p.Appraisal
		}
		if C().ExpLearning {
			learnFromExperience(it.key, it.e, it.p)
		}
		if C().ExpDevelopment {
			updatePersonalityDevelopment(n, it.e, ap)
		}
		updatePersonalAssociations(it.key, it.e, ap, it.p)
		if it.p.Perception != "told_later" {
			updateAutobiography(it.key, it.e, ap)
			updateWorldviewFromExperiences(it.key, it.e, ap, experienceSubjectFor(it.e, it.p))
		}
	}
}

// rekeyExperienceIdentity (2.5.5): someone's record key changed (an identity merge or migration): their
// experiences, beliefs, feelings, development, associations, life story, concerns and commitments follow them,
// and what others believe about them is moved to the new key. The old key is remembered (IDMap).
func rekeyExperienceIdentity(oldKey, newKey string) {
	if oldKey == "" || newKey == "" || oldKey == newKey {
		return
	}
	expMu.Lock()
	defer expMu.Unlock()
	loadExperiencesLocked()
	if l := expStore.Personal[oldKey]; len(l) > 0 {
		for _, p := range l {
			p.NPCKey = newKey
		}
		expStore.Personal[newKey] = append(expStore.Personal[newKey], l...)
		delete(expStore.Personal, oldKey)
	}
	move := func(m any) {
		switch mm := m.(type) {
		case map[string]map[string]*LearnedBelief:
			if v, ok := mm[oldKey]; ok {
				mm[newKey] = v
				delete(mm, oldKey)
			}
		case map[string]*ExperienceAffectState:
			if v, ok := mm[oldKey]; ok {
				mm[newKey] = v
				delete(mm, oldKey)
			}
		case map[string]*PersonalityDevelopment:
			if v, ok := mm[oldKey]; ok {
				mm[newKey] = v
				delete(mm, oldKey)
			}
		case map[string]map[string]*PersonalAssociation:
			if v, ok := mm[oldKey]; ok {
				mm[newKey] = v
				delete(mm, oldKey)
			}
		case map[string]map[string]*WorldviewBelief:
			if v, ok := mm[oldKey]; ok {
				mm[newKey] = v
				delete(mm, oldKey)
			}
		case map[string]*AutobiographicalState:
			if v, ok := mm[oldKey]; ok {
				mm[newKey] = v
				delete(mm, oldKey)
			}
		case map[string][]*ExperienceConcern:
			if v, ok := mm[oldKey]; ok {
				mm[newKey] = v
				delete(mm, oldKey)
			}
		case map[string][]*SocialCommitment:
			if v, ok := mm[oldKey]; ok {
				mm[newKey] = v
				delete(mm, oldKey)
			}
		}
	}
	move(expStore.Beliefs)
	move(expStore.Affect)
	move(expStore.Development)
	move(expStore.Assoc)
	move(expStore.Worldview)
	move(expStore.Autobio)
	move(expStore.Concerns)
	move(expStore.Expect)
	// what others hold about them: beliefs keyed "subject|dimension", episodes' actors
	for _, m := range expStore.Beliefs {
		for k, b := range m {
			if b.SubjectKey == oldKey {
				b.SubjectKey = newKey
				delete(m, k)
				m[newKey+"|"+b.Dimension] = b
			}
		}
	}
	for _, e := range expStore.Episodes {
		for i, a := range e.ActorKeys {
			if a == oldKey {
				e.ActorKeys[i] = newKey
			}
		}
		if r, ok := e.ParticipantRoles[oldKey]; ok {
			e.ParticipantRoles[newKey] = r
			delete(e.ParticipantRoles, oldKey)
		}
		if e.Subject == oldKey {
			e.Subject = newKey
		}
	}
	expStore.IDMap[oldKey] = newKey
	saveExperiencesLocked()
}
