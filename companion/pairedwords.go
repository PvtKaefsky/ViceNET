package main

import "strings"

// pairedOffer: what the AI reads about the two-person animations: the names this game has, and what those that need it are.
func pairedOffer(names string) string {
	have := map[string]bool{}
	for _, n := range strings.Split(names, ",") {
		have[strings.TrimSpace(n)] = true
	}
	var l []string
	for _, w := range [][2]string{
		{"kiss", "short and tender"}, {"passionate kiss", "deep, some seconds"}, {"long kiss", "a deep one that goes on until the player moves away"},
		{"playful hug", "a cheerful one"}, {"holding hug", "holding each other until the player moves away"},
		{"long fist bump", "a routine for good friends"}, {"dap up", "two slaps of the hands and a fist bump, a greeting among friends"}, {"celebrate", "you both cheer about good news"}, {"dance", "a few seconds of it"},
		{"play around", "teasing pokes, only for a couple"}, {"playful touch", "a hand on the cheek, close, only for a couple"},
	} {
		if have[w[0]] {
			l = append(l, w[0]+" = "+w[1])
		}
	}
	if len(l) == 0 {
		return "one of: " + names
	}
	return "one of: " + names + " (" + strings.Join(l, ", ") + ": take the one that fits what you say and who they are to you)"
}

// pairedAlias: other words for one of them. The words for kisses count only where nothing else is named ("a long hug"
// was a long kiss), and a kiss on the cheek never becomes one on the lips. only: that one or nothing.
func pairedAlias(name string) (want []string, only bool) {
	has := func(l ...string) bool {
		for _, w := range l {
			if strings.Contains(name, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("cheek"):
		return []string{"kiss on the cheek"}, true
	case has("hug", "embrace", "cuddle"):
		if has("long", "hold", "lasting") {
			return []string{"holding hug", "hug"}, true
		}
		if has("playful") {
			return []string{"playful hug", "hug"}, true
		}
		return []string{"hug"}, false
	case has("fist", "bump"):
		if has("long", "routine") {
			return []string{"long fist bump", "fist bump"}, true
		}
		return nil, false
	case has("shake", "dap", "high five"):
		return []string{"dap up", "handshake"}, false
	case has("cheer", "celebrat"):
		return []string{"celebrate"}, false
	case has("long", "lasting", "make out", "making out", "makeout"):
		return []string{"long kiss", "passionate kiss"}, false
	case has("passion", "deep", "french"):
		return []string{"passionate kiss"}, false
	}
	return nil, false
}

// kissFit: does this pair make up for the two people's heights (plugin/src/kissfit.h), and where the second one then
// stands in millimetres: further ahead than Lucia, or the faces go into each other, and to the side, so that the noses
// pass. Only these three clips, with Jason's half on the anchor.
func kissFit(a pairedAnim) (fit, gap, side int) {
	const d = "gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@kissing@"
	if a.Loop || !strings.EqualFold(a.ClipA, "lucia_0_intro_action") || !strings.EqualFold(a.ClipB, "jason_0_intro_action") ||
		!strings.EqualFold(a.DictA, a.DictB) {
		return 0, 0, 0
	}
	switch strings.ToLower(a.DictA) {
	case d + "tender_kiss":
		return 1, 50, 15
	case d + "passionate_kiss", strings.Replace(d, "@kissing@", "@hold@kissing@", 1) + "passionate_kiss@var01":
		return 1, 45, 0
	}
	return 0, 0, 0
}
