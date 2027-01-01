package main

// (2.5.10) Native Speech Recognition: one canonical occurrence per spoken line. ViceNet.asi already ties a line's
// subtitle to its speech object when it can (same speaker, within 2 s); what it couldn't tie arrives here as a
// subtitle-only occurrence and is merged by nativeSpeechMatchScore. Two speech objects are never merged (each is
// a line of its own: repeated greetings, two people at once), different confirmed speakers never, and matching
// words alone never decide.

import (
	"fmt"
	"strings"
	"time"
)

var nsrAliases = map[string]string{} // a merged occurrence's ID -> the canonical one (under nsm.mu)
var nsrParts = map[string]int{}      // canonical ID -> reports still open (speech object, subtitle)

func normalizeNativeText(s string) string {
	s = strings.ToLower(cleanNativeSpeechText(s))
	return strings.Trim(s, " .!?,;:-\"'")
}

// nativeSpeechMatchScore: issue-plan scoring; 0 = can't be the same line
func nativeSpeechMatchScore(a, b NativeSpeech) float64 {
	if a.Session != b.Session || a.Chain != b.Chain {
		return 0
	}
	if a.SpeakerResolved && b.SpeakerResolved && a.SpeakerID != b.SpeakerID {
		return 0
	}
	delta := a.StartedAt.Sub(b.StartedAt)
	if delta < 0 {
		delta = -delta
	}
	if delta > 1200*time.Millisecond {
		return 0
	}
	score := 0.0
	if a.ID != "" && a.ID == b.ID {
		score += 10
	}
	if a.SpeakerID != "" && a.SpeakerID == b.SpeakerID || a.RawSpeakerID != 0 && a.RawSpeakerID == b.RawSpeakerID {
		score += 3
	}
	if a.TextKey != 0 && a.TextKey == b.TextKey {
		score += 3
	}
	if a.VoiceHash != 0 && a.VoiceHash == b.VoiceHash {
		score += 1
	}
	if na := normalizeNativeText(a.Text); na != "" && na == normalizeNativeText(b.Text) {
		score += 2
	}
	if delta < 250*time.Millisecond {
		score += 2
	}
	return score
}

// findNativeSpeechMatch: the active occurrence a new report belongs to (nil: it's a line of its own). Only a
// subtitle-only report and a speech object pair up; a speaker (or the exact text key) must agree.
func findNativeSpeechMatch(sp *NativeSpeech) *NativeSpeech {
	var best *NativeSpeech
	bestScore := 0.0
	for _, o := range nsm.active {
		if o.ID == sp.ID || !o.EndedAt.IsZero() {
			continue
		}
		if (o.Source == "subtitle") == (sp.Source == "subtitle") {
			continue // two speech objects (or two subtitles) are two lines
		}
		sameSpeaker := sp.SpeakerResolved && o.SpeakerResolved && sp.SpeakerID == o.SpeakerID
		sameKey := sp.TextKey != 0 && sp.TextKey == o.TextKey
		sameRaw := sp.RawSpeakerID != 0 && sp.RawSpeakerID == o.RawSpeakerID // (2.5.12) the game's own id, placed or not
		if !sameSpeaker && !sameKey && !sameRaw {
			continue
		}
		if o.Text != "" && sp.Text != "" && normalizeNativeText(o.Text) != normalizeNativeText(sp.Text) {
			continue // the same person saying two different things
		}
		if sc := nativeSpeechMatchScore(*o, *sp); sc >= 5 && sc > bestScore {
			best, bestScore = o, sc
		}
	}
	return best
}

// mergeNativeSpeech: a new report: onto the occurrence it belongs to, or a new occurrence
func mergeNativeSpeech(sp *NativeSpeech) {
	nsm.mu.Lock()
	if m := findNativeSpeechMatch(sp); m != nil {
		nsrAliases[sp.ID] = m.ID
		nsrParts[m.ID]++
		absorbNativeSpeech(m, sp)
		nsm.mu.Unlock()
		nsrDiag.merged.Add(1)
		updateNativeSpeechSubtitle(m)
		return
	}
	nsm.seq++
	sp.seq = nsm.seq
	nsm.active[sp.ID] = sp
	nsrParts[sp.ID] = 1
	nsm.mu.Unlock()
	nsrDiag.occurrences.Add(1)
	if sp.IsViceNETGenerated && !sp.markerHit {
		nsrDiag.viceNetSuppressed.Add(1) // ViceNet's own lip-sync line: kept for diagnostics only
		return
	}
	if sp.SpeakerResolved && !sp.IsPlayer {
		reserveNativeConversationTurn(sp.SpeakerID)
	}
	showNativeSpeechSubtitle(sp)
}

// absorbNativeSpeech: what the second report knows, onto the canonical one (under nsm.mu). The game's own words
// beat a key's text and a transcription; a confirmed listener beats an inferred one.
func absorbNativeSpeech(m, o *NativeSpeech) {
	m.UpdatedAt = time.Now()
	if o.Text != "" && (m.Text == "" || textRank(o.TextSource) > textRank(m.TextSource)) {
		m.Text, m.TextSource = o.Text, o.TextSource
		cancelWhisperFallback(m.ID)
	}
	if !m.SpeakerResolved && o.SpeakerResolved {
		m.SpeakerID, m.SpeakerResolved, m.IsPlayer = o.SpeakerID, true, o.IsPlayer
	}
	if o.RecipientID != "" && recipientRank(o.RecipientConfidence) > recipientRank(m.RecipientConfidence) {
		m.RecipientID, m.RecipientResolved, m.RecipientConfidence = o.RecipientID, o.RecipientResolved, o.RecipientConfidence
	}
	if o.SpeakerTag != "" {
		m.SpeakerTag = o.SpeakerTag
	}
	if o.Source == "subtitle" {
		m.SubtitleSeen = true
		if o.Category != "" && o.Category != "unknown" {
			m.Category = o.Category
			m.IsScripted, m.IsMedia, m.IsCutscene = o.IsScripted, o.IsMedia, o.IsCutscene
		}
	}
	if m.TextKey == 0 {
		m.TextKey = o.TextKey
	}
	if m.VoiceHash == 0 {
		m.VoiceHash = o.VoiceHash
	}
	m.Muted = m.Muted || o.Muted
	m.Audible = nativeSpeechWasAudible(m)
	m.AudienceIDs = unionIDs(m.AudienceIDs, o.AudienceIDs)
}

func textRank(src string) int {
	switch src {
	case "memory", "subtitle":
		return 3
	case "label":
		return 2
	case string(DialogueFallbackSTT):
		return 1
	}
	return 0
}

func recipientRank(c string) int {
	switch NativeRecipientConfidence(c) {
	case RecipientNative:
		return 5
	case RecipientSubtitle:
		return 4
	case RecipientContext:
		return 3
	case RecipientInferred:
		return 2
	}
	return 0
}

func canonicalNativeID(id string) string {
	if c, ok := nsrAliases[id]; ok {
		return c
	}
	return id
}

// updateNativeSpeech: more of the same line (its words appeared, its subtitle came, a listener was found)
func updateNativeSpeech(id string, it nativeSpeechItem) {
	w := it.w
	o := newNativeSpeechLocked(id, it) // world and people looked up before the lock
	nsm.mu.Lock()
	sp := nsm.active[canonicalNativeID(id)]
	if sp == nil {
		nsm.mu.Unlock()
		// the start was lost (a full queue): this report is the start now
		if w.Text != "" || w.Speaker != "" || w.Player {
			mergeNativeSpeech(newNativeSpeech(id, it))
		}
		return
	}
	absorbNativeSpeech(sp, o)
	if w.Muted {
		sp.Muted = true
	}
	sp.Audible = nativeSpeechWasAudible(sp)
	nsm.mu.Unlock()
	updateNativeSpeechSubtitle(sp)
}

// newNativeSpeechLocked: a report's own fields (no audience); called before nsm.mu is taken
func newNativeSpeechLocked(id string, it nativeSpeechItem) *NativeSpeech {
	w := it.w
	o := &NativeSpeech{ID: id, Session: it.session, Chain: it.chain, Source: w.Src, Category: w.Cat, StartedAt: it.at,
		TextKey: uint32(w.Key), VoiceHash: uint32(w.Voice), Muted: w.Muted, SpeakerTag: strings.TrimSpace(w.Name)}
	o.IsScripted, o.IsMedia, o.IsCutscene = w.Cat == "scripted", w.Cat == "media", w.Cat == "cutscene"
	resolveNativeSpeaker(o, w)
	resolveNativeRecipientNoInfer(o, w)
	if t := cleanNativeSpeechText(w.Text); t != "" {
		o.Text, o.TextSource = t, w.TextSrc
	}
	return o
}

// finalizeNativeSpeechByID: one report of the line ended; the line ends with its last open report
func finalizeNativeSpeechByID(id string, interrupted bool) {
	nsm.mu.Lock()
	cid := canonicalNativeID(id)
	sp := nsm.active[cid]
	if sp == nil {
		nsm.mu.Unlock()
		return
	}
	delete(nsrAliases, id)
	if nsrParts[cid]--; nsrParts[cid] > 0 && id != cid {
		nsm.mu.Unlock()
		return // the subtitle ran out; the line itself is still being spoken
	}
	nsm.mu.Unlock()
	finalizeNativeSpeech(sp, interrupted)
}

// finalizeNativeSpeech: the line is over. Who was there while it was said is added to the audience; a line still
// waiting for its hybrid transcription waits (up to 15 s) before it is written down.
func finalizeNativeSpeech(sp *NativeSpeech, interrupted bool) {
	nsm.mu.Lock()
	if !sp.EndedAt.IsZero() {
		nsm.mu.Unlock()
		return
	}
	sp.EndedAt = time.Now()
	sp.Phase = "end"
	sp.DurationMS = int(sp.EndedAt.Sub(sp.StartedAt) / time.Millisecond)
	if interrupted {
		sp.Interrupted = true
	}
	sp.Audible = nativeSpeechWasAudible(sp)
	wait := sp.Text == "" && fallbackPending(sp.ID)
	nsm.mu.Unlock()
	if s := currentWorld(); s != nil && sp.SpeakerResolved {
		aud := captureNativeSpeechAudience(sp, s)
		nsm.mu.Lock()
		sp.AudienceIDs = unionIDs(sp.AudienceIDs, aud)
		nsm.mu.Unlock()
	}
	if sp.SpeakerResolved && !sp.IsPlayer {
		releaseNativeConversationTurn(sp.SpeakerID)
	}
	endNativeSpeechSubtitle(sp)
	if wait {
		return // mergeWhisperFallback or expireNativeSpeech completes it
	}
	completeNativeSpeech(sp)
}

// completeNativeSpeech: out of the active set, into the recent list; then written down once, and what follows from it
func completeNativeSpeech(sp *NativeSpeech) {
	nsm.mu.Lock()
	if _, ok := nsm.active[sp.ID]; !ok {
		nsm.mu.Unlock()
		return
	}
	delete(nsm.active, sp.ID)
	delete(nsrParts, sp.ID)
	for k, v := range nsrAliases {
		if v == sp.ID {
			delete(nsrAliases, k)
		}
	}
	nsm.recent = append(nsm.recent, sp)
	if len(nsm.recent) > 300 {
		nsm.recent = nsm.recent[len(nsm.recent)-300:]
	}
	nsm.mu.Unlock()
	cancelWhisperFallback(sp.ID)
	if !isCurrentNativeSpeechSession(sp.Session, sp.Chain) {
		return // the session or chain changed while it was spoken: nothing is written anywhere
	}
	if sp.IsViceNETGenerated || sp.Text == "" {
		if sp.Text == "" {
			nsrDiag.noText.Add(1) // a grunt, a mumble, police radio: nothing made up for it
		}
		return
	}
	noteNativeLine(sp)
	if sp.IsMedia {
		noteNativeMediaLine(sp)
		return
	}
	m := classifyNativeSpeechMeaning(sp)
	nsm.mu.Lock()
	sp.Meaning = m
	nsm.mu.Unlock()
	if sp.SpeakerResolved && !sp.IsCutscene && nativeCommittable(sp) {
		cid := attachSpeechToConversation(sp)
		nsm.mu.Lock()
		sp.ConversationID = cid
		nsm.mu.Unlock()
	}
	commitNativeSpeechDialogue(sp)
	if sp.Committed {
		recordNativeSpeechExperience(sp)
		if sp.VoiceHash != 0 && sp.SpeakerResolved && !sp.IsPlayer && !sp.FallbackSpeaker {
			nsrCorrelateVoiceBankRecord(sp)
		}
		publishNativeSpeechEvent(sp)
	}
}

// noteNativeLine (2.5.12): every game line with words, once, in the session log and the Live Feed, whoever said it
// (placed or not), so it can be seen that they arrive and what came of them
func noteNativeLine(sp *NativeSpeech) {
	to := ""
	if sp.RecipientID != "" && confirmedRecipient(sp.RecipientConfidence) {
		to = " → " + npcNameOrPlayer(sp.RecipientID)
	}
	src := sp.Category
	if sp.SubtitleSeen {
		src += ", subtitle"
	}
	docWrite("nsr", fmt.Sprintf("line: %s%s (%s): %q", nativeWho(sp), to, src, sp.Text))
	publish("vanilla", nativeWho(sp)+to, fmt.Sprintf("%q [game line, %s]", sp.Text, sp.Category), nil)
	nsrDiag.lines.Add(1)
}

// expireNativeSpeech: lines whose end never came (lost) end after 25 s; a line waiting for its transcription
// is written down without it after 15 s (or not at all, having no words)
func expireNativeSpeech() {
	now := time.Now()
	var end, done []*NativeSpeech
	nsm.mu.RLock()
	for _, sp := range nsm.active {
		switch {
		case sp.EndedAt.IsZero() && now.Sub(sp.UpdatedAt) > 25*time.Second:
			end = append(end, sp)
		case !sp.EndedAt.IsZero() && now.Sub(sp.EndedAt) > 15*time.Second:
			done = append(done, sp)
		}
	}
	nsm.mu.RUnlock()
	for _, sp := range end {
		finalizeNativeSpeech(sp, false)
	}
	for _, sp := range done {
		completeNativeSpeech(sp)
	}
}

func unionIDs(a, b []string) []string {
	if len(b) == 0 {
		return a
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(a)+len(b))
	for _, x := range append(append([]string{}, a...), b...) {
		if x != "" && !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// ---------------------------------------------------------------- media (TV, radio, songs)

var nsrMediaAt time.Time

// noteNativeMediaLine: a TV or radio line belongs to nobody standing there. At most one "on a TV or radio nearby"
// context a minute, never a person's line, never a relationship.
func noteNativeMediaLine(sp *NativeSpeech) {
	nsrDiag.media.Add(1)
	if !C().NativeRecordConversations || time.Since(nsrMediaAt) < time.Minute {
		return
	}
	nsrMediaAt = time.Now()
	emitEvent("short_lived_event", map[string]any{"what": "tv_radio", "text": sp.Text, "source": "native_speech"}, "", "",
		EmitOpts{Text: "On a TV or radio nearby: \"" + truncate(sp.Text, 140) + "\"", ShortLived: true, Importance: 1, Source: "game", TTL: 3 * time.Minute})
}
