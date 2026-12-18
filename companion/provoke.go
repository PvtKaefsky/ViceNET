package main

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

// (2.1.51) Provoked: you threaten or insult someone who isn't with you ("Hey, fuck you. I would kill you"). They
// don't let it slide. Depending on the odds (you have a gun out and they don't, you've got people with you, or
// they're the crazy kind), they either go for you (AttackPlayer, AimAt) or back off with a threat of their own
// ("Fuck you too", "I'll get you one day"). Either way they now hold it against you: it counts toward a grudge,
// and enough of it makes them a nemesis who comes back for you (IntelEngine).

var provokeRe = regexp.MustCompile(`(?i)\bfuck (you|off|u)\b|\b(i('?ll| will| would|'?d)|gonna|going to) (kill|shoot|hurt|end|beat|fuck) (you|u|ya|your)\b|\byou('?re| are) (dead|a dead man|a dead woman|nothing)\b|\b(bitch|motherfucker|piece of shit|pendejo|puta|cabron|asshole|dickhead|punk ass)\b|\bshut (the fuck )?up\b|\bget (the fuck )?(out of my face|lost)\b`)

var backTalkRe = regexp.MustCompile(`(?i)\bfuck you\b|\b(i'?ll|i will|gonna) (get|find|see) you\b|\bwatch your back\b|\bthis (ain'?t|isn'?t) over\b|\byou'?ll (regret|pay)\b|\bremember (my|this) face\b|\bnext time\b`)

var (
	provokeMu  sync.Mutex
	provokedAt = map[string]time.Time{}
)

func provokedWhen(id string) time.Time {
	provokeMu.Lock()
	defer provokeMu.Unlock()
	return provokedAt[id]
}

// provokeNote: what the trigger adds when the player's line provokes a non-companion; "" otherwise.
func provokeNote(target, line string) string {
	if target == "" || isCompanionID(target) || !provokeRe.MatchString(line) {
		return ""
	}
	s := currentWorld()
	if s == nil {
		return ""
	}
	p, ok := s.ped(target)
	if !ok || p.Follower || p.Guard || p.Dead {
		return ""
	}
	n := npcSnapshot(target)
	if n.Police {
		return ""
	}
	provokeMu.Lock()
	provokedAt[target] = time.Now()
	provokeMu.Unlock()
	recordNemesis(p, "threatened and insulted them to their face", 12)
	// the odds, as they see them
	var odds []string
	if playerHasGun(s) && !p.Armed {
		odds = append(odds, playerName()+" has a gun in hand and you don't")
	}
	comp := 0
	for _, q := range s.Peds {
		if (q.Follower || q.Guard) && !q.Dead && s.distToPlayer(q) < 20 {
			comp++
		}
	}
	if comp > 0 {
		odds = append(odds, fmt.Sprintf("%s has %d %s with them", playerName(), comp, map[bool]string{true: "person", false: "people"}[comp == 1]))
	}
	if p.Armed {
		odds = append(odds, "you're armed")
	}
	o := "It's just you and them."
	if len(odds) > 0 {
		o = "The odds: " + strings.Join(odds, "; ") + "."
	}
	go watchBackTalk(target)
	return " (" + playerName() + " just threatened and insulted you. You don't let that slide. " + o +
		" If you like your chances (or you're the type who doesn't care), go for them: AttackPlayer, or AimAt if you have a gun. If you're outgunned or outnumbered, back off, but make it clear this isn't over (\"fuck you too\", \"I'll get you one day\"). Either way you hate them now.)"
}

// watchBackTalk: their answer threatened back without a fight: the grudge grows (a nemesis in the making).
func watchBackTalk(id string) {
	for i := 0; i < 20; i++ {
		time.Sleep(1500 * time.Millisecond)
		h := npcSnapshot(id).History
		if len(h) == 0 {
			continue
		}
		last := h[len(h)-1]
		if last.Speaker == playerName() || last.Speaker == "player" || last.Time.Before(provokedWhen(id)) {
			continue
		}
		if backTalkRe.MatchString(last.Text) {
			if s := currentWorld(); s != nil {
				if p, ok := s.ped(id); ok {
					recordNemesis(p, "threatened them, and they swore they'd get even", 18)
				}
			}
			addMemory(id, playerName()+" threatened and insulted you to your face. You swore you'd get even. This isn't over.")
		} else {
			addMemory(id, playerName()+" threatened and insulted you to your face. You won't forget it.")
		}
		return
	}
}
