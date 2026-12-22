package main

// bankslots.go (2.1.73): room in the Inworld / ElevenLabs account for voice-bank clones. A plan holds a set number of
// custom voices (Inworld's: 100) and ViceNet's own designed and street-sample voices can fill it, so the clones of the
// game's voice-bank recordings can't be made and people keep their designed voices. Freeing slots deletes ViceNet's
// own voices (oldest first) from the account: never voice-bank clones, voices you imported or voices you set for
// someone yourself.

import (
	"sort"
	"strings"
	"sync"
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
	if len(cand) < n {
		seen := map[string]bool{}
		for _, c := range cand {
			seen[c.ID] = true
		}
		for _, o := range orphanVoices(provider, cand) {
			if !seen[o.ID] {
				seen[o.ID] = true
				cand = append(cand, o)
			}
		}
	}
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
	orphanDrop(provider, ids)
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

// orphanVoices (2.2.4): ViceNet-made voices still in the account that ViceNet has lost track of (its records of them
// were cleared, or made by an older version): "0 of ViceNet's inworld voices deleted to make room" while the plan's
// 100 were full, and nobody got their own game voice. Read from the account itself; only voices with "vicenet" in
// their id or name, never one somebody still speaks with (their first voice, a voice you set, a voice-bank clone),
// the ones nobody uses first.
var (
	orphanMu    sync.Mutex
	orphanAt    = map[string]time.Time{}
	orphanCache = map[string][]slotVoice{}
)

// orphanDrop: voices deleted (or found gone) come off the cached list.
func orphanDrop(provider string, ids []string) {
	gone := map[string]bool{}
	for _, id := range ids {
		gone[id] = true
	}
	orphanMu.Lock()
	keep := orphanCache[provider][:0:0]
	for _, v := range orphanCache[provider] {
		if !gone[v.ID] {
			keep = append(keep, v)
		}
	}
	orphanCache[provider] = keep
	orphanMu.Unlock()
}

func orphanVoices(provider string, have []slotVoice) []slotVoice {
	orphanMu.Lock()
	if t, ok := orphanAt[provider]; ok && time.Since(t) < 10*time.Minute {
		out := append([]slotVoice(nil), orphanCache[provider]...)
		orphanMu.Unlock()
		return out
	}
	orphanAt[provider] = time.Now()
	orphanMu.Unlock()
	list, err := accountVoices(provider, nil)
	if err != nil {
		logf("voice slots: the %s account's voice list couldn't be read: %v", provider, err)
		return nil
	}
	skip := map[string]bool{}
	for _, v := range have {
		skip[v.ID] = true
	}
	cloneMu.Lock()
	for k, id := range clones {
		if strings.HasPrefix(k, provider+"|") && strings.Contains(k, "|bank:") {
			skip[id] = true
		}
	}
	cloneMu.Unlock()
	cfgMu.RLock()
	for _, v := range cfg.VoiceOverrides {
		if _, id, ok := strings.Cut(v, "|"); ok {
			skip[id] = true
		}
		skip[v] = true
	}
	cfgMu.RUnlock()
	used := map[string]bool{}
	for _, x := range allNPCs() {
		if _, v, ok := strings.Cut(x.FirstVoice, "|"); ok {
			used[v] = true
		}
	}
	var unused, inUse []slotVoice
	for _, v := range list {
		if skip[v.ID] || v.Kind == "system" {
			continue
		}
		if !strings.Contains(strings.ToLower(v.ID+" "+v.Name), "vicenet") {
			continue
		}
		if used[v.ID] {
			inUse = append(inUse, slotVoice{ID: v.ID})
		} else {
			unused = append(unused, slotVoice{ID: v.ID})
		}
	}
	logf("voice slots: %d ViceNet voices in the %s account that ViceNet had lost track of (%d not used by anyone)", len(unused)+len(inUse), provider, len(unused))
	out := append(unused, inUse...)
	orphanMu.Lock()
	orphanCache[provider] = append([]slotVoice(nil), out...)
	orphanMu.Unlock()
	return out
}

// forgetVoiceID (2.2.4): a voice the account no longer has (deleted to make room, or by you): every clone and first
// voice that pointed at it is dropped, so the person's own voice is made again and used from then on.
func forgetVoiceID(provider, id string) {
	if id == "" {
		return
	}
	n := 0
	cloneMu.Lock()
	for k, v := range clones {
		if v == id && strings.HasPrefix(k, provider+"|") {
			delete(clones, k)
			delete(cloneErr, k)
			n++
		}
	}
	cloneMu.Unlock()
	if n > 0 {
		saveClones()
	}
	for _, x := range allNPCs() {
		if _, v, ok := strings.Cut(x.FirstVoice, "|"); ok && v == id {
			withNPC(x.Key, func(y *NPC) { y.FirstVoice = "" })
			n++
		}
	}
	if n > 0 {
		logf("voice %s is gone from the %s account: the people who used it get their own voice made again", id, provider)
	}
}
