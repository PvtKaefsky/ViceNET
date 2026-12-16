package main

import "strings"

// (2.1.28) Money and self-preservation, by how much money someone has and their disposition.
//   - Broke / getting by: money is never far from their mind; they talk about what it costs, rent, hustles, side
//     gigs, who owes who. Cash on offer gets their full attention.
//   - With the right disposition (corruptible, greedy, opportunistic, crime-loving or materialistic) and little
//     money: they'll do almost anything for enough of it. What they'd refuse becomes a price; they haggle.
//   - Comfortable: they weigh cost against what they get.
//   - Rich: reason and the long run: reputation, career, the law, leverage. Quick cash barely tempts them.
//   - Everyone looks after their own skin: nobody walks into danger for nothing.

// wealthClass: "poor", "middle" or "rich", the way manner.go reads it (their bio's wealth over the model's).
func wealthClass(n NPC) string {
	w := wealthOf(n, 0)
	if n.Quick != nil {
		switch strings.ToLower(strings.TrimSpace(n.Quick.Wealth)) {
		case "broke":
			w = "low"
		case "getting by":
			if w == "high" {
				w = "mid"
			}
		case "rich":
			w = "high"
		}
	}
	switch w {
	case "none", "low":
		return "poor"
	case "high":
		return "rich"
	}
	return "middle"
}

// doesAnythingForMoney: little money and the disposition for it.
func doesAnythingForMoney(n NPC, t map[string]int) bool {
	return t["corruptible"] >= 30 || t["greedy"] >= 35 || t["opportunistic"] >= 35 || t["crime_loving"] >= 40 || t["materialistic"] >= 50
}

func moneyNote(n NPC) []string {
	if n.Key == "" || n.Police {
		return nil
	}
	t := traitsOf(n)
	var out []string
	switch wealthClass(n) {
	case "poor":
		s := "Money is tight and never far from your mind: rent, bills, the next meal, what things cost, who owes you. It comes up in what you talk about the way it does for anyone scraping by (prices, hustles, side gigs, deals, what you can't afford), not as a speech. Cash on offer gets your full attention."
		if doesAnythingForMoney(n, t) {
			s += " For enough money you'll do almost anything: what you'd normally refuse becomes a price. Ask what's in it for you, name your price, haggle. Even so, a big risk needs big money, and you want it up front."
		}
		out = append(out, s)
	case "middle":
		s := "Money matters to you: you weigh what something costs against what you get out of it."
		if doesAnythingForMoney(n, t) {
			s += " The right amount can still bend your rules."
		}
		out = append(out, s)
	case "rich":
		out = append(out, "You think in reasons and the long run: what something does to your reputation, career, safety and standing with the law, what leverage it gives you. Quick cash barely tempts you; a real long-term benefit does. Your talk is your world (business, property, investments, travel, people you know), not making rent.")
	}
	// self-preservation (not for the player's companions: their loyalty is handled elsewhere)
	if !isCompanionNPC(n) && t["thrill_seeker"] < 50 {
		out = append(out, "You look after your own skin: you don't walk into danger for strangers or for nothing. Guns, crazy people and cops make you back off unless you have a real reason to stay (money, someone you love, pride).")
	}
	return out
}
