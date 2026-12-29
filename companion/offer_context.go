package main

import (
	"fmt"
	"regexp"
	"strings"
)

type outingBudget struct {
	known bool
	funds int64
}

func playerOutingBudget(s *Snapshot) outingBudget {
	if s == nil || s.Player.Cash == nil && s.Player.Bank == nil {
		return outingBudget{}
	}
	b := outingBudget{known: true}
	for _, balance := range []*int64{s.Player.Cash, s.Player.Bank} {
		if balance != nil && *balance > 0 {
			b.funds += *balance
		}
	}
	return b
}

func (b outingBudget) note() string {
	switch {
	case !b.known:
		return "Player budget unknown. Prefer free plans and work that needs no advance. Don't guess what the player can pay."
	case b.funds < 100:
		return "Player budget is tight. Prefer free venues first or inexpensive refreshments. Don't require an advance unless specifically agreed."
	case b.funds >= 10000:
		return "Player can afford a range of plans. Pick what fits this relationship and the request. Paid work should be worth the player's time."
	default:
		return "Prefer ordinary prices that fit the relationship and request. Include a free option if payment is uncertain."
	}
}

type offerContext struct {
	contact, hostile, favor      bool
	affinity, familiarity, trust float64
	completedJobs                []string
	budget                       outingBudget
}

func assessOffer(n NPC) offerContext {
	rel := getRelation(n.Key, "player")
	view := relView(n.Key)
	return offerContext{
		contact: rel.Contact, hostile: rel.Affinity <= -25, favor: n.Following || n.Guard ||
			view.Affinity >= 15 && view.Trust >= 20 && view.Familiarity >= 25,
		affinity: rel.Affinity, familiarity: rel.Familiarity, trust: view.Trust,
		budget: playerOutingBudget(currentWorld()),
	}
}

func (c offerContext) canContact() bool {
	return c.contact && !c.hostile && c.familiarity > 0
}

func (c offerContext) note() string {
	favor := "Only propose a low-stakes, paid one-off with a concrete reason to ask this player."
	if c.favor {
		favor = "A proportionate personal favor or optional paid work may fit."
	}
	return fmt.Sprintf("Offer fit: affinity %.0f, familiarity %.0f, trust %.0f. Confirmed past jobs from this giver: %s. %s "+
		"Separate personal closeness from permission to assign work. Past jobs, a phone number and introductions are not ongoing work arrangements. "+
		"Ask explicitly before any new job. Don't mention financial balances or these relationship scores in the dialogue. %s",
		c.affinity, c.familiarity, c.trust, firstNonEmpty(strings.Join(c.completedJobs, "; "), "none"), favor, c.budget.note())
}

var assumedWorkRole = regexp.MustCompile(`(?i)\b(my (usual |regular |personal )?(runner|courier|employee)|you('re| are) my (runner|courier|employee)|like (you|we) always do|as (my|your) (usual |regular )?(runner|courier)|you (already|previously) (agreed|promised))\b`)

func (c offerContext) check(q *Quest, text string) error {
	if c.hostile || !q.Casual && !c.canContact() {
		return fmt.Errorf("this relationship no longer supports an unsolicited offer")
	}
	if assumedWorkRole.MatchString(text + " " + q.Summary) {
		return fmt.Errorf("offer assumes an existing assignment; ask for this job explicitly")
	}
	if !c.favor && !q.Casual && q.Rewards.Money <= 0 {
		return fmt.Errorf("a weak tie needs a low-stakes paid offer, not an unpaid favor")
	}
	var advances float64
	for _, o := range q.Objectives {
		if o == nil {
			continue
		}
		switch o.Type {
		case "TransferMoney":
			advances += pNum(o, "amount", 0)
		case "DefeatNPC", "CompleteBrawl", "SurviveEncounter", "RecruitNPC":
			if !c.favor && !q.Casual {
				return fmt.Errorf("a weak tie can't ask for high-stakes work (%s)", o.Type)
			}
		}
	}
	if advances > 0 && (!c.budget.known || advances > float64(c.budget.funds)) {
		return fmt.Errorf("required upfront payment is outside the known player budget")
	}
	return nil
}

func checkGeneratedOffer(q Quest, text string) error {
	if !q.AssessedOffer {
		return nil
	}
	giver, err := questActor(q.GiverID)
	if err != nil {
		return err
	}
	return assessOffer(giver).check(&q, strings.TrimSpace(text))
}
