package main

// (2.2.9) Everything the player does goes down as an event (importance 1: in the short-term event log, never a
// big one), and the people who could know it, know it:
//
//   - Native interaction lines: the game reports the speech context of every line the player says (its greet,
//     antagonise / threaten, thanks, insult...). Heard by people in earshot (and, behind a wall, only right by
//     it), the same as any spoken line. Who it was said to: the person the player was looking at (within 10 m),
//     else the nearest person in front of them within 6 m.
//   - Buying: the wallet goes down (the bank doesn't move, ViceNet didn't take it, no wasted or busted, no
//     robbery) while the player is on foot: "paid $12 at Cafe Carraway". What was bought isn't known to the game
//     API; health going up right after (ate or drank something) and a new weapon in hand (a gun shop) are, and
//     are said. Only people with a clear line of sight to the player (or within 3 m) know: it's seen, not heard.
//   - ATM: cash up and bank down by the same amount: took cash out (seen, the same way); the reverse: put money in.
//
// Nothing here is guessed: an amount, a place from locations.txt within 40 m, a health or weapon change.

import (
	"fmt"
	"math"
	"strings"
	"sync/atomic"
	"time"
)

var ownMoneyAt atomic.Int64 // unix ms ViceNet last moved the player's money (BuckMe, paying in, quests)

func noteOwnMoney() { ownMoneyAt.Store(time.Now().UnixMilli()) }

func ownMoneyRecently(d time.Duration) bool {
	return time.Since(time.UnixMilli(ownMoneyAt.Load())) < d
}

// seenKind: events only those who can see the player get (see witnessesOfKind).
func seenKind(kind string) bool { return kind == "player_bought" || kind == "player_atm" }

var (
	buyPend    *pendingBuy
	lastWpnSet = map[int64]bool{}
	ateUntil   time.Time
)

type pendingBuy struct {
	amount     int64
	at         time.Time
	x, y, z    float64
	place      string
	hpBefore   int
	wpnBefore  int64
	reported   bool
	healthSeen bool
}

// detectPlayerActions runs on every snapshot (from detectEvents).
func detectPlayerActions(prev, cur *Snapshot) {
	if prev == nil || cur == nil {
		return
	}
	pp, cp := prev.Player, cur.Player
	if cp.Cash == nil || pp.Cash == nil {
		return
	}
	dc := *cp.Cash - *pp.Cash
	db := int64(0)
	if cp.Bank != nil && pp.Bank != nil {
		db = *cp.Bank - *pp.Bank
	}
	odd := cp.PDead || pp.PDead || cp.Arr || pp.Arr || ownMoneyRecently(10*time.Second)
	switch {
	case odd || dc == 0:
	case dc > 0 && db < 0 && -db == dc:
		playerSeenEvent(cur, "player_atm", fmt.Sprintf("%s took $%s cash out of an ATM", playerName(), commas(int(dc))), map[string]any{"amount": dc, "kind": "withdraw"})
	case dc < 0 && db > 0 && db == -dc:
		playerSeenEvent(cur, "player_atm", fmt.Sprintf("%s put $%s into the bank at an ATM", playerName(), commas(int(-dc))), map[string]any{"amount": -dc, "kind": "deposit"})
	case dc < 0 && db == 0 && !cp.Veh && -dc <= 250000:
		// a purchase (on foot, the wallet only): reported a moment later, once health or a weapon could follow
		if buyPend != nil && !buyPend.reported && time.Since(buyPend.at) < 4*time.Second {
			buyPend.amount += -dc // the same purchase in two steps
		} else {
			buyPend = &pendingBuy{amount: -dc, at: time.Now(), x: cp.X, y: cp.Y, z: cp.Z, place: shopNear(cp.X, cp.Y), hpBefore: cp.HP, wpnBefore: cp.Wpn}
		}
	}
	if b := buyPend; b != nil && !b.reported {
		if cp.HP > b.hpBefore+3 {
			b.healthSeen = true
		}
		if time.Since(b.at) >= 6*time.Second {
			b.reported = true
			what := ""
			switch {
			case cp.Wpn != 0 && cp.Wpn != b.wpnBefore && !lastWpnSet[cp.Wpn]:
				what = ", and has a new " + weaponName(uint32(cp.Wpn)) + " in hand"
			case b.healthSeen:
				what = ", and ate or drank something"
			}
			where := ""
			if b.place != "" {
				where = " at " + b.place
			}
			playerSeenEvent(cur, "player_bought", fmt.Sprintf("%s paid $%s%s%s", playerName(), commas(int(b.amount)), where, what),
				map[string]any{"amount": b.amount, "place": b.place, "ate": b.healthSeen})
		}
	}
	if cp.Wpn != 0 {
		lastWpnSet[cp.Wpn] = true
	}
}

// playerSeenEvent: a small event of the player's, known to those who can see them.
func playerSeenEvent(s *Snapshot, kind, text string, extra map[string]any) {
	addEventData(s, kind, kind+text, 5*time.Second, 1, text, s.Player.X, s.Player.Y, s.Player.Z, []string{"player"}, false, extra)
	docWrite("events", text)
}

// shopNear: the named place (a shop, food, a gas station, services) within 40 m of the player, "" if none.
func shopNear(x, y float64) string {
	best, bd := "", 40.0
	for _, p := range places {
		switch p.Category {
		case "Shops", "Food & Drink", "Gas Stations", "Services", "Entertainment & Leisure", "Hotels & Motels":
		default:
			continue
		}
		if math.Abs(p.X-x) > bd || math.Abs(p.Y-y) > bd {
			continue
		}
		if d := math.Hypot(p.X-x, p.Y-y); d < bd && !strings.ContainsAny(p.Name, "?") {
			best, bd = p.Name, d
		}
	}
	return best
}

// onPlayerSpeech: a line the player said through the game (its interaction options): who to, and what kind.
func onPlayerSpeech(h uint32) {
	s := currentWorld()
	if s == nil {
		return
	}
	name, desc := "", "says something"
	if n, ok := speechByHash[h]; ok {
		name, desc = n, speechContexts[n]
	}
	to := ""
	if lk := s.Player.Look; lk != nil && lk.T == 1 && lk.D <= 10 {
		if p, ok := s.ped(lk.ID); ok && p.Human && !p.Dead {
			to = p.ID
		}
	}
	if to == "" {
		hr := s.Player.H * math.Pi / 180
		fx, fy := -math.Sin(hr), math.Cos(hr)
		bd := 6.0
		for _, p := range s.Peds {
			if p.Dead || !p.Human {
				continue
			}
			dx, dy := p.X-s.Player.X, p.Y-s.Player.Y
			d := math.Hypot(dx, dy)
			if d < bd && d > 0.3 && (dx*fx+dy*fy)/d > 0.5 {
				to, bd = p.ID, d
			}
		}
	}
	text := fmt.Sprintf("%s %s", playerName(), desc)
	actors := []string{"player"}
	if to != "" {
		text += " (to " + npcName(to) + ")"
		actors = append(actors, to)
	}
	kind := "player_said"
	if strings.Contains(name, "THREATEN") || strings.Contains(name, "PROVOKE") || strings.Contains(name, "INSULT") || strings.Contains(name, "FUCK_YOU") || strings.Contains(name, "CURSE") {
		kind = "player_antagonized"
	}
	addEventData(s, kind, kind+to+name, 3*time.Second, 1, text, s.Player.X, s.Player.Y, s.Player.Z, actors, false, map[string]any{"context": name, "to": to})
	docWrite("events", text)
}
