package main

import (
	"fmt"
	"hash/fnv"
	"math"
	"regexp"
	"strings"
	"time"
)

// Vice Hearts: desire (2.1.28). Sexual attraction is its own score, apart from friend / enemy / close friend: an
// enemy can still want someone, a close friend may not. Per direction ("a|b": how much a wants b, 0-100):
//   - it starts from who a is (their Sexual, Flirtatious and Perverted traits) with some personal spread, higher
//     for a partner or lover, and higher while b is dressed revealingly;
//   - flirting between them raises it, a little per line (at most 10 a game day);
//   - it goes into a's prompt for the people around them ("you're strongly attracted to X, even though you can't
//     stand them") and sets how frankly they talk about sex: like hunger or being tired, an ordinary part of life,
//     frank with partners, friends and people they want, a passing remark or innuendo with strangers.

var flirtLineRe = regexp.MustCompile(`(?i)\b(sexy|hot|gorgeous|beautiful|handsome|cute|kiss|baby|babe|daddy|mami|papi|bed|naked|horny|turn(s|ed)? me on|want you|come here|tease|flirt|damn you look|looking good|those (lips|legs|eyes))\b`)

func desireKey(a, b string) string { return a + "|" + b }

// desireBase: where a's desire for b starts (who a is, a personal spread, being together, b's outfit).
func desireBase(a, b string) float64 {
	n, ok := personaByKey(a)
	if !ok {
		n = npcSnapshot(a)
	}
	t := traitsOf(n)
	v := 25 + 0.25*float64(t["sexual"]) + 0.15*float64(t["flirtatious"]) + 0.1*float64(t["perverted"])
	h := fnv.New32a()
	h.Write([]byte(desireKey(a, b)))
	v += float64(int(h.Sum32()%31) - 15) // everyone has their type: some click, some don't
	return math.Max(0, math.Min(100, v))
}

// desireOfLocked: a's desire for b (hrtMu held).
func desireOfLocked(a, b string) float64 {
	if hrt.Desire == nil {
		hrt.Desire = map[string]float64{}
	}
	k := desireKey(a, b)
	v, ok := hrt.Desire[k]
	if !ok {
		v = desireBase(a, b)
		hrt.Desire[k] = v
	}
	if p := hrtGet(a, b); p != nil && hrtActive[p.Status] {
		v = math.Max(v, 60) // their partner or lover
	}
	return v
}

var desireDay = map[string]float64{} // "a|b|game day" -> gained today

func hrtDesireFromLine(speakerID, targetID, text string) {
	if !flirtLineRe.MatchString(text) {
		return
	}
	a, b := memKey(speakerID), memKey(targetID)
	if speakerID == "player" {
		a = "player"
	}
	if targetID == "player" {
		b = "player"
	}
	if a == "" || b == "" || a == b {
		return
	}
	hrtMu.Lock()
	defer hrtMu.Unlock()
	hrtLoad()
	day := time.Now().Format("2006-01-02")
	if s := currentWorld(); s != nil {
		day = fmt.Sprintf("%d-%d-%d", s.Clock.Yr, s.Clock.Mon, s.Clock.Day)
	}
	for _, k := range [][2]string{{a, b}, {b, a}} { // flirting is felt both ways, the one flirting more
		amt := 1.0
		if k[0] == a {
			amt = 2.0
		}
		dk := desireKey(k[0], k[1]) + "|" + day
		if desireDay[dk] >= 10 || k[0] == "player" {
			continue
		}
		desireDay[dk] += amt
		v := desireOfLocked(k[0], k[1]) // also makes the map
		hrt.Desire[desireKey(k[0], k[1])] = math.Min(100, v+amt)
	}
}

// hrtDesireContext: n's attraction to the people around them and how they talk about sex (hrtMu held).
func hrtDesireContext(n NPC) []string {
	t := traitsOf(n)
	var out []string
	sx := t["sexual"]
	switch {
	case sx >= 40:
		out = append(out, "Sex is on your mind a lot and you talk about it as easily as being hungry or tired: your needs, who you'd do, what you got up to. How frank depends on who you're with: blunt with partners, friends and people you want; a passing remark or innuendo with strangers.")
	case sx <= -40:
		out = append(out, "You rarely bring up sex; when it comes up you're private or prudish about it, though you're not shocked by it.")
	default:
		out = append(out, "Sex and your needs are an ordinary part of life, like hunger or sleep: they come up now and then, frankly with partners, friends and people you want, lightly with strangers.")
	}
	s := currentWorld()
	if s == nil {
		return out
	}
	self, ok := s.ped(n.ID)
	if !ok {
		return out
	}
	type cand struct {
		key, name string
		v         float64
	}
	var cands []cand
	if s.distToPlayer(self) < 15 {
		cands = append(cands, cand{"player", playerName(), desireOfLocked(n.Key, "player")})
	}
	for _, q := range s.Peds {
		if q.ID == n.ID || q.Dead || !q.Human || pedDist(self, q) > 15 {
			continue
		}
		k := memKey(q.ID)
		if k == "" {
			continue
		}
		cands = append(cands, cand{k, npcName(q.ID), desireOfLocked(n.Key, k)})
	}
	shown := 0
	for _, c := range cands {
		if c.v < 55 || shown >= 3 {
			continue
		}
		shown++
		how := "attracted to"
		if c.v >= 75 {
			how = "strongly attracted to (you want them)"
		}
		l := fmt.Sprintf("You're %s %s", how, c.name)
		switch lv := relationLevel(getRelation(n.Key, c.key)); lv {
		case "enemy":
			l += ", even though you can't stand them: the pull and the dislike are both real"
		case "stranger", "met once":
			l += " (you barely know them)"
		}
		if r := getRelation(n.Key, c.key); r.Affinity < -10 && !strings.Contains(l, "can't stand") {
			l += ", whatever you think of them otherwise"
		}
		out = append(out, l+". It shows in how you look at them and talk to them, as much as fits you.")
	}
	return out
}
