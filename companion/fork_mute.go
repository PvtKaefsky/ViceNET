package main

import "time"

// lineVolume returns how loud a line is played. A voice volume of 0 mutes every AI voice, the narrator included.
func lineVolume(c Config, u *utterance) float64 {
	if c.Volume <= 0 {
		return 0
	}
	if u.narrator && c.NarratorVolume > 0 {
		return c.NarratorVolume
	}
	return c.Volume * volGain(u.vol) * radioBoost(u.id, u.vol)
}

// maySampleNow reports whether an NPC may be asked to speak a game line for its voice sample.
func maySampleNow(id string) bool {
	return C().Volume > 0 && !pedProtected(id) && gameActive() && !time.Now().Before(lastAISpeech.Get().Add(500*time.Millisecond))
}
