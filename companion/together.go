package main

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// (2.1.90) How long a companion has been with the player, and what really happened while they were together.
// Natasha talked about "last night at the club" after four game days at the player's side the whole time, at
// no club. Now every companion's prompt says how long they've been together (game time) and lists the notable
// things that happened with the player around (a robbery, a fight, a place you got to...), newest first: those
// come first when there's something worth saying, and nothing else they did "together" happened. Small stuff
// isn't worth bringing up; silence is fine. The made-up-shared-past check also catches "last night we…" now.

// noteCompanion: they're a companion now; the start is kept from the first time (game time and real time).
func noteCompanion(n *NPC) {
	if !n.CompSince.IsZero() {
		return
	}
	if gt, ok := gameNowT(); ok {
		n.CompSince = gt
	}
	n.CompSinceReal = time.Now()
}

// noteTogether: a notable event with the player around: kept for every companion near it.
func noteTogether(e Event) {
	s := currentWorld()
	if s == nil || e.Text == "" {
		return
	}
	notable := e.Importance >= 3 || e.Type == "player_destination" && strings.Contains(strings.ToLower(e.Text), "reached")
	if !notable {
		return
	}
	px, py := s.Player.X, s.Player.Y
	withPlayer := containsStr(e.Actors, "player") || (e.X == 0 && e.Y == 0) || math.Hypot(e.X-px, e.Y-py) <= 60
	if !withPlayer {
		return
	}
	gt, ok := gameNowT()
	if !ok {
		gt = time.Now()
	}
	text := truncate(e.Text, 200)
	for _, p := range s.Peds {
		if !(p.Follower || p.Guard) || p.Dead || s.distToPlayer(p) > 80 {
			continue
		}
		n := npcSnapshot(p.ID)
		if n.Key == "" {
			continue
		}
		withNPC(n.Key, func(x *NPC) {
			for i := len(x.Together) - 1; i >= 0 && i >= len(x.Together)-5; i-- {
				if x.Together[i].Text == text { // the same thing again a moment later
					return
				}
			}
			x.Together = append(x.Together, Line{Time: gt, Text: text})
			if len(x.Together) > 30 {
				x.Together = x.Together[len(x.Together)-30:]
			}
		})
	}
}

// gameSpan: a game-time span in words ("about 4 days", "about 3 hours", "a few minutes").
func gameSpan(d time.Duration) string {
	switch {
	case d >= 36*time.Hour:
		return fmt.Sprintf("about %d days", int(math.Round(d.Hours()/24)))
	case d >= 20*time.Hour:
		return "about a day"
	case d >= 90*time.Minute:
		return fmt.Sprintf("about %d hours", int(math.Round(d.Hours())))
	case d >= 45*time.Minute:
		return "about an hour"
	case d >= 10*time.Minute:
		return fmt.Sprintf("about %d minutes", int(d.Minutes())/5*5)
	}
	return "a few minutes"
}

// gameWhen: a game time in words ("Monday 2:10 PM").
func gameWhen(t time.Time) string {
	return t.Format("Monday 3:04 PM")
}

// togetherNote: for a companion's prompt.
func togetherNote(n NPC) []string {
	if !isCompanionNPC(n) {
		return nil
	}
	x := npcSnapshot(n.ID)
	gt, ok := gameNowT()
	var out []string
	if ok && !x.CompSince.IsZero() && !gt.Before(x.CompSince) {
		out = append(out, fmt.Sprintf("You've been with %s for %s now (since %s, game time), together the whole time. Before that you weren't with them. Anything you say the two of you did in that time has to be something that really happened: listed below or in your memories. If it isn't there, it didn't happen: no made-up nights out (\"last night at the club\"), trips or jobs together.",
			playerName(), gameSpan(gt.Sub(x.CompSince)), gameWhen(x.CompSince)))
	}
	if len(x.Together) > 0 {
		var l []string
		for i := len(x.Together) - 1; i >= 0 && len(l) < 8; i-- {
			t := x.Together[i]
			when := gameWhen(t.Time)
			if ok && !gt.Before(t.Time) {
				when = gameSpan(gt.Sub(t.Time)) + " ago"
			}
			l = append(l, "- "+when+": "+t.Text)
		}
		out = append(out, "What happened while you were with "+playerName()+" lately (newest first). When you've got something to say, these come first: a reaction, a joke, a worry about one of them. Only if it's notable: small stuff isn't worth bringing up, and saying nothing is fine.\n"+strings.Join(l, "\n"))
	}
	return out
}

// togetherText: the same list in plain lines, for checks and the Agency Engine.
func togetherText(n NPC) string {
	x := npcSnapshot(n.ID)
	var b strings.Builder
	for _, t := range x.Together {
		b.WriteString(t.Text)
		b.WriteByte('\n')
	}
	return b.String()
}
