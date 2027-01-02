package main

// (2.5.10) Native Speech Recognition: who actually heard a line. The listener the game names and the people in
// earshot are kept apart. The audience is taken while the line is said (at its start, and everyone still there
// at its end), so someone who walks up five minutes later never knows what was said before they came
// (heardAroundFor uses it instead of where people are now).

import "time"

// estimateNativeSpeechAudibility: how far this line carries (m). Ordinary speech: the hearing radius x1.5 (as
// the dialogue log has always used); in a quiet interior a little less, in a loud social place less again.
func estimateNativeSpeechAudibility(sp *NativeSpeech) float64 {
	r := C().HearingRadius
	if r < 10 {
		r = 10
	}
	r *= 1.5
	if sp.Interior > 0 {
		if k, _ := placeKind(sp.X, sp.Y, sp.Interior); k == "social" {
			r *= 0.6 // music and a crowd
		}
	}
	return r
}

// canNPCHearNativeSpeech: in range of the speaker and not shut away from them (car windows up, another building,
// inside while they're outside), and there when it was said
func canNPCHearNativeSpeech(speaker, candidate Ped, sp *NativeSpeech) bool {
	if candidate.Dead || !candidate.Human || unconscious(candidate) {
		return false
	}
	if dist(candidate.X, candidate.Y, candidate.Z, speaker.X, speaker.Y, speaker.Z) > estimateNativeSpeechAudibility(sp) {
		return false
	}
	return !isolatedFromPedSense(candidate, speaker)
}

// captureNativeSpeechAudience: the people (and "player") who could hear the line right now. Not the speaker. A
// muted line (ViceNet silenced it) has no audience.
func captureNativeSpeechAudience(sp *NativeSpeech, s *Snapshot) []string {
	if s == nil || !sp.SpeakerResolved || sp.Muted || sp.IsMedia {
		return nil
	}
	var speaker Ped
	if sp.IsPlayer {
		speaker = Ped{ID: "player", X: s.Player.X, Y: s.Player.Y, Z: s.Player.Z, Human: true, Veh: s.Player.Veh}
		in := s.Player.Interior
		speaker.Int = &in
	} else {
		p, ok := s.ped(sp.SpeakerID)
		if !ok {
			return nil
		}
		speaker = p
	}
	out := make([]string, 0, 8)
	if !sp.IsPlayer {
		r := estimateNativeSpeechAudibility(sp)
		if dist(s.Player.X, s.Player.Y, s.Player.Z, speaker.X, speaker.Y, speaker.Z) <= r && !isolated(speaker, s.Player.X, s.Player.Y, s.Player.Z, s.Player.Interior) {
			out = append(out, "player")
		}
	}
	for _, p := range s.Peds {
		if p.ID == speaker.ID {
			continue
		}
		if canNPCHearNativeSpeech(speaker, p, sp) {
			out = append(out, p.ID)
		}
	}
	return out
}

// resolveNativeSpeechWitnesses: the audience members ViceNet keeps (persistent people, companions, anyone talked
// to lately): the ones whose history, memories and experiences a line can reach
func resolveNativeSpeechWitnesses(sp *NativeSpeech) []string {
	var out []string
	for _, id := range sp.AudienceIDs {
		if id == "player" || id == sp.SpeakerID || id == sp.RecipientID {
			continue
		}
		n := npcSnapshot(id)
		if n.Key == "" || n.Deceased {
			continue
		}
		if n.Persistent || isCompanionNPC(n) || time.Since(n.LastTalk) < 10*time.Minute {
			out = append(out, id)
		}
	}
	return out
}

// npcHeardNativeLine: this person said it, was its listener, or was in its recorded audience
func npcHeardNativeLine(npcID string, line DLine) bool {
	if npcID == "" {
		return false
	}
	if line.SpeakerID == npcID || line.TargetID == npcID {
		return true
	}
	for _, a := range line.AudienceIDs {
		if a == npcID {
			return true
		}
	}
	return false
}

func npcParticipatedOrHeard(npcID string, sp *NativeSpeech) bool {
	if npcID == sp.SpeakerID || npcID == sp.RecipientID {
		return true
	}
	for _, a := range sp.AudienceIDs {
		if a == npcID {
			return true
		}
	}
	return false
}

// nativeSpeechWasAudible: played out loud (ViceNet didn't silence it) and not TV or radio
func nativeSpeechWasAudible(sp *NativeSpeech) bool {
	return !sp.Muted && !sp.IsMedia
}

// nsrMarkSpeechInterrupted: ended early (ViceNet stopped it, or the game cut it off)
func nsrMarkSpeechInterrupted(sp *NativeSpeech) { sp.Interrupted = true }

// shouldPersistInterruptedSpeech: an interrupted line isn't taken as heard in full: it stays in the dialogue log
// (what was being said), but nobody remembers it or has their relationship changed by it
func shouldPersistInterruptedSpeech(sp *NativeSpeech) bool { return !sp.Interrupted }
