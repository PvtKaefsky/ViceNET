package main

import (
	"fmt"
	"regexp"
	"strings"
)

var deliveryReport = regexp.MustCompile(`(?i)\b(delivered|delivery|handed (over|off)|dropped off|received)\b`)
var independentReport = regexp.MustCompile(`(?i)\b(receipt|tracking (number|code)|filing|filed|photograph|photo|proof|reference (number|code)|second signature|signed incorrectly)\b`)

func reportStepMatches(report, delivery *QuestObjective, item string) bool {
	source := pStr(report, "aboutObjectiveId")
	subject := pStr(report, "reportSubject")
	if source != "" && source != delivery.ID {
		return false
	}
	words := firstNonEmpty(subject, report.Description)
	if independentReport.MatchString(words) {
		return false
	}
	if subject != "" {
		return strings.EqualFold(subject, "delivery confirmation") ||
			(deliveryReport.MatchString(subject) && itemMatch(subject, item))
	}
	if source != "" {
		return deliveryReport.MatchString(words)
	}
	if !deliveryReport.MatchString(words) {
		return false
	}
	item, words = strings.ToLower(item), strings.ToLower(words)
	return itemMatch(words, item) || strings.Contains(words, "paperwork") &&
		(strings.Contains(item, "amendment") || strings.Contains(item, "lease") || strings.Contains(item, "document"))
}

func reportMentionsSubject(o *QuestObjective, line string) bool {
	subject := pStr(o, "reportSubject")
	return subject == "" || topicCarried(subject, line)
}

// redundantDeliveryReport requires objective and transaction evidence for an existing save.
// Draft validation supplies only the successful objectives on the branch being checked.
func redundantDeliveryReport(q *Quest, report *QuestObjective, completed []*QuestObjective, live bool) string {
	if report.Type != "ReportBack" {
		return ""
	}
	recipient := stepActor(q, report)
	for _, prior := range completed {
		if prior.Type != "DeliverItem" || stepActor(q, prior) != recipient {
			continue
		}
		item := pStr(prior, "item")
		if item == "" || !reportStepMatches(report, prior, item) {
			continue
		}
		if live {
			tx, ok := questTxnOn(q, prior.ID)
			if !ok || !txnDone(tx.Status) || tx.Kind != "item" || tx.SenderID != "player" ||
				tx.RecipientID != recipient || !itemMatch(tx.Item, item) {
				continue
			}
		}
		return fmt.Sprintf("%s already received %s in %s", recipient, item, prior.ID)
	}
	return ""
}

func completedQuestObjectives(q *Quest) []*QuestObjective {
	var completed []*QuestObjective
	for _, o := range q.Objectives {
		if o != nil && o.Status == ObjCompleted {
			completed = append(completed, o)
		}
	}
	return completed
}

// Skip legacy confirmations before they can add a waypoint, start presence
// tracking or enter the dialogue prompt. Keep their IDs and history.
func nextMeaningfulObjectiveLocked(q *Quest, o *QuestObjective) int {
	completed := completedQuestObjectives(q)
	next := nextObjectiveIndex(q, o, true)
	for next > q.Current {
		candidate := q.Objectives[next]
		why := redundantDeliveryReport(q, candidate, completed, true)
		if why == "" {
			break
		}
		skipBetweenLocked(q, next)
		candidate.Status, candidate.Reason, candidate.Progress = ObjSkipped, why, ""
		q.hist("objective_skipped", string(ObjInactive), string(ObjSkipped), candidate.ID, why)
		q.Current = next
		next = nextObjectiveIndex(q, candidate, true)
	}
	return next
}

func validateQuestContinuity(q *Quest) error {
	index := map[string]int{}
	for i, o := range q.Objectives {
		index[o.ID] = i
	}
	var walk func(int, uint16, []*QuestObjective) error
	walk = func(i int, path uint16, completed []*QuestObjective) error {
		bit := uint16(1) << i
		o := q.Objectives[i]
		if path&bit != 0 {
			return fmt.Errorf("objective %s: quest returns to an earlier step on the same path", o.ID)
		}
		path |= bit

		if why := redundantDeliveryReport(q, o, completed, false); why != "" {
			return fmt.Errorf("objective %s: redundant report: %s", o.ID, why)
		}

		if source := pStr(o, "aboutObjectiveId"); o.Type == "ReportBack" && source != "" {
			found := false
			for _, previous := range completed {
				found = found || previous.ID == source
			}
			if !found {
				return fmt.Errorf("objective %s: report refers to %s, which has not succeeded on this path", o.ID, source)
			}
		}

		if item := pStr(o, "item"); o.Type == "DeliverItem" && item != "" {
			requiresPickup := false
			for _, candidate := range q.Objectives {
				requiresPickup = requiresPickup || candidate.Type == "AcquireItem" && itemMatch(pStr(candidate, "item"), item)
			}
			possessed := !requiresPickup
			for _, previous := range completed {
				if itemMatch(pStr(previous, "item"), item) {
					switch previous.Type {
					case "AcquireItem":
						possessed = true
					case "DeliverItem":
						possessed = false
					}
				}
			}
			if !possessed {
				return fmt.Errorf("objective %s: %s must be acquired before this delivery on this path", o.ID, item)
			}
		}

		succeeded := append(append([]*QuestObjective(nil), completed...), o)
		for _, id := range o.OnDecision {
			if err := walk(index[id], path, succeeded); err != nil {
				return err
			}
		}
		if o.OnSuccess != "" {
			if err := walk(index[o.OnSuccess], path, succeeded); err != nil {
				return err
			}
		} else if !o.EndsQuest && i+1 < len(q.Objectives) {
			if err := walk(i+1, path, succeeded); err != nil {
				return err
			}
		}
		if o.Optional {
			if i+1 < len(q.Objectives) {
				return walk(i+1, path, completed)
			}
		} else if o.OnFailure != "" {
			return walk(index[o.OnFailure], path, completed)
		}
		return nil
	}
	return walk(0, 0, nil)
}
