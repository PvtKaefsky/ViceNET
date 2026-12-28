package main

// (2.2.59) A hangout at a time: when the organiser names a time ("tonight at 9", "around 5:30", "in an hour") or the
// dashboard sets one, the outing waits for it: accepted now, it starts 20 game minutes before that time (the
// meeting step, its marker and route). Missions go as soon as they're taken on, but for what comes
// of a business visit at a time (2.2.67: Quest.StartGame). Once a
// hangout is accepted nothing expires it but being late: if the player hasn't made the first meeting more than 2
// hours (game time) after the time agreed, it's called off, and the people on it know: they remember it, and the
// organiser texts about it.

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	hgLead     = 20  // game minutes before the time: the meeting step starts
	hgLateMins = 120 // game minutes late: called off
)

var (
	hgInRe    = regexp.MustCompile(`(?i)\bin (an?|half an|\d+(?:\.\d+)?) ?(hours?|hrs?|minutes?|mins?)\b`)
	hgClockRe = regexp.MustCompile(`(?i)\b(\d{1,2})(?::(\d{2}))?\s*(a\.?m\.?|p\.?m\.?)?(?:\b|$)`)
	hgNowRe   = regexp.MustCompile(`(?i)\b(now|right now|asap|right away|straight away|soon as you can)\b`)
)

// hangoutMinutesUntil: game minutes from now (h:m on the game's clock) to the time named, false when no time is
// named. A time already past today is tomorrow's; "9" with no am/pm is whichever 9 comes next.
func hangoutMinutesUntil(when string, h, m int) (int, bool) {
	w := strings.ToLower(strings.TrimSpace(answTime(when)))
	if w == "" {
		return 0, false
	}
	if hgNowRe.MatchString(w) {
		return 0, true
	}
	if mm := hgInRe.FindStringSubmatch(w); mm != nil {
		n := 1.0
		switch mm[1] {
		case "a", "an":
		case "half an":
			n = 0.5
		default:
			n, _ = strconv.ParseFloat(mm[1], 64)
		}
		if strings.HasPrefix(mm[2], "h") {
			return int(n * 60), true
		}
		return int(n), true
	}
	now := h*60 + m
	target := -1
	ampm := ""
	switch {
	case strings.Contains(w, "noon") || strings.Contains(w, "midday"):
		target = 12 * 60
	case strings.Contains(w, "midnight"):
		target = 24 * 60
	default:
		if mm := hgClockRe.FindStringSubmatch(w); mm != nil {
			hh, _ := strconv.Atoi(mm[1])
			mi, _ := strconv.Atoi(mm[2])
			if hh > 23 || mi > 59 {
				return 0, false
			}
			ampm = strings.ReplaceAll(mm[3], ".", "")
			switch {
			case ampm == "pm" && hh < 12:
				hh += 12
			case ampm == "am" && hh == 12:
				hh = 0
			}
			if ampm == "" && hh <= 12 && (strings.Contains(w, "tonight") || strings.Contains(w, "evening") || strings.Contains(w, "afternoon")) && hh < 12 {
				hh += 12
				ampm = "pm"
			}
			target = hh*60 + mi
		} else {
			switch {
			case strings.Contains(w, "tonight") || strings.Contains(w, "this evening"):
				target = 20 * 60
			case strings.Contains(w, "this afternoon"):
				target = 15 * 60
			case strings.Contains(w, "morning"):
				target = 9 * 60
			default:
				return 0, false
			}
		}
	}
	d := (target - now + 1440) % 1440
	if ampm == "" && target < 13*60 && target >= 60 { // "9": whichever 9 comes first
		if d2 := (target + 720 - now + 1440) % 1440; d2 < d {
			d = d2
		}
	}
	if strings.Contains(w, "tomorrow") && d < 12*60 {
		d += 1440
	}
	return d, true
}

// hangoutStartFor: the game minute a plan's named time falls on (0: no time, or now).
func hangoutStartFor(when string) int64 {
	s := currentWorld()
	gm, ok := gameMinuteNow()
	if s == nil || !ok {
		return 0
	}
	d, ok := hangoutMinutesUntil(when, s.Clock.H, s.Clock.M)
	if !ok || d <= hgLead {
		return 0
	}
	return gm + int64(d)
}

// hangoutScheduled: a hangout accepted for later (not started yet).
func hangoutScheduled(q *Quest) bool {
	return q != nil && questStartsAt(q) > 0 && q.Status == QAccepted
}

// questStartsAt (2.2.67): the game minute a hangout, or a mission that came with a time, starts (0: when it's taken on).
func questStartsAt(q *Quest) int64 {
	if q.Hangout != nil {
		return q.Hangout.StartGame
	}
	return q.StartGame
}

// hangoutScheduleTick: a scheduled hangout starts when its time comes; one whose first meeting the player is more
// than 2 hours late for is called off.
func hangoutScheduleTick() {
	gm, ok := gameMinuteNow()
	if !ok {
		return
	}
	var start, late []string
	questMu.Lock()
	for id, q := range questByID {
		at := questStartsAt(q)
		if at <= 0 {
			continue
		}
		switch {
		case q.Status == QAccepted && gm >= at-hgLead:
			start = append(start, id)
		case q.Hangout != nil && q.Status == QInProgress && gm > at+hgLateMins && len(q.Objectives) > 0 && q.Objectives[0].Status != ObjCompleted:
			late = append(late, id)
		}
	}
	questMu.Unlock()
	for _, id := range start {
		beginScheduledHangout(id)
	}
	for _, id := range late {
		hangoutTooLate(id)
	}
}

func beginScheduledHangout(id string) {
	questMu.Lock()
	q := questByID[id]
	if !hangoutScheduled(q) {
		questMu.Unlock()
		return
	}
	q.setStatus(QInProgress, "its time came")
	if q.Hangout == nil {
		q.Rewards.TxID = "qtx_" + q.ID // one payment per quest, ever
	}
	q.StartedAt = time.Now()
	startObjectiveLocked(q, 0)
	for _, x := range questByID {
		x.Tracked = false
	}
	q.Tracked = true
	saveQuestsLocked()
	cq := copyQuest(q)
	questMu.Unlock()
	questEvent("quest_started", cq, string(QAccepted), "the time agreed")
	questWaypoint(cq)
	where := ""
	if o := cq.cur(); o != nil {
		if l, err := questLoc(&cq, o); err == nil && l.Label != "" {
			where = " " + firstNonEmpty(o.Description, l.Label) + " (marked on your map)."
		}
	}
	questNotice(cq, map[bool]string{true: "Hangout", false: "Mission"}[cq.Hangout != nil], fmt.Sprintf("Time for %s (%s).%s", cq.Title, gameMinuteClock(questStartsAt(&cq)), where))
	uiDirty()
}

// hangoutTooLate: the player never made it (more than 2 hours late): called off, and they know.
func hangoutTooLate(id string) {
	questMu.Lock()
	q := questByID[id]
	if q == nil || q.Status != QInProgress || q.Hangout == nil {
		questMu.Unlock()
		return
	}
	q.setStatus(QFailed, fmt.Sprintf("%s was more than 2 hours late", playerName()))
	q.EndReason = "late"
	q.EndedAt = time.Now()
	saveQuestsLocked()
	cq := copyQuest(q)
	questMu.Unlock()
	questEvent("quest_failed", cq, string(QInProgress), "more than 2 hours late")
	h := cq.Hangout
	at := gameMinuteClock(h.StartGame)
	for _, k := range append([]string{h.Organizer}, h.Participants...) {
		addMemory(entOf(k), fmt.Sprintf("%s never showed up for %q (we said %s); after more than two hours it was called off.", playerName(), cq.Title, at))
	}
	romStoodUp(cq) // (2.2.66)
	applyRel(h.Organizer, "hangout-late:"+cq.ID, "wasted_time", "penalty", "you agreed to meet and never showed", nil, RewardCtx{})
	questNotice(cq, "Hangout", fmt.Sprintf("%s: called off. You were more than 2 hours late (it was for %s).", cq.Title, at))
	go hangoutLateText(cq)
	uiDirty()
}

func hangoutLateText(q Quest) {
	n, ok := personaByKey(q.Hangout.Organizer)
	if !ok || n.Deceased {
		return
	}
	prompt := fmt.Sprintf(`You are %s. You and %s agreed to meet for %q at %s. %s never showed up; you waited over two hours and called it off. Write ONE short text you'd send now, in your own voice, the way you'd really feel about being stood up. Only the text itself, no quotes.`,
		n.Name, playerName(), q.Title, gameMinuteClock(q.Hangout.StartGame), playerName())
	out, err := chatText("default", withLang([]Msg{{Role: "user", Content: prompt}}), n.Name)
	if err != nil {
		return
	}
	out = strings.Trim(strings.TrimSpace(out), "\"")
	if out == "" || len(out) > 300 {
		return
	}
	npcTexts(n.Key, out, "", "hangout")
}

var hgTextTimeRe = regexp.MustCompile(`(?i)\b(?:at|around|by|for|about)\s+(\d{1,2}(?::\d{2})?\s*(?:a\.?m\.?|p\.?m\.?)?|noon|midnight)\b|\b(\d{1,2}(?::\d{2})?\s*(?:a\.?m\.?|p\.?m\.?))\b|\bin (?:an?|half an|\d+) ?(?:hours?|hrs?|minutes?|mins?)\b`)

// hgTimeInText: a time named in a text ("drinks at 9?", "meet around 7:30 pm", "in an hour"), "" if none.
func hgTimeInText(t string) string {
	t = answTime(t)
	m := hgTextTimeRe.FindStringSubmatch(t)
	if m == nil {
		return ""
	}
	when := firstNonEmpty(m[1], m[2], m[0])
	low := strings.ToLower(t)
	for _, w := range []string{"tonight", "this evening", "this afternoon", "tomorrow"} {
		if strings.Contains(low, w) {
			when += " " + w
		}
	}
	return when
}
