package main

import (
	"hash/fnv"
	"math"
	"regexp"
	"time"
)

// Vice Hearts: attraction (2.1.28). It's its own thing, apart from friend or enemy, and one-way: "a|b" is how attracted
// a is to b, 0-100. (2.2.66) Where it starts is worked out when asked (who a is, and a personal spread: everyone has
// their type); only what flirting has made of it is kept, so there's no record for people who just talked. It is never
// friendship, trust, a commitment or a yes. How people talk about sex is ViceNet's own (sexual.go).

// flirtLineRe: a line that really flirts with whoever it's said to ("it's hot in here", "go to bed" don't).
var flirtLineRe = regexp.MustCompile(`(?i)(\byou('re| are| look| looking)?( so| really| pretty| damn| fucking| even)* (sexy|hot|gorgeous|beautiful|handsome|cute|good|fine|stunning|pretty)\b|\bdamn,? you look|\blooking good\b|\b(kiss me|kiss you|turn(s|ed)? me on|i want you|i like you|into you|flirt\w*|be my (girl|man|boyfriend|girlfriend)|go out with me|take you out|on a date|your (lips|legs|eyes|smile))\b)`)

func desireKey(a, b string) string { return a + "|" + b }

// desireBase: where a's attraction to b starts.
func desireBase(a, b string) float64 {
	n, ok := personaByKey(a)
	if !ok {
		n = npcSnapshot(a)
	}
	t := traitsOf(n)
	v := 25 + 0.25*float64(t["sexual"]) + 0.15*float64(t["flirtatious"]) + 0.1*float64(t["perverted"])
	h := fnv.New32a()
	h.Write([]byte(desireKey(a, b)))
	v += float64(int(h.Sum32()%31) - 15)
	return math.Max(0, math.Min(100, v))
}

// desireOfLocked: a's attraction to b (hrtMu held). Reading it keeps nothing.
func desireOfLocked(a, b string) float64 {
	if v, ok := hrt.Desire[desireKey(a, b)]; ok {
		return v
	}
	return desireBase(a, b)
}

var desireDay = map[string]float64{} // "a|b|game day" -> gained today

func romDay() string {
	if g, ok := gameNowT(); ok {
		return g.Format("2006-01-02")
	}
	return time.Now().Format("2006-01-02")
}

// romFlirted: a flirt they welcomed moves their interest in the player, three times a game day at most.
func romFlirted(key string) {
	for i := 0; i < 3; i++ {
		if _, fresh := applyRel(key, "flirt:"+key+":"+romDay()+":"+string(rune('a'+i)), "flirting", "romance", "", nil, RewardCtx{Romantic: true}); fresh {
			return
		}
	}
}

// hrtDesireFromLine: a line that flirts with someone it could mean something to.
func hrtDesireFromLine(speakerID, targetID, text string) {
	if !pluginEnabled("hearts") || !flirtLineRe.MatchString(text) {
		return
	}
	a, b := relKey(speakerID), relKey(targetID)
	if a == "" || b == "" || a == b || romFits(a, b) != nil {
		return
	}
	day := romDay()
	hrtMu.Lock()
	hrtLoad()
	for _, k := range [][2]string{{a, b}, {b, a}} { // felt both ways, by the one flirting more
		amt := 1.0
		if k[0] == a {
			amt = 2
		}
		dk := desireKey(k[0], k[1]) + "|" + day
		if desireDay[dk] >= 10 || k[0] == "player" {
			continue
		}
		desireDay[dk] += amt
		hrt.Desire[desireKey(k[0], k[1])] = math.Min(100, desireOfLocked(k[0], k[1])+amt)
		hrtDirty = true
	}
	drawn := b == "player" || desireOfLocked(b, a) >= 35 // someone who feels nothing for the player isn't won by a line
	hrtMu.Unlock()
	if a == "player" && drawn {
		romFlirted(b)
	} else if b == "player" {
		romFlirted(a)
	}
}
