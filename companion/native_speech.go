package main

// (2.5.10) Native Speech Recognition (NSR, issue #183). The game keeps each spoken line's own words in memory
// while it plays, with who says it and to whom; ViceNet.asi reads them there (plugin/src/native_speech*.h) and
// sends "nspeech" lines. This is the one pipeline they go through:
//
//   ViceNet.asi  -> handleNativeSpeechLine (the game-line worker: decode, stamp session and chain, queue; nothing
//                   slow) -> the NSR worker: processNativeSpeech -> mergeNativeSpeech (one occurrence per line,
//                   whatever reported it) -> subtitle (shown at once, updated in place) -> at the line's end:
//                   audience -> conversation -> commitNativeSpeechDialogue (once) -> experiences, relationships,
//                   vanilla_line (the one event reactions come from).
//
// Modes (game_speech_recognition_mode): native (default), hybrid (native first; speech-to-text only for a line
// the game held no words for, attributable to that one line), legacy_stt (speech-to-text on the game's audio, as
// before 2.5.10), off. Voice harvesting, the player's microphone, push-to-talk, lip sync, ducking: untouched.

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------- settings

func gameSpeechRecognitionMode() string {
	c := C()
	if !c.LogVanillaSpeech {
		return "off" // the game's own lines aren't logged at all: nothing is recognised either
	}
	switch c.GameSpeechRecognitionMode {
	case "native", "hybrid", "legacy_stt", "off":
		return c.GameSpeechRecognitionMode
	}
	return "native"
}

func nativeSpeechWanted() bool {
	m := gameSpeechRecognitionMode()
	return m == "native" || m == "hybrid"
}

// sendNativeSpeechSettings: NSRCFG <speech> <subtitles> <cutscenes> <diagnostics> to ViceNet.asi
func sendNativeSpeechSettings() {
	c := C()
	on := nativeSpeechWanted()
	sendCmd("NSRCFG", b01(on), b01(on), b01(on && c.NativeCutsceneContext), b01(on && c.NativeSpeechDiagnostics))
}

// ---------------------------------------------------------------- session and chain

// resetNativeSpeechSession: a new game session (hello) or the game gone: nothing of before carries over
func resetNativeSpeechSession() {
	nsm.mu.Lock()
	nsm.sessN++
	nsm.session = fmt.Sprintf("s%d", nsm.sessN)
	nsm.chain = currentChainName()
	nsm.active = map[string]*NativeSpeech{}
	nsm.markers = nil
	nsrAliases, nsrParts = map[string]string{}, map[string]int{}
	nsm.mu.Unlock()
	clearNativeSpeechConversations()
	clearNativeSpeechReactionQueue()
	clearNativeSpeechEntityMappings()
	nsrDiag.sessionResets.Add(1)
}

// resetNativeSpeechChain: the save chain changed: every chain-scoped cache goes, and anything still queued from
// the old chain is dropped when it's reached (its chain no longer matches)
func resetNativeSpeechChain() {
	resetNativeSpeechSession()
	nsm.mu.Lock()
	nsm.recent = nil
	nsm.examples = map[string][]NativeVoiceExample{}
	nsm.mu.Unlock()
	resetNativeSpeechPatterns()
}

// clearNativeSpeechEntityMappings: the game's raw ids are matched to peds in ViceNet.asi and cleared there on
// every NSRCFG (sent with the settings on each connect); ViceNet.exe keeps none of them.
func clearNativeSpeechEntityMappings() {}

func nativeSpeechScope() (string, string) {
	nsm.mu.RLock()
	defer nsm.mu.RUnlock()
	return nsm.session, nsm.chain
}

func isCurrentNativeSpeechSession(session, chain string) bool {
	s, c := nativeSpeechScope()
	return session == s && chain == c && chain == currentChainName()
}

// ---------------------------------------------------------------- from ViceNet.asi

type nativeSpeechItem struct {
	w          nativeSpeechWire
	session    string
	chain      string
	at         time.Time
	fallbackID string // phase "fallback": the occurrence a hybrid transcription is for
}

var (
	nsrQueue     = make(chan nativeSpeechItem, 512)
	nsrStopCh    chan struct{}
	nsrWorkerMu  sync.Mutex
	nsrWorkerRun bool
)

// handleNativeSpeechLine: on the game-line worker. Only decoding and queueing; a full queue drops the line.
func handleNativeSpeechLine(line []byte) {
	w, err := decodeNativeSpeech(line)
	if err != nil {
		noteNativeSpeechDecodeError(err)
		return
	}
	if !nativeSpeechWanted() {
		return
	}
	s, c := nativeSpeechScope()
	if s == "" {
		resetNativeSpeechSession()
		s, c = nativeSpeechScope()
	}
	enqueueNativeSpeech(nativeSpeechItem{w: w, session: s, chain: c, at: time.Now()})
}

func decodeNativeSpeech(line []byte) (nativeSpeechWire, error) {
	var w nativeSpeechWire
	if err := json.Unmarshal(line, &w); err != nil {
		return w, err
	}
	switch w.Phase {
	case "start", "update", "end":
	default:
		return w, fmt.Errorf("unknown phase %q", w.Phase)
	}
	if w.Instance <= 0 {
		return w, fmt.Errorf("no instance")
	}
	return w, nil
}

func handleNativeSpeechStatus(line []byte) {
	var st nativeSpeechStatusWire
	if json.Unmarshal(line, &st) != nil {
		return
	}
	st.At = time.Now()
	nsm.mu.Lock()
	prev := nsm.status
	nsm.status = st
	nsm.mu.Unlock()
	if st.Wanted && !st.SpeechHook && !st.SubtitleHook && st.Why != "" && st.Why != prev.Why {
		logf("native speech recognition: not available: %s", st.Why)
		docWrite("nsr", "not available: "+st.Why)
	} else if (st.SpeechHook || st.SubtitleHook) && !(prev.SpeechHook || prev.SubtitleHook) {
		logf("native speech recognition: on (speech hook %v, subtitle hook %v)", st.SpeechHook, st.SubtitleHook)
	}
	if st.SpeechTripped && !prev.SpeechTripped || st.SubtitleTripped && !prev.SubtitleTripped {
		logf("native speech recognition: %s", st.Why)
	}
	// (2.5.11) one line in the session log whenever the counts moved (ViceNet.asi reports every 60 s)
	if st.Starts != prev.Starts || st.Dropped != prev.Dropped || st.ReadFailures != prev.ReadFailures {
		d := nsrDiag
		docWrite("nsr", fmt.Sprintf("game lines %d (with words %d, subtitles %d), speakers matched %d / not %d, dropped %d, read faults %d; "+
			"occurrences %d, with words %d, shown %d, written %d, no words %d, muted %d, ViceNet's own %d, queue drops %d",
			st.Starts, st.WithText, st.Subtitles, st.Resolved, st.Unresolved, st.Dropped, st.ReadFailures,
			d.occurrences.Load(), d.lines.Load(), d.presented.Load(), d.committed.Load(), d.noText.Load(), d.mutedNotCommitted.Load(), d.viceNetSuppressed.Load(), d.queueDropped.Load()))
	}
}

func enqueueNativeSpeech(it nativeSpeechItem) {
	startNativeSpeechWorker()
	select {
	case nsrQueue <- it:
	default:
		nsrDiag.queueDropped.Add(1) // never blocks the game lines (snapshots and the rest keep flowing)
	}
}

func startNativeSpeechWorker() {
	nsrWorkerMu.Lock()
	defer nsrWorkerMu.Unlock()
	if nsrWorkerRun {
		return
	}
	nsrWorkerRun = true
	nsrStopCh = make(chan struct{})
	stop := nsrStopCh
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case it := <-nsrQueue:
				processNativeSpeech(it)
			case <-tick.C:
				expireNativeSpeech()
				expireNativeConversations()
				expireViceNETSpeechMarkers()
			case <-stop:
				return
			}
		}
	}()
}

func stopNativeSpeechWorker() {
	nsrWorkerMu.Lock()
	defer nsrWorkerMu.Unlock()
	if nsrWorkerRun {
		close(nsrStopCh)
		nsrWorkerRun = false
	}
}

// processNativeSpeech: one report, on the NSR worker
func processNativeSpeech(it nativeSpeechItem) {
	if !isCurrentNativeSpeechSession(it.session, it.chain) {
		nsrDiag.staleDropped.Add(1) // from a session or chain that's over
		return
	}
	nsrDiag.processed.Add(1)
	nsrDiag.noteLatency(time.Since(it.at))
	id := fmt.Sprintf("nsr-%s-%d", it.session, it.w.Instance)
	switch it.w.Phase {
	case "start":
		sp := newNativeSpeech(id, it)
		mergeNativeSpeech(sp)
	case "update":
		updateNativeSpeech(id, it)
	case "end":
		finalizeNativeSpeechByID(id, it.w.Int)
	case "fallback":
		mergeWhisperFallbackNow(it.fallbackID, it.w.Text)
	}
}

func newNativeSpeech(id string, it nativeSpeechItem) *NativeSpeech {
	w := it.w
	sp := &NativeSpeech{ID: id, Session: it.session, Chain: it.chain, Phase: "start", Source: w.Src, Category: w.Cat,
		RawSpeakerID: uint32(w.RawSpk), RawRecipientID: uint32(w.RawLis), TextKey: uint32(w.Key), VoiceHash: uint32(w.Voice),
		StartedAt: it.at, UpdatedAt: it.at, Muted: w.Muted, IsViceNETGenerated: w.ViceNet, FallbackSpeaker: w.Fallback, instance: w.Instance,
		SpeakerTag: strings.TrimSpace(w.Name)}
	sp.IsScripted = w.Cat == "scripted"
	sp.IsMedia = w.Cat == "media" || nativeLooksLikeMedia(w)
	if sp.IsMedia {
		sp.IsScripted, sp.Category = false, "media"
	}
	sp.IsCutscene = w.Cat == "cutscene"
	sp.SubtitleSeen = w.Src == "subtitle"
	resolveNativeSpeaker(sp, w)
	resolveNativeRecipient(sp, w)
	if t := cleanNativeSpeechText(w.Text); t != "" {
		sp.Text, sp.TextSource = t, w.TextSrc
	}
	if sp.SpeakerResolved && !sp.IsViceNETGenerated && matchViceNETSpeechOccurrence(sp.SpeakerID, sp.StartedAt) {
		sp.IsViceNETGenerated, sp.markerHit = true, true
	}
	sp.Audible = nativeSpeechWasAudible(sp)
	if s := currentWorld(); s != nil {
		placeNativeSpeech(sp, s)
		sp.AudienceIDs = captureNativeSpeechAudience(sp, s)
	}
	return sp
}

// nativeLooksLikeMedia (2.5.13): a subtitle from a timed scene or an unknown caller with no speaker id is TV,
// radio, a song or an ad (the game names their speakers, so a name alone doesn't make someone there); and a sung line
func nativeLooksLikeMedia(w nativeSpeechWire) bool {
	if strings.Contains(w.Text, "♪") {
		return true
	}
	return w.Src == "subtitle" && w.RawSpk == 0 && w.Speaker == "" && !w.Player && (w.Cat == "scripted" || w.Cat == "unknown")
}

// ---------------------------------------------------------------- text

var (
	nsrTokenRe = regexp.MustCompile(`~[^~]*~`)
	nsrSpaceRe = regexp.MustCompile(`\s+`)
)

// cleanNativeSpeechText: the game's own words, as the game holds them. Only the game's formatting (~...~ colour,
// tone and pause codes) goes, and the spacing is tidied: no speech-to-text filters (a real "Hey." or "Thanks"
// stays), no profanity filter, punctuation kept.
func cleanNativeSpeechText(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	text = stripNativeFormattingTokens(text)
	text = normalizeNativeWhitespace(text)
	return text
}

func stripNativeFormattingTokens(s string) string { return nsrTokenRe.ReplaceAllString(s, "") }
func normalizeNativeWhitespace(s string) string {
	return strings.TrimSpace(nsrSpaceRe.ReplaceAllString(s, " "))
}

// ---------------------------------------------------------------- subtitles

var (
	nsrSubMu    sync.Mutex
	nsrSubBound = map[string]string{} // speech ID -> the speaker whose subtitle shows it
)

func shouldPresentNativeSubtitle(sp *NativeSpeech) bool {
	c := C()
	if !c.NativeSubtitles || sp.Text == "" || sp.IsPlayer || sp.IsMedia || sp.IsCutscene {
		return false
	}
	// (2.5.13) only what you can hear: a person ViceNet has placed, with you in earshot of them (the audience taken
	// when the line started). TV shows, lines from someone nobody can place, and people too far off or shut away
	// (another building, car windows up) aren't shown; they're still in the log and the Live Feed.
	if !sp.SpeakerResolved || !containsStr(sp.AudienceIDs, "player") {
		return false
	}
	if sp.Muted || !sp.Audible {
		return false // silenced by ViceNet: nobody heard it
	}
	if sp.IsViceNETGenerated {
		return sp.viceNetGameLine() // a game line ViceNet asked for shows its real words (as before); lip-sync lines never
	}
	if c.NativeSubtitlesSkipGameShown && sp.SubtitleSeen {
		return false // the game showed it itself
	}
	return true
}

// viceNetGameLine: a game line ViceNet asked this person to say (expectGameLine), not a silent lip-sync line
func (sp *NativeSpeech) viceNetGameLine() bool { return sp.markerHit }

// nativeWho: who said it, for the log and the Live Feed
func nativeWho(sp *NativeSpeech) string {
	switch {
	case sp.IsMedia:
		return "TV / radio"
	case sp.IsPlayer:
		return playerName()
	case sp.SpeakerResolved:
		return npcName(sp.SpeakerID)
	case sp.SpeakerTag != "":
		return sp.SpeakerTag + " (not placed)"
	}
	return "someone (not placed)"
}

func nativeSpeakerLabel(sp *NativeSpeech) string {
	c := C()
	if !c.NativeSpeakerNames {
		return ""
	}
	name := npcName(sp.SpeakerID)
	if name == "someone" && sp.SpeakerTag != "" {
		name = sp.SpeakerTag
	}
	if c.NativeShowRecipients && sp.RecipientID != "" && confirmedRecipient(sp.RecipientConfidence) {
		to := npcName(sp.RecipientID)
		if sp.RecipientID == "player" {
			to = "you"
		}
		name += " → " + to
	}
	return name
}

// showNativeSpeechSubtitle: the line over the speaker's head (ViceNet's own subtitles, one per speaker, so two
// people talking at once each keep theirs); an update of the same occurrence replaces it in place
func showNativeSpeechSubtitle(sp *NativeSpeech) {
	if sp == nil || !shouldPresentNativeSubtitle(sp) {
		return
	}
	showSubtitleFor(sp.SpeakerID, nativeSpeakerLabel(sp), sp.Text, 0xE6E6E6FF)
	bindSubtitleToSpeech(sp.ID, sp.SpeakerID)
	if !sp.Presented {
		nsrDiag.presented.Add(1)
		nsrDiag.noteSubLatency(time.Since(sp.StartedAt))
	}
	nsm.mu.Lock() // the API reads occurrences under this lock; only the NSR worker writes them
	sp.Presented = true
	nsm.mu.Unlock()
}

func updateNativeSpeechSubtitle(sp *NativeSpeech) {
	if sp == nil {
		return
	}
	if findSubtitleBySpeechID(sp.ID) == "" && sp.Presented {
		return // its subtitle was replaced by a newer line of the same speaker: not brought back
	}
	showNativeSpeechSubtitle(sp)
}

// endNativeSpeechSubtitle: the binding goes; the subtitle itself runs out on its own reading time
func endNativeSpeechSubtitle(sp *NativeSpeech) {
	nsrSubMu.Lock()
	delete(nsrSubBound, sp.ID)
	nsrSubMu.Unlock()
}

func findSubtitleBySpeechID(id string) string {
	nsrSubMu.Lock()
	defer nsrSubMu.Unlock()
	return nsrSubBound[id]
}

func bindSubtitleToSpeech(id, speaker string) {
	nsrSubMu.Lock()
	defer nsrSubMu.Unlock()
	for k, v := range nsrSubBound { // one subtitle per speaker: the older occurrence no longer owns it
		if v == speaker && k != id {
			delete(nsrSubBound, k)
		}
	}
	nsrSubBound[id] = speaker
	if len(nsrSubBound) > 64 {
		nsrSubBound = map[string]string{id: speaker}
	}
}

// ---------------------------------------------------------------- hybrid: speech-to-text only where the game had no words

func legacyTranscribeWanted() bool {
	c := C()
	if !c.TranscribeVanilla || !c.LogVanillaSpeech || !runtimeIsWindows || c.STTProvider == "" {
		return false
	}
	if c.STTProvider == "whisper_local" {
		running, _ := whisperStatus()["running"].(bool)
		return running
	}
	p, ok := providerByID(c.STTProvider)
	return ok && (!p.NeedKey || providerKey(p) != "")
}

// shouldTranscribeGameSpeech: may this game line's audio go to speech-to-text?
func shouldTranscribeGameSpeech(speech *NativeSpeech, clean bool) bool {
	switch gameSpeechRecognitionMode() {
	case "native", "off":
		return false
	case "legacy_stt":
		return legacyTranscribeWanted()
	case "hybrid":
		if speech == nil || speech.Text != "" || !speech.SpeakerResolved || !speech.Audible || speech.IsMedia || speech.IsViceNETGenerated {
			return false
		}
		return legacyTranscribeWanted() && isUnambiguousSpeechClip(speech, clean)
	}
	return false
}

// isUnambiguousSpeechClip: one voice in the clip (nobody else's line overlapping it) and the line's own occurrence
func isUnambiguousSpeechClip(sp *NativeSpeech, clean bool) bool {
	if !clean {
		return false
	}
	nsm.mu.RLock()
	defer nsm.mu.RUnlock()
	for _, o := range nsm.active {
		if o.ID != sp.ID && o.SpeakerID != sp.SpeakerID && o.StartedAt.Before(sp.UpdatedAt.Add(time.Second)) && (o.EndedAt.IsZero() || o.EndedAt.After(sp.StartedAt)) {
			return false
		}
	}
	return true
}

// nativeSpeechForClip: a copy of the occurrence a harvested clip of this speaker (start..end) belongs to (nil: none)
func nativeSpeechForClip(id string, start, end time.Time) *NativeSpeech {
	nsm.mu.RLock()
	defer nsm.mu.RUnlock()
	if sp := findClipLocked(id, start, end); sp != nil {
		cp := *sp
		cp.AudienceIDs = append([]string(nil), sp.AudienceIDs...)
		return &cp
	}
	return nil
}

// findClipLocked: the same, the occurrence itself (nsm.mu held)
func findClipLocked(id string, start, end time.Time) *NativeSpeech {
	var best *NativeSpeech
	check := func(sp *NativeSpeech) {
		if sp.SpeakerID != id {
			return
		}
		e := sp.EndedAt
		if e.IsZero() {
			e = time.Now()
		}
		if sp.StartedAt.After(end.Add(700*time.Millisecond)) || e.Before(start.Add(-700*time.Millisecond)) {
			return
		}
		if best == nil || sp.StartedAt.After(best.StartedAt) {
			best = sp
		}
	}
	for _, sp := range nsm.active {
		check(sp)
	}
	for i := len(nsm.recent) - 1; i >= 0 && i >= len(nsm.recent)-40; i-- {
		check(nsm.recent[i])
	}
	return best
}

// gameClipTranscribe: harvestEnd's question for a clip of this speaker
func gameClipTranscribe(id string, start, end time.Time, clean bool) bool {
	if gameSpeechRecognitionMode() != "hybrid" {
		return shouldTranscribeGameSpeech(nil, clean)
	}
	sp := nativeSpeechForClip(id, start, end)
	ok := shouldUseWhisperFallback(sp, clean)
	if ok {
		nsrDiag.fallbackCalls.Add(1)
		markFallbackPending(sp.ID)
	}
	return ok
}

func shouldUseWhisperFallback(sp *NativeSpeech, clean bool) bool {
	return sp != nil && shouldTranscribeGameSpeech(sp, clean)
}

var (
	nsrFbMu      sync.Mutex
	nsrFbPending = map[string]time.Time{} // speech ID -> when the clip went to speech-to-text
)

func markFallbackPending(id string) {
	nsrFbMu.Lock()
	nsrFbPending[id] = time.Now()
	nsrFbMu.Unlock()
}

func fallbackPending(id string) bool {
	nsrFbMu.Lock()
	defer nsrFbMu.Unlock()
	t, ok := nsrFbPending[id]
	return ok && time.Since(t) < 15*time.Second
}

// cancelWhisperFallback: the game's own words came after all: the transcription, when it comes, is dropped
func cancelWhisperFallback(id string) {
	nsrFbMu.Lock()
	delete(nsrFbPending, id)
	nsrFbMu.Unlock()
}

// mergeWhisperFallback: hybrid mode's transcription of a line lands on that line's occurrence, never as a line of
// its own, and never over words the game gave. Handed to the NSR worker (the one that owns the occurrences).
// true: it belongs to a line waiting for it.
func mergeWhisperFallback(speakerID, text string, start time.Time) bool {
	text = strings.TrimSpace(text)
	sp := nativeSpeechForClip(speakerID, start, time.Now())
	if sp == nil || text == "" || !fallbackPending(sp.ID) {
		return false // not the clip sent for a line, or the game's own words came first (cancelled)
	}
	s, c := nativeSpeechScope()
	enqueueNativeSpeech(nativeSpeechItem{w: nativeSpeechWire{Phase: "fallback", Speaker: speakerID, Text: text}, session: s, chain: c, at: start, fallbackID: sp.ID})
	return true
}

// mergeWhisperFallbackNow: on the NSR worker
func mergeWhisperFallbackNow(id, text string) {
	nsm.mu.Lock()
	sp := nsm.active[id]
	if sp == nil || sp.Text != "" || sp.Committed || !fallbackPending(id) {
		nsm.mu.Unlock()
		cancelWhisperFallback(id)
		return
	}
	sp.Text, sp.TextSource = text, string(DialogueFallbackSTT)
	sp.UpdatedAt = time.Now()
	ended := !sp.EndedAt.IsZero()
	nsm.mu.Unlock()
	cancelWhisperFallback(id)
	nsrDiag.fallbackMerged.Add(1)
	showNativeSpeechSubtitle(sp)
	if ended {
		completeNativeSpeech(sp)
	}
}

// ---------------------------------------------------------------- the player character

func isNativePlayerSpeech(w nativeSpeechWire) bool { return w.Player }

// resolveActiveProtagonistIdentity: who the player character is now (Jason, Lucia, or the name set in Settings)
func resolveActiveProtagonistIdentity() string { return playerName() }

// handleNativePlayerSpeech: the protagonist's own line is the player speaking in the game's words: written to the
// dialogue log as theirs, never as something typed or said into the microphone (no intent, quest or hangout
// answer is taken from it: DialogueNative)
func handleNativePlayerSpeech(sp *NativeSpeech) {
	sp.SpeakerID, sp.SpeakerResolved, sp.IsPlayer = "player", true, true
}
