package main

// (2.4.9) Why a contact would ask the player at all. IntelEngine's job writer was told who the giver is and only
// one word for how they stand with the player, nothing about the player: so a deputy mayor's aide or an investor
// texted confidential papers to deliver to someone they barely knew, and two thirds of the jobs were pickups and
// deliveries (the easiest job the game can check). Now the writer is also told what the giver knows about the
// player (the player bio, as that person knows it), the player's record with them and overall (jobs done, failed,
// dropped, let expire, turned down), what the player has (their businesses and staff), and that a job has to have
// a reason it's the player who's asked. And when the jobs offered lately were mostly pickups and deliveries
// (Quests > Settings: quest_max_delivery_share, 35% by default, of the last 6), the next one isn't one: a job
// that is gets sent back to be written again.

import (
	"fmt"
	"sort"
	"strings"
)

// deliveryTypes: the steps that make a job fetch-and-carry.
var deliveryTypes = map[string]bool{"AcquireItem": true, "DeliverItem": true, "CollectMoney": true}

func questIsDelivery(q *Quest) bool {
	if q == nil {
		return false
	}
	for _, o := range q.Objectives {
		if o != nil && deliveryTypes[o.Type] {
			return true
		}
	}
	return false
}

// recentIntelJobs: the last n jobs contacts texted on their own (not hangouts, visits or follow-ups), newest last.
func recentIntelJobs(n int) []Quest {
	var l []Quest
	for _, q := range allQuests() {
		if q.Source == "intelengine" && q.Hangout == nil && !q.Casual {
			l = append(l, q)
		}
	}
	sort.SliceStable(l, func(i, j int) bool { return l[i].CreatedAt.Before(l[j].CreatedAt) })
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return l
}

// tooManyDeliveries: the jobs offered lately were pickups and deliveries more than the setting allows.
func tooManyDeliveries() (bool, int, int) {
	share := C().QuestMaxDeliveryShare
	if share < 0 || share >= 100 {
		return false, 0, 0
	}
	l := recentIntelJobs(6)
	d := 0
	for i := range l {
		if questIsDelivery(&l[i]) {
			d++
		}
	}
	if len(l) < 3 {
		return false, d, len(l)
	}
	return d*100 >= share*len(l), d, len(l)
}

// playerStandingText: who the player is to the giver, for the job writer.
func playerStandingText(g NPC) string {
	pn := playerName()
	first := strings.Fields(g.Name + " x")[0]
	var b strings.Builder
	fmt.Fprintf(&b, "\nWHO %s IS TO %s:\n", strings.ToUpper(pn), strings.ToUpper(g.Name))
	if bio := strings.TrimSpace(playerBioFor(g.ID)); bio != "" {
		fmt.Fprintf(&b, "What %s knows of %s:\n%s\n", first, pn, truncate(bio, 700))
	} else {
		fmt.Fprintf(&b, "%s knows little about %s.\n", first, pn)
	}
	// the record: with them, and overall
	var withDone []string
	with := map[QuestStatus]int{}
	all := map[QuestStatus]int{}
	for _, q := range allQuests() {
		if q.Hangout != nil {
			continue
		}
		all[q.Status]++
		if q.GiverKey == g.Key {
			with[q.Status]++
			if q.Status == QCompleted && len(withDone) < 3 {
				withDone = append(withDone, truncate(q.Title, 60))
			}
		}
	}
	rec := func(m map[QuestStatus]int) string {
		return fmt.Sprintf("%d done, %d failed or dropped, %d let expire, %d turned down", m[QCompleted], m[QFailed]+m[QAbandoned], m[QExpired], m[QDeclined])
	}
	fmt.Fprintf(&b, "%s's record with %s: %s", pn, first, rec(with))
	if len(withDone) > 0 {
		fmt.Fprintf(&b, " (done: %s)", strings.Join(withDone, "; "))
	}
	fmt.Fprintf(&b, ". With everyone: %s.\n", rec(all))
	if wp := workplaceBlipSpots(); len(wp) > 0 {
		fmt.Fprintf(&b, "%s runs their own businesses (%s) and has %d people working for them.\n", pn, strings.Join(wp, ", "), len(activeEmployees()))
	}
	fmt.Fprintf(&b, `WHY IT'S %[1]s WHO'S ASKED:
- The job must make sense for who %[1]s is to %[2]s. Ask: why %[1]s, and not a courier, an assistant, a colleague, a friend of theirs, or doing it themselves? There has to be a reason it's %[1]s: they're close, %[1]s has done things for them before, it's what %[1]s does, it's about %[1]s's business or people, %[1]s is there anyway, or nobody else can or would. Say that reason in "why". No reason: write a different job.
- Someone important (an official, an executive, a lawyer, an investor, a manager) hands confidential papers, money or a deal only to someone they trust and have seen come through for them. With no record together, they don't: they ask for something smaller, or something %[1]s has shown they do.
- Not every job is fetch-and-carry. Prefer what %[1]s would really be asked: a word with someone, getting someone to agree, a ride, showing up somewhere, bringing people together, checking on someone, looking out for someone.
`, pn, first)
	if heavy, d, n := tooManyDeliveries(); heavy {
		fmt.Fprintf(&b, "- %d of the last %d jobs %s was offered were pickups or deliveries: this one is NOT (no AcquireItem, DeliverItem or CollectMoney step).\n", d, n, pn)
	}
	return b.String()
}

// deliveryCheck: a pickup or delivery when the recent ones were too many already.
func deliveryCheck(q *Quest) error {
	if heavy, d, n := tooManyDeliveries(); heavy && questIsDelivery(q) {
		return fmt.Errorf("%d of the last %d jobs were pickups or deliveries already: write a job with no AcquireItem, DeliverItem or CollectMoney step", d, n)
	}
	return nil
}
