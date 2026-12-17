package main

import "testing"

func TestGunHandRegex(t *testing.T) {
	yes := []string{"take this gun", "take this gun, its yours", "here, this is your gun", "take the gun from me. its still in my hands", "camila, take this gun noww", "use this gun instead", "dont ask questions. TAKE THIS GUN"}
	no := []string{"hold your gun steady", "put the gun down", "nice gun", "take it easy"}
	for _, s := range yes {
		if !gunHandRe.MatchString(s) || !gunWordRe.MatchString(s) {
			t.Errorf("should hand over: %q", s)
		}
	}
	for _, s := range no {
		if gunHandRe.MatchString(s) && gunWordRe.MatchString(s) {
			t.Errorf("should not: %q", s)
		}
	}
	for _, r := range []string{"Nah, keep it.", "I'm good, Jason.", "It's still in your hands, so hold it out."} {
		if !gunRefuseRe.MatchString(r) {
			t.Errorf("refusal missed: %q", r)
		}
	}
	for _, r := range []string{"Another one? Jason, I already got one. I'm not a coat rack.", "Safety's on, right? Don't want to shoot my own foot out here.", "*holds my hand out* Give it here."} {
		if gunRefuseRe.MatchString(r) {
			t.Errorf("not a refusal: %q", r)
		}
	}
}
