package main

import "testing"

func TestAffirmRe(t *testing.T) {
	for _, s := range []string{"She's right. Place look like it don't even try.", "She’s right, Rockridge is rough", "Tiana's right.", "Exactly. This place sucks", "Facts, man.", "What he said.", "*nods* He's not wrong."} {
		if affirmThirdRe.FindStringSubmatch(s) == nil && !affirmWordRe.MatchString(s) {
			t.Errorf("missed %q", s)
		}
	}
	for _, s := range []string{"Rightly so, I'm leaving", "Yesterday was rough", "Facts don't care", "Shes gone now"} {
		if affirmThirdRe.FindStringSubmatch(s) != nil || affirmWordRe.MatchString(s) {
			t.Errorf("false hit %q", s)
		}
	}
}
