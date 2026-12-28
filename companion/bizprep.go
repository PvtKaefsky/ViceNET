package main

// (2.2.67) A business visit's endings are ready before you decide. You agreed to a deal, were told their marketing
// director would meet you that night, and nothing came of it: the follow-up was only ever made when the visitors had come
// for YOU (they'd come for Brandi), and only after you'd decided, with nobody told when it couldn't be made.
//
// Now, while they walk up, every ending that leads somewhere gets its mission written, checked by the quest system
// and kept as a draft. When the visit is decided, that ending's mission starts at once, or waits for the time it names
// ("later that night"); the others are called off and the people made for them removed. If one couldn't be written
// it's tried again then, and if that fails too you're told, and can try again from the Intel Engine page. Each one
// can be looked at there, as the quest system has it.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// bizPrep: one ending's follow-up mission.
type bizPrep struct {
	Outcome  string         `json:"outcome"` // accept | refuse
	Plan     string         `json:"plan"`    // what the visit's plan says comes next
	State    string         `json:"state"`   // preparing | ready | scheduled | started | offered | dropped | failed
	Error    string         `json:"error,omitempty"`
	QuestID  string         `json:"questId,omitempty"`
	When     string         `json:"when,omitempty"` // the game time it's for
	Tries    int            `json:"tries"`
	Why      string         `json:"why,omitempty"`
	Checked  string         `json:"checked,omitempty"`
	Payload  map[string]any `json:"payload,omitempty"` // the mission as the quest system has it
	people   []string
	view     map[string]any // as it was when it was thrown away
	leader   string
	done     chan struct{}
	StartsAt int64 `json:"startsAtGameMinute,omitempty"`
}

var (
	bizPrepMu sync.Mutex
	prepSweep sync.Once
)

// bizEndings (2.2.69): the endings a follow-up mission can come of: agreed, refused, put off without an answer.
var bizEndings = []string{"accept", "refuse", "end"}

// followStart: the time a follow-up names, as the game minute it falls on (0: now, or no time named).
var (
	followClockRe = regexp.MustCompile(`(?i)\b(?:at|by|around|about|for) (\d{1,2}(?::\d{2})?\s*(?:a\.?m\.?|p\.?m\.?)|\d{1,2}:\d{2}|noon|midnight)`)
	followDaysRe  = regexp.MustCompile(`(?i)\b(in (a couple of|a few|two|three|\d+) days|next week|this weekend|over the weekend)\b`)
	followNightRe = regexp.MustCompile(`(?i)\b(tonight|(that|the same|this) (night|evening)|later (that |this |the same )?(night|evening)|after dark)\b`)
	followLaterRe = regexp.MustCompile(`(?i)\b(later (today|that day|the same day|on)?|in a (while|bit)|this afternoon|that afternoon)\b`)
)

func followMinutes(text string, h, m int) int {
	now := h*60 + m
	at := func(target int, tomorrow bool) int {
		d := (target - now + 1440) % 1440
		if tomorrow && target >= now {
			d += 1440
		}
		return d
	}
	low := strings.ToLower(answTime(text))
	tomorrow := regexp.MustCompile(`\b(tomorrow|the next (day|morning|night|evening)|next (morning|day))\b`).MatchString(low)
	if mm := followClockRe.FindStringSubmatch(low); mm != nil {
		w := mm[1]
		if tomorrow {
			w += " tomorrow"
		} else if followNightRe.MatchString(low) {
			w += " tonight"
		}
		if d, ok := hangoutMinutesUntil(w, h, m); ok {
			return d
		}
	}
	if hgInRe.MatchString(low) {
		if d, ok := hangoutMinutesUntil(low, h, m); ok && d > 0 {
			return d
		}
	}
	switch {
	case followDaysRe.MatchString(low): // days away: the day after tomorrow at most, so it isn't forgotten
		return at(12*60, false) + 1440
	case tomorrow && (strings.Contains(low, "night") || strings.Contains(low, "evening")):
		return at(21*60, true)
	case tomorrow && strings.Contains(low, "morning"):
		return at(10*60, true)
	case tomorrow:
		return at(12*60, true)
	case followNightRe.MatchString(low):
		if now >= 20*60 || now < 4*60 { // it is that night already
			return 60
		}
		return at(21*60, false)
	case followLaterRe.MatchString(low):
		return 120
	}
	return 0
}

func followStart(text string) int64 {
	s := currentWorld()
	gm, ok := gameMinuteNow()
	if s == nil || !ok {
		return 0
	}
	if d := followMinutes(text, s.Clock.H, s.Clock.M); d > hgLead {
		return gm + int64(d)
	}
	return 0
}

func (ev *bizEvent) prep(outcome string) *bizPrep {
	bizPrepMu.Lock()
	defer bizPrepMu.Unlock()
	return ev.preps[outcome]
}

func prepSet(p *bizPrep, f func()) {
	bizPrepMu.Lock()
	f()
	bizPrepMu.Unlock()
	storyDirty.Store(true)
}

func prepFollowUpsOn() bool {
	p := intelPlugin()
	return C().QuestsEnabled && (p == nil || p.on("prepare_followups"))
}

// bizFollowable: the endings of this visit that lead to a mission.
func bizFollowable(ev *bizEvent) []string {
	var out []string
	for _, id := range bizEndings {
		if bizFollowFor(ev, id) != "" && !(id == "refuse" && ev.IfNoDo == "attack") {
			out = append(out, id)
		}
	}
	return out
}

// prepareBizFollowUps: the missions of every ending, written now. The likelier ending first.
func prepareBizFollowUps(ev *bizEvent) {
	if ev == nil || !prepFollowUpsOn() {
		return
	}
	prepSweep.Do(dropOldPreps)
	l := bizFollowable(ev)
	if len(l) == 0 {
		return
	}
	adopted := bizAdoptPlanPreps(ev) // (2.2.69) made when the visit was planned
	bizPrepMu.Lock()
	if ev.preps == nil {
		ev.preps = map[string]*bizPrep{}
	}
	var todo []string
	for _, id := range l {
		if ev.preps[id] == nil {
			ev.preps[id] = &bizPrep{Outcome: id, Plan: bizFollowFor(ev, id), State: "preparing", done: make(chan struct{})}
			todo = append(todo, id)
		}
	}
	bizPrepMu.Unlock()
	if adopted > 0 {
		docWrite("intel", fmt.Sprintf("%s: %d follow-up mission(s) made when the visit was planned are this visit's", ev.UID, adopted))
	}
	go func() {
		for _, id := range todo {
			p := ev.prep(id)
			if ev.Result == nil || ev.Result.Load() == 0 || ev.decided() == id { // decided meanwhile: only what's needed
				waitPlayerFirst(15 * time.Second)
				makeFollowUp(ev, p)
			} else {
				prepSet(p, func() { p.State = "dropped" })
			}
			close(p.done)
		}
	}()
}

// decided: "accept", "refuse" or "" while it's open.
func (ev *bizEvent) decided() string {
	if ev == nil || ev.Result == nil {
		return ""
	}
	return map[int32]string{1: "accept", 2: "refuse"}[ev.Result.Load()]
}

// followCtx (2.2.69): what a follow-up is written from (a visit going on, or one only planned so far).
type followCtx struct {
	UID, Group, Place, Purpose, IfYes, IfNo string
}

// makeFollowUp: one ending's mission as a checked draft.
func makeFollowUp(ev *bizEvent, p *bizPrep) error {
	fail := func(err error) error {
		prepSet(p, func() { p.State, p.Error = "failed", err.Error() })
		docWrite("intel", fmt.Sprintf("%s: the follow-up for %q couldn't be made: %v", ev.UID, p.Outcome, err))
		return err
	}
	prepSet(p, func() { p.State, p.Error, p.Tries = "preparing", "", p.Tries+1 })
	lead := ev.leaderNow()
	waitNPCRecord(lead, 10*time.Second) // (2.2.70) just brought in: once ViceNet has seen them
	was := npcSnapshot(lead)
	if _, err := persistNPC(lead, bizFollowReason); err != nil {
		return fail(fmt.Errorf("%s can't give it (%w)", npcName(lead), err))
	}
	g := npcSnapshot(lead)
	if g.VNID == "" {
		return fail(errors.New(npcName(lead) + " can't be kept"))
	}
	if was.VNID == "" {
		bizPrepMu.Lock()
		ev.kept = append(ev.kept, g.Key)
		bizPrepMu.Unlock()
	}
	return makeFollowUpFor(followCtx{UID: ev.UID, Group: ev.Group, Place: ev.Place, Purpose: ev.Purpose, IfYes: ev.IfYes, IfNo: ev.IfNo}, g, p)
}

// makeFollowUpFor: the mission written from the visit, given by g, kept as a checked draft.
func makeFollowUpFor(cx followCtx, g NPC, p *bizPrep) error {
	fail := func(err error) error {
		prepSet(p, func() { p.State, p.Error = "failed", err.Error() })
		docWrite("intel", fmt.Sprintf("%s: the follow-up for %q couldn't be made: %v", cx.UID, p.Outcome, err))
		return err
	}
	ended := map[string]string{"accept": "agreed: " + cx.IfYes, "refuse": "refused: " + cx.IfNo, "end": "put them off without an answer"}[p.Outcome]
	seed := fmt.Sprintf("%s (%s) came to %s at %s about this: %s. %s %s. What comes of it now: %s", capFirst(cx.Group), g.Name, playerName(), cx.Place, cx.Purpose, playerName(), ended, p.Plan)
	id, shaped := shapedFollowUp(cx, g, p.Plan) // (2.2.70) the usual ones at once
	var err error
	if !shaped {
		id, err = intelQuestShaped(g.Key, &intelShape{FollowUp: true, Prepare: true, Seed: seed})
	}
	if err != nil { // (2.2.70) still made: a meeting with them about it
		docWrite("intel", fmt.Sprintf("%s: IntelEngine couldn't write the %q follow-up (%v): a meeting with %s about it instead", cx.UID, p.Outcome, err, g.Name))
		if id, err = fallbackFollowUp(cx, g, p.Plan); err != nil {
			return fail(err)
		}
	}
	start := followStart(p.Plan)
	questMu.Lock()
	q := questByID[id]
	if q == nil {
		questMu.Unlock()
		return fail(errors.New("the mission is gone"))
	}
	q.StoryID, q.StartGame = cx.UID, start
	saveQuestsLocked()
	c := copyQuest(q)
	questMu.Unlock()
	prepSet(p, func() {
		p.State, p.QuestID, p.people, p.leader = "ready", id, c.NewPeople, g.Key
		p.StartsAt = start
		p.When = ""
		if start > 0 {
			p.When = gameMinuteClock(start)
		}
		p.Checked = fmt.Sprintf("all %d steps can be tracked in the game, and its people and places exist", len(c.Objectives))
		p.Payload = questPayload(c)
	})
	docWrite("intel", fmt.Sprintf("%s: if you %s, the mission %q (%s, %d steps%s) is ready", cx.UID, p.Outcome, c.Title, id, len(c.Objectives), map[bool]string{true: ", for " + gameMinuteClock(start), false: ""}[start > 0]))
	return nil
}

const bizFollowReason = "a business visit's follow-up job"

// questPayload: a mission as the quest system has it, for looking at.
func questPayload(q Quest) map[string]any {
	b, _ := json.Marshal(q)
	m := map[string]any{}
	_ = json.Unmarshal(b, &m)
	for _, k := range []string{"history", "createdAt", "offeredAt", "decidedAt", "startedAt", "endedAt"} {
		delete(m, k)
	}
	return m
}

// startFollowUp: the ending that was chosen: its mission starts, or waits for its time. The same way every quest is
// accepted (your mission limit and the giver still being alive count).
func startFollowUp(ev *bizEvent, p *bizPrep) error {
	bizPrepMu.Lock()
	id, leader := p.QuestID, p.leader
	bizPrepMu.Unlock()
	if n, ok := personaByKey(leader); !ok || n.Deceased {
		dropFollowUp(p, "its giver is gone")
		return errors.New("the one who'd have set it up is dead or gone")
	}
	questMu.Lock()
	q := questByID[id]
	if q == nil || q.Status != QDraft {
		questMu.Unlock()
		return errors.New("the prepared mission is gone")
	}
	if q.StartGame > 0 { // the time is counted from the decision: a long talk moves it, never into the past
		if gm, ok := gameMinuteNow(); ok && q.StartGame < gm+hgLead {
			q.StartGame = followStartLocked(p.Plan, gm)
		}
	}
	q.OfferText = strings.TrimSpace(firstNonEmpty(q.OfferText, q.Summary))
	q.OfferedAt = time.Now()
	q.setStatus(QPending, "what comes of a business visit, agreed in person")
	saveQuestsLocked()
	questMu.Unlock()
	st, err := acceptFollowUp(id)
	if err != nil {
		return err
	}
	c, _ := questCopy(id)
	prepSet(p, func() {
		p.State, p.Error, p.Payload, p.StartsAt, p.When = st, "", questPayload(c), c.StartGame, ""
		if c.StartGame > 0 {
			p.When = gameMinuteClock(c.StartGame)
		}
	})
	addMemory(leader, fmt.Sprintf("After the visit at %s, you set %s up for what comes next: %s%s.", ev.Place, playerName(), c.Title, map[bool]string{true: ", at " + p.When, false: ""}[p.When != ""]))
	docWrite("intel", fmt.Sprintf("%s: what comes of it is the mission %q (%s): %s%s", ev.UID, c.Title, id, st, map[bool]string{true: " for " + p.When, false: ""}[p.When != ""]))
	return nil
}

func followStartLocked(plan string, gm int64) int64 {
	if t := followStart(plan); t > gm {
		return t
	}
	return 0
}

// acceptFollowUp: taken on, as it was agreed face to face: "started", "scheduled", or "offered" when your mission
// limit is reached (it waits for you with them).
func acceptFollowUp(id string) (string, error) {
	_, err := decideQuest(id, "accept", "")
	if err == nil {
		if q, ok := questCopy(id); ok && q.Status == QAccepted {
			return "scheduled", nil
		}
		return "started", nil
	}
	if strings.Contains(err.Error(), "going already") { // your mission limit: it waits as an offer made in person
		c, ok := questCopy(id)
		if !ok {
			return "", err
		}
		ipMu.Lock()
		ipOffers[c.GiverKey] = id
		ipMu.Unlock()
		questNotice(c, "Asked for help", c.Title+" (you have missions going: take it on when you're ready)")
		questEvent("quest_offered", c, string(QDraft), "in person")
		return "offered", nil
	}
	_, _ = cancelQuest(id, "couldn't be started")
	return "", err
}

// dropFollowUp: an ending that didn't happen: its draft is called off, and the people made for it go.
func dropFollowUp(p *bizPrep, why string) {
	bizPrepMu.Lock()
	id, people, st := p.QuestID, p.people, p.State
	if st == "started" || st == "scheduled" || st == "offered" || st == "dropped" {
		bizPrepMu.Unlock()
		return
	}
	p.State, p.people = "dropped", nil
	if st == "failed" {
		p.State = "failed"
	}
	bizPrepMu.Unlock()
	storyDirty.Store(true)
	if q, ok := questCopy(id); ok && q.Status == QDraft {
		bizPrepMu.Lock()
		c := *p
		bizPrepMu.Unlock()
		v := prepView(c)
		delete(v, "questStatus")
		dropDraft(id)
		dropMissionPeople(people)
		bizPrepMu.Lock()
		p.view, p.Why = v, why
		bizPrepMu.Unlock()
	}
}

// dropDraft: a prepared mission nobody will get: out of the quest list altogether (it never was one of yours).
func dropDraft(id string) {
	questMu.Lock()
	if q := questByID[id]; q != nil && q.Status == QDraft {
		delete(questByID, id)
		saveQuestsLocked()
	}
	questMu.Unlock()
}

// dropOldPreps: drafts left from before a restart: nobody can decide those visits any more.
func dropOldPreps() {
	questMu.Lock()
	var l []Quest
	for _, q := range questByID {
		if q.Status == QDraft && q.Source == "business:followup" {
			l = append(l, copyQuest(q))
		}
	}
	questMu.Unlock()
	for _, q := range l {
		dropDraft(q.ID)
		dropMissionPeople(q.NewPeople)
	}
}

// bizFollowUp: the visit is decided (by what you said to them, whoever they came for): what comes of it happens.
func bizFollowUp(ev *bizEvent, yes bool) {
	if ev == nil {
		return
	}
	outcome := map[bool]string{true: "accept", false: "refuse"}[yes]
	go func() {
		for _, id := range bizEndings {
			if p := ev.prep(id); p != nil && id != outcome {
				go func() { <-p.done; dropFollowUp(p, "the visit ended another way") }()
			}
		}
		if bizFollowFor(ev, outcome) == "" || !C().QuestsEnabled || (outcome == "refuse" && ev.IfNoDo == "attack") {
			bizLetGo(ev)
			return
		}
		p := ev.prep(outcome)
		if p == nil { // not prepared (the setting is off)
			p = &bizPrep{Outcome: outcome, Plan: bizFollowFor(ev, outcome), State: "preparing", done: make(chan struct{})}
			close(p.done)
			bizPrepMu.Lock()
			if ev.preps == nil {
				ev.preps = map[string]*bizPrep{}
			}
			ev.preps[outcome] = p
			bizPrepMu.Unlock()
		}
		select {
		case <-p.done:
		case <-time.After(10 * time.Minute):
		}
		_ = runFollowUp(ev, p)
	}()
}

// runFollowUp: the chosen ending's mission, made now if it isn't there (or its giver went down), with a notice when it
// can't be.
func runFollowUp(ev *bizEvent, p *bizPrep) error {
	var err error
	for try := 0; try < 2; try++ {
		bizPrepMu.Lock()
		st := p.State
		bizPrepMu.Unlock()
		if st == "started" || st == "scheduled" || st == "offered" {
			return nil // once
		}
		if st != "ready" {
			if err = makeFollowUp(ev, p); err != nil {
				continue
			}
		}
		if err = startFollowUp(ev, p); err == nil {
			return nil
		}
		prepSet(p, func() { p.State, p.Error, p.QuestID = "failed", err.Error(), "" })
	}
	noticeInfo("", "At "+ev.Place, "What you agreed on couldn't be set up ("+truncate(err.Error(), 90)+"). Try again: dashboard, Intel Engine, "+ev.UID+".")
	return err
}

// bizLetGo: nothing came of the visit: the ones only kept to give a mission are ordinary people again.
func bizLetGo(ev *bizEvent) {
	bizPrepMu.Lock()
	kept := ev.kept
	ev.kept = nil
	bizPrepMu.Unlock()
	if len(kept) > 0 {
		time.Sleep(20 * time.Second) // they're still walking off
		var l []string
		for _, k := range kept {
			if n, ok := personaByKey(k); ok && n.PersistReason == bizFollowReason && !hasContact(k) {
				l = append(l, k)
			}
		}
		if len(l) > 0 {
			unpersistNPCs(l)
		}
	}
}

// bizOver: the visitors have gone. Undecided: nothing comes of it.
func bizOver(ev *bizEvent) {
	if ev == nil {
		return
	}
	go func() {
		how := ev.decided()
		if how == "" && ev.prep("end") != nil && C().QuestsEnabled { // (2.2.69) put off without an answer: what comes of that
			how = "end"
		}
		for _, id := range bizEndings {
			if p := ev.prep(id); p != nil && id != how {
				<-p.done
				dropFollowUp(p, map[bool]string{true: "they left without an answer", false: "it went the other way"}[how == ""])
			}
		}
		if how == "end" {
			p := ev.prep("end")
			select {
			case <-p.done:
			case <-time.After(10 * time.Minute):
			}
			if runFollowUp(ev, p) != nil {
				bizLetGo(ev)
			}
			return
		}
		if how == "" || ev.prep(how) == nil {
			bizLetGo(ev)
		}
	}()
	storyDirty.Store(true)
}

// ---------------------------------------------------------------- every story has its own ID, kept with the save

var storyPrefix = map[string]string{"business": "BV", "grudge": "GR", "ambush": "AM", "police_hit": "PH", "companion_hit": "CH", "friend_visit": "FV", "companion_visit": "CV", "visit": "VS"}

// storyUID: "BV-1227-1044-K7Q2XZ": what it is, the day and time, and a tail no other has.
func storyUID(kind string, seq int, t time.Time) string {
	const abc = "23456789ABCDEFGHJKMNPQRSTVWXYZ"
	h := hashStr(fmt.Sprintf("%s|%d|%d", kind, seq, t.UnixNano()))
	tail := make([]byte, 6) // (2.2.69) six: four could repeat within a few hundred
	for i := range tail {
		tail[i] = abc[h%uint32(len(abc))]
		h /= uint32(len(abc))
	}
	return firstNonEmpty(storyPrefix[kind], "ST") + "-" + t.Format("0102-1504") + "-" + string(tail)
}

func storyFile() string { return filepath.Join(chainDir(), "stories.json") }

const storyKeep = 100

// storyLoadLocked: this save's stories (storyMu held). Ones that were running are over.
func storyLoadLocked() {
	if storyChain == chainDir() {
		return
	}
	fresh := storyChain == ""
	storyChain = chainDir()
	var l []*StoryRec
	if b, err := os.ReadFile(storyFile()); err == nil {
		_ = json.Unmarshal(b, &l)
	}
	if fresh {
		l = append(l, storyLog...)
	}
	for i, r := range l {
		r.ID = i + 1
		if i+1 > storySeq {
			storySeq = i + 1
		}
	}
	storyLog = l
}

// storySaveLoop: written a moment after something changed.
func storySaveLoop() {
	for {
		time.Sleep(5 * time.Second)
		if !storyDirty.Swap(false) {
			continue
		}
		storySave()
	}
}

func storySave() {
	s := currentWorld()
	storyMu.Lock()
	storyLoadLocked()
	l := append([]*StoryRec(nil), storyLog...)
	path := storyFile()
	storyMu.Unlock()
	var out []StoryRec
	for _, r := range l {
		c := *r
		if ev := storyBizOf(r.ID); ev != nil {
			v := bizView(ev, s)
			delete(v, "stages")
			c.Final = v
			storyMu.Lock()
			r.Final = v
			storyMu.Unlock()
		}
		out = append(out, c)
	}
	if b, err := json.Marshal(out); err == nil {
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		if os.WriteFile(path+".tmp", b, 0o644) == nil {
			_ = os.Rename(path+".tmp", path)
		}
	}
}

// prepViews: a visit's follow-ups as the page shows them, with where their mission is now.
func prepViews(ev *bizEvent) []map[string]any {
	bizPrepMu.Lock()
	var l []bizPrep
	for _, id := range bizEndings {
		if p := ev.preps[id]; p != nil {
			l = append(l, *p)
		}
	}
	bizPrepMu.Unlock()
	out := []map[string]any{}
	for _, p := range l {
		out = append(out, prepView(p))
	}
	return out
}

func prepView(p bizPrep) map[string]any {
	m := map[string]any{"outcome": p.Outcome, "plan": p.Plan, "state": p.State, "error": p.Error, "questId": p.QuestID, "when": p.When, "tries": p.Tries, "checked": p.Checked, "payload": p.Payload}
	if p.view != nil { // thrown away: as it was
		for _, k := range []string{"title", "summary", "giver", "steps", "people", "pays"} {
			m[k] = p.view[k]
		}
		m["why"] = p.Why
	}
	if q, ok := questCopy(p.QuestID); ok {
		m["questStatus"], m["title"], m["summary"], m["giver"] = q.Status, q.Title, q.Summary, q.GiverName
		var steps []map[string]any
		for i, o := range q.Objectives {
			place := ""
			if l, err := questLoc(&q, o); err == nil {
				place = l.Label
			}
			steps = append(steps, map[string]any{"text": objWords(q, o), "type": o.Type, "place": place, "status": o.Status, "current": i == q.Current && q.Status == QInProgress})
		}
		m["steps"] = steps
		var people []string
		for _, x := range q.Participants {
			if n, ok := personaByID(x.ActorID); ok && n.Name != q.GiverName {
				people = append(people, n.Name+map[bool]string{true: " (" + n.Occupation + ")", false: ""}[n.Occupation != ""])
			}
		}
		m["people"] = people
		m["pays"] = q.Rewards.Money
	}
	return m
}

func webStoryFollowUp(mux *http.ServeMux) {
	// the mission that couldn't be set up, again
	mux.HandleFunc("POST /api/fw/intel/stories/{id}/followup", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.Atoi(r.PathValue("id"))
		ev := storyBizOf(id)
		if ev == nil {
			fail(w, 404, "that visit is from an earlier session (or isn't a business visit)")
			return
		}
		p := ev.prep(ev.decided())
		if p == nil {
			fail(w, 409, "nothing was to come of how it ended")
			return
		}
		if err := runFollowUp(ev, p); err != nil {
			fail(w, 409, err.Error())
			return
		}
		ok(w, prepView(*p))
	})
}
