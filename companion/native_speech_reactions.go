package main

// (2.5.10) Native Speech Recognition: the one event reactions come from, and the guards around it.
//
// A native line is published once, as vanilla_line (what the Game Master has always reacted to), with the native
// details in its data. No second actionable event exists for the same line. Whether anyone may answer it is in
// the data ("react"): never for ViceNet's own lines, TV or radio, scripted or cutscene dialogue, a muted line or a
// trivial one (a greeting). The Game Master's own chance, gap and eligibility still decide; on top, only someone
// who really heard it can answer, not while the game has them (or a scene nearby) talking, not twice in 45 s, and
// the answer is dropped if the game's own people answered first.
//
// Loops: ViceNet's lip-sync lines are flagged by ViceNet.asi (vn), game lines ViceNet asked for are matched to a
// marker (registerViceNETSpeechOccurrence, from expectGameLine); neither is written down nor published, so an AI
// answer can never come back in as a native line that gets answered again.

import (
	"fmt"
	"sync"
	"time"
)

// shouldPublishNativeSpeechEvent: published at all (as context), and may it be answered?
func shouldPublishNativeSpeechEvent(sp *NativeSpeech) (publish, react bool) {
	if sp == nil || !sp.Committed || sp.IsViceNETGenerated || sp.IsMedia || !sp.Audible {
		return false, false
	}
	if sp.IsCutscene {
		return false, false // the story's own scenes aren't street talk to react to
	}
	react = C().NativeReactions && !sp.IsScripted && sp.Category != "cutscene" && sp.SpeakerResolved && shouldPersistInterruptedSpeech(sp)
	if m := sp.Meaning; react && (m == nil || m.Importance < 0.2) && !(m != nil && m.Directed && sp.RecipientID != "player") {
		react = false // "hey", "bye": nobody needs to answer that
	}
	return true, react
}

// publishNativeSpeechEvent: vanilla_line, with who it was said to, who heard it and the rest
func publishNativeSpeechEvent(sp *NativeSpeech) {
	pub, react := shouldPublishNativeSpeechEvent(sp)
	if !pub {
		return
	}
	name := npcNameOrPlayer(sp.SpeakerID)
	to, toName := "", ""
	if sp.RecipientID != "" && confirmedRecipient(sp.RecipientConfidence) {
		to, toName = sp.RecipientID, npcNameOrPlayer(sp.RecipientID)
		if to == "player" {
			toName = playerName()
		}
	}
	data := map[string]any{"speaker": name, "text": sp.Text, "context": "native:" + sp.Category, "source": "native_speech",
		"speechId": sp.ID, "conversationId": sp.ConversationID, "recipient": toName, "recipientId": to,
		"recipientConfidence": sp.RecipientConfidence, "audience": append([]string(nil), sp.AudienceIDs...), "category": sp.Category,
		"audible": sp.Audible, "react": react, "native": true}
	if sp.Meaning != nil {
		data["intent"] = sp.Meaning.Intent
	}
	text := fmt.Sprintf("%s said: \"%s\"", name, sp.Text)
	if toName != "" {
		text = fmt.Sprintf("%s said to %s: \"%s\"", name, toName, sp.Text)
	}
	ttl := 3 * time.Minute
	if sp.IsScripted {
		ttl = 10 * time.Minute
	}
	orig := sp.SpeakerID
	emitEvent("vanilla_line", data, orig, to, EmitOpts{Text: text, ShortLived: true, Importance: 3, Source: "game", TTL: ttl})
	nsrDiag.events.Add(1)
	broadcast("native_speech", nativeSpeechPublic(sp)) // read-only, for the dashboard and mods watching the stream
}

// ---------------------------------------------------------------- the Game Master's reaction, guarded

var (
	nsrReactMu   sync.Mutex
	nsrReactLast = map[string]time.Time{} // reactor -> last answer to native dialogue
	nsrReactQ    = map[string]nativeReaction{}
)

type nativeReaction struct {
	speechID, reactor, speaker, recipient string
	at                                    time.Time
}

func eventStrings(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, a := range x {
			if s, ok := a.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func isNativeEvent(e Event) bool { n, _ := e.Data["native"].(bool); return n }

// evaluateNativeSpeechReaction: may this person answer this native line? (runGMReactions, per candidate)
func evaluateNativeSpeechReaction(id string, e Event) bool {
	if !isNativeEvent(e) {
		return true
	}
	if aud := eventStrings(e.Data["audience"]); len(aud) > 0 && !containsStr(aud, id) {
		return false // didn't hear it
	}
	return shouldReactToNativeSpeech(id)
}

// shouldReactToNativeSpeech: not talking in the game's voice, no game conversation or scene they'd talk over,
// not speaking right now, not on cooldown
func shouldReactToNativeSpeech(id string) bool {
	if id == "" || npcCurrentlySpeaking(id) || shouldYieldToNativeConversation(id) || nativeSpeechReactionOnCooldown(id) {
		return false
	}
	return true
}

// npcCurrentlySpeaking: a native line of theirs is playing
func npcCurrentlySpeaking(id string) bool {
	nsm.mu.RLock()
	defer nsm.mu.RUnlock()
	for _, sp := range nsm.active {
		if sp.SpeakerID == id && sp.EndedAt.IsZero() && !sp.IsViceNETGenerated {
			return true
		}
	}
	return false
}

func nativeSpeechReactionOnCooldown(id string) bool {
	nsrReactMu.Lock()
	defer nsrReactMu.Unlock()
	t, ok := nsrReactLast[id]
	return ok && time.Since(t) < 45*time.Second
}

// scheduleNativeSpeechReaction: the Game Master picked someone to answer (the answer itself goes through
// requestSpeak, the one speech scheduler)
func scheduleNativeSpeechReaction(e Event, reactor string) {
	if !isNativeEvent(e) {
		return
	}
	sid, _ := e.Data["speechId"].(string)
	rid, _ := e.Data["recipientId"].(string)
	nsrReactMu.Lock()
	nsrReactLast[reactor] = time.Now()
	nsrReactQ[sid+"|"+reactor] = nativeReaction{speechID: sid, reactor: reactor, speaker: e.Originator, recipient: rid, at: time.Now()}
	nsrReactMu.Unlock()
	nsrDiag.reactions.Add(1)
}

// cancelNativeSpeechReaction: true = drop the answer: the game's own people answered first (the one it was said
// to replied, or the reactor started a line of their own), or the session is over
func cancelNativeSpeechReaction(e Event, reactor string) bool {
	if !isNativeEvent(e) {
		return false
	}
	sid, _ := e.Data["speechId"].(string)
	nsrReactMu.Lock()
	r, ok := nsrReactQ[sid+"|"+reactor]
	delete(nsrReactQ, sid+"|"+reactor)
	nsrReactMu.Unlock()
	if !ok {
		return true // cleared with the session
	}
	nsm.mu.RLock()
	defer nsm.mu.RUnlock()
	answered := func(sp *NativeSpeech) bool {
		if !sp.StartedAt.After(r.at.Add(-time.Second)) || sp.IsViceNETGenerated {
			return false
		}
		return sp.SpeakerID == reactor || (r.recipient != "" && sp.SpeakerID == r.recipient && (sp.RecipientID == "" || sp.RecipientID == r.speaker))
	}
	for _, sp := range nsm.active {
		if answered(sp) {
			nsrDiag.reactionsCancelled.Add(1)
			return true
		}
	}
	for i := len(nsm.recent) - 1; i >= 0 && i >= len(nsm.recent)-20; i-- {
		if answered(nsm.recent[i]) {
			nsrDiag.reactionsCancelled.Add(1)
			return true
		}
	}
	return false
}

func clearNativeSpeechReactionQueue() {
	nsrReactMu.Lock()
	nsrReactQ = map[string]nativeReaction{}
	nsrReactMu.Unlock()
}

// ---------------------------------------------------------------- ViceNet's own game lines

// registerViceNETSpeechOccurrence: ViceNet asked the game to play a line on this person (expectGameLine)
func registerViceNETSpeechOccurrence(npcID, expected string) {
	now := time.Now()
	nsm.mu.Lock()
	nsm.markers = append(nsm.markers, ViceNETSpeechMarker{ID: fmt.Sprintf("vn-%d", now.UnixNano()), NPCID: npcID, StartedAt: now, ExpiresAt: now.Add(20 * time.Second), ExpectedText: expected})
	if len(nsm.markers) > 64 {
		nsm.markers = nsm.markers[len(nsm.markers)-64:]
	}
	nsm.mu.Unlock()
}

// matchViceNETSpeechOccurrence: a native line from this person that ViceNet asked for (the marker is used up:
// one request, one line; their next line is their own again)
func matchViceNETSpeechOccurrence(npcID string, at time.Time) bool {
	nsm.mu.Lock()
	defer nsm.mu.Unlock()
	for i, m := range nsm.markers {
		if m.NPCID == npcID && !at.Before(m.StartedAt.Add(-time.Second)) && at.Before(m.ExpiresAt) {
			nsm.markers = append(nsm.markers[:i], nsm.markers[i+1:]...)
			return true
		}
	}
	return false
}

// isViceNETGeneratedNativeCapture: ViceNet's own (lip sync, a voice sample, a game line it asked for)
func isViceNETGeneratedNativeCapture(sp *NativeSpeech) bool {
	return sp != nil && sp.IsViceNETGenerated
}

func expireViceNETSpeechMarkers() {
	now := time.Now()
	nsm.mu.Lock()
	keep := nsm.markers[:0]
	for _, m := range nsm.markers {
		if now.Before(m.ExpiresAt) {
			keep = append(keep, m)
		}
	}
	nsm.markers = keep
	nsm.mu.Unlock()
	nsrReactMu.Lock()
	for k, r := range nsrReactQ {
		if now.Sub(r.at) > 2*time.Minute {
			delete(nsrReactQ, k)
		}
	}
	nsrReactMu.Unlock()
}
