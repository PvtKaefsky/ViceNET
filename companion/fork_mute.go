package main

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
