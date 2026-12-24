package main

// (2.2.5) Quests on the phone: an offer is a normal text from the giver with the quest attached. Under it, while
// the offer stands: Accept, Deny, Deny (Silent). Only that message has them; the conversation goes on as usual
// (you can text them about it before you choose). The buttons answer that one quest, once.

import (
	"fmt"
	"strings"
	"time"
)

// attachQuestToLastText: the giver's newest text in the thread carries the quest.
func attachQuestToLastText(key, questID, msgID string) {
	phoneMu.Lock()
	th := phoneData.Threads[key]
	for i := len(th) - 1; i >= 0; i-- {
		if th[i].From == "npc" {
			th[i].Quest, th[i].ID = questID, msgID
			break
		}
	}
	savePhoneLocked()
	phoneMu.Unlock()
	uiDirty()
}

// questOfferNote: the job a text offered, for the giver's own prompts. It says what they'd know: a yes, a no, or
// no answer (a Deny (Silent) is "no answer" here, always).
func questOfferNote(id string) string {
	q, ok := questCopy(id)
	if !ok {
		return ""
	}
	pay := ""
	if q.Rewards.Money > 0 {
		pay = fmt.Sprintf(", for $%d", q.Rewards.Money)
	}
	st := ""
	switch q.Status {
	case QPending:
		st = "they haven't answered yet"
	case QDeclined:
		if q.DecisionMode == "silent" {
			st = "they never answered"
		} else {
			st = "they said no"
		}
	case QExpired:
		st = "they never answered in time"
	case QInProgress, QAccepted:
		st = "they said yes and are on it"
		if o := q.cur(); o != nil {
			st += " (now: " + objWords(q, o) + ")"
		}
	case QCompleted:
		st = "they did it"
		if q.Rewards.Money > 0 {
			if q.Rewards.Paid {
				st += ", and you paid them"
			} else {
				st += ", and you still owe them the money"
			}
		}
	case QFailed:
		st = "it fell through: " + q.EndReason
	case QAbandoned:
		st = "they took it on, then dropped it"
	case QCancelled:
		st = "it's off"
	}
	why := ""
	if q.Summary != "" {
		why = " - why: " + stripVNIDs(q.Summary)
	}
	return fmt.Sprintf("   (that text was a job you asked them to do: %q%s%s. What it actually takes, nothing more: %s. If they ask, explain it in those terms: don't ask them to do anything else (knock, search, carry, call someone...), it isn't part of the job and can't happen; %s)", q.Title, pay, why, questStepsWords(q), st)
}

// questStepsWords (2.2.6): the steps, in order, in words ("Go to Vercetti Estate, then stay there 15 minutes").
func questStepsWords(q Quest) string {
	var w []string
	for _, o := range q.Objectives {
		w = append(w, objWords(q, o))
	}
	return strings.Join(w, ", then ")
}

// ---------------------------------------------------------------- the buttons in the in-game phone

var questBtnLabels = []string{"Accept", "Deny", "Deny (Silent)"}
var questBtnDecisions = []string{"accept", "deny", "deny_silent"}

// questSel: the chosen button under the open thread's live offer (-1: none). Left/Right with an empty text box.
var questSel = -1

// liveOfferIn: the newest message in a thread whose quest still waits on an answer.
func liveOfferIn(key string) (PhoneMsg, Quest, bool) {
	th := thread(key)
	for i := len(th) - 1; i >= 0; i-- {
		if th[i].Quest == "" {
			continue
		}
		if q, ok := questCopy(th[i].Quest); ok && q.Status == QPending {
			return th[i], q, true
		}
	}
	return PhoneMsg{}, Quest{}, false
}

// questCardLines: the lines drawn under a message with a quest.
func questCardLines(id string) (lines []string, live bool) {
	q, ok := questCopy(id)
	if !ok {
		return nil, false
	}
	lines = append(lines, hudText("Mission:")+" "+q.Title)
	// (2.2.11) no "Why" on the phone: it repeated the job in other words (the dashboard's quest details keep it)
	lines = append(lines, questTextSteps(q)) // (2.2.6) exactly what you'd have to do
	if q.Rewards.Money > 0 {
		lines = append(lines, hudText("Reward:")+" $"+commas(q.Rewards.Money))
	}
	for _, o := range q.Objectives {
		if l := q.Locations[pStr(o, "locationKey")]; l != nil {
			lines = append(lines, hudText("Location:")+" "+questTextPlace(q, l))
			break
		}
	}
	switch q.Status {
	case QPending:
		if q.OfferExpiresGame > 0 {
			lines = append(lines, hudText("Expires:")+" "+questTextClock(q.OfferExpiresGame))
		}
		return lines, true
	case QDeclined:
		lines = append(lines, hudText("Declined"))
	case QInProgress, QAccepted:
		lines = append(lines, hudText("Accepted - in progress"))
	default:
		lines = append(lines, hudText(strings.ToUpper(string(q.Status[:1]))+strings.ReplaceAll(string(q.Status[1:]), "_", " ")))
	}
	return lines, false
}

// questKey: Left/Right/Enter in a thread with an empty text box (true: handled). Caller holds uiMu.
func questKey(vk int) bool {
	if len(phoneTyped) > 0 {
		questSel = -1
		return false
	}
	_, q, ok := liveOfferIn(phoneKey)
	if !ok {
		questSel = -1
		return false
	}
	if questSel < 0 {
		questSel = 0 // (2.2.7) Accept is what's shown selected until you move
	}
	switch vk {
	case vkLeft:
		if questSel <= 0 {
			questSel = len(questBtnLabels) - 1
		} else {
			questSel--
		}
		return true
	case vkRight:
		questSel = (questSel + 1) % len(questBtnLabels)
		return true
	case vkReturn:
		if questSel < 0 {
			return false
		}
		d := questBtnDecisions[questSel]
		questSel = -1
		go func() {
			if _, err := decideQuest(q.ID, d, q.MessageID); err != nil {
				setStatus(err.Error(), 4*time.Second)
			}
			uiDirty()
		}()
		return true
	}
	return false
}

// drawQuestButtons: the three buttons in a row (selected one in the accent colour).
func drawQuestButtons(f *frame, x, y, w float64) {
	const sz = 0.012
	gap := 0.004
	var widths []float64
	total := 0.0
	for _, l := range questBtnLabels {
		bw := textW(l, sz) + 0.012
		widths = append(widths, bw)
		total += bw
	}
	total += gap * float64(len(widths)-1)
	bx := x + (w-total)/2
	sel := questSel
	if sel < 0 {
		sel = 0 // (2.2.7) one is always shown selected
	}
	for i, l := range questBtnLabels {
		bg := uint32(0x3A3F4BFF)
		if i == sel {
			bg = colAccent
		}
		f.rect(bx, y, widths[i], 0.024, bg)
		f.text(bx+widths[i]/2, y+0.005, sz, 0xFFFFFFFF, 1, l)
		bx += widths[i] + gap
	}
}

// questFromKey (2.2.11): this contact has a mission out with the player (offered and waiting, or under way).
func questFromKey(key string) bool {
	if key == "" {
		return false
	}
	questMu.Lock()
	defer questMu.Unlock()
	for _, q := range questByID {
		if q.GiverKey == key && (q.Status == QPending || q.Status == QAccepted || q.Status == QInProgress) {
			return true
		}
	}
	return false
}
