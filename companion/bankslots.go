package main

// bankslots.go (2.1.73): room in the Inworld / ElevenLabs account for voice-bank clones. A plan holds a set number of
// custom voices (Inworld's: 100) and ViceNet's own designed and street-sample voices can fill it, so the clones of the
// game's voice-bank recordings can't be made and people keep their designed voices. Freeing slots deletes ViceNet's
// own voices (oldest first) from the account: never voice-bank clones, voices you imported or voices you set for
// someone yourself.

import (
	"sort"
	"strings"
	"time"
)

type slotVoice struct {
	ID   string
	Made time.Time
}

// slotCandidates: ViceNet-made voices that may go, oldest first.
func slotCandidates(provider string) []slotVoice {
	keep := map[string]bool{}
	cloneMu.Lock()
	var sampleClones []string
	for k, id := range clones {
		if !strings.HasPrefix(k, provider+"|") {
			continue
		}
		if strings.Contains(k, "|bank:") {
			keep[id] = true
		} else {
			sampleClones = append(sampleClones, id)
		}
	}
	cloneMu.Unlock()
	cfgMu.RLock()
	for _, v := range cfg.VoiceOverrides {
		if _, id, ok := strings.Cut(v, "|"); ok {
			keep[id] = true
		}
		keep[v] = true
	}
	cfgMu.RUnlock()
	seen := map[string]bool{}
	var out []slotVoice
	dvMu.Lock()
	loadDesigned()
	for _, v := range dvVoices {
		if v.Provider != provider || v.Kind == "imported" || v.VoiceID == "" || keep[v.VoiceID] || seen[v.VoiceID] {
			continue
		}
		seen[v.VoiceID] = true
		out = append(out, slotVoice{v.VoiceID, v.Made})
	}
	dvMu.Unlock()
	for _, id := range sampleClones {
		if !keep[id] && !seen[id] {
			seen[id] = true
			out = append(out, slotVoice{ID: id})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Made.Before(out[j].Made) })
	return out
}

// freeVoiceSlots: deletes up to n of them from the account; the people who had them get another voice (their
// voice-bank clone once it's made).
func freeVoiceSlots(provider string, n int) (int, []string) {
	cand := slotCandidates(provider)
	if n > len(cand) {
		n = len(cand)
	}
	if n <= 0 {
		return 0, nil
	}
	ids := make([]string, n)
	for i := range ids {
		ids[i] = cand[i].ID
	}
	done, errs := deleteAccountVoices(provider, ids)
	gone := map[string]bool{}
	for _, id := range ids {
		gone[id] = true
	}
	cloneMu.Lock()
	for k, id := range clones {
		if gone[id] {
			delete(clones, k)
		}
	}
	if done > 0 {
		cloneFull[provider] = false
	}
	cloneMu.Unlock()
	saveClones()
	for _, x := range allNPCs() {
		if _, v, ok := strings.Cut(x.FirstVoice, "|"); ok && gone[v] {
			withNPC(x.Key, func(y *NPC) { y.FirstVoice = "" })
		}
	}
	logf("voice slots: %d of ViceNet's %s voices deleted to make room for voice-bank clones", done, provider)
	return done, errs
}

func voiceLimitFull(provider string) bool {
	cloneMu.Lock()
	f := cloneFull[provider]
	cloneMu.Unlock()
	return f || dvFullFor(provider)
}
