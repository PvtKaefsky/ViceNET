package main

// (2.5.10) Native Speech Recognition: counters, the dashboard status and the read-only API.
//   GET /api/v1/native-speech/status                       mode, hooks, why not, headline counters
//   GET /api/v1/native-speech/recent?limit=N                the latest occurrences (newest first)
//   GET /api/v1/native-speech/conversations                 native conversations of this session
//   GET /api/v1/native-speech/conversations/{id}            one, with its lines
//   GET /api/v1/native-speech/diagnostics                   everything counted, ViceNet.asi's and ViceNet.exe's
//   GET /api/v1/native-speech/voice-examples/{npcId}        harvested clips with the game's own words for them
// No game pointer or raw memory address is ever exposed.

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type nsrCounters struct {
	processed, occurrences, merged, presented, committed, events, reactions, reactionsCancelled atomic.Int64
	queueDropped, staleDropped, decodeErrors, sessionResets                                     atomic.Int64
	noText, media, viceNetSuppressed, mutedNotCommitted, unresolvedSpeakers                     atomic.Int64
	confirmedRecipients, unknownRecipients, fallbackCalls, fallbackMerged                       atomic.Int64
	experiences, promoted, conversationMemories, relationshipSignals, voiceExamples             atomic.Int64
	voiceBankVotes, lines                                                                       atomic.Int64

	latMu             sync.Mutex
	latN, subN        int64
	latSum, subSum    time.Duration
	lastDecodeErr     string
	lastDecodeErrTime time.Time
}

var nsrDiag = &nsrCounters{}

func (c *nsrCounters) noteLatency(d time.Duration) {
	c.latMu.Lock()
	c.latN++
	c.latSum += d
	c.latMu.Unlock()
}

func (c *nsrCounters) noteSubLatency(d time.Duration) {
	c.latMu.Lock()
	c.subN++
	c.subSum += d
	c.latMu.Unlock()
}

func noteNativeSpeechDecodeError(err error) {
	nsrDiag.decodeErrors.Add(1)
	nsrDiag.latMu.Lock()
	nsrDiag.lastDecodeErr, nsrDiag.lastDecodeErrTime = err.Error(), time.Now()
	nsrDiag.latMu.Unlock()
}

// nativeSpeechStatusText: one line for the dashboard (Settings > Game audio)
func nativeSpeechStatusText() string {
	mode := gameSpeechRecognitionMode()
	nsm.mu.RLock()
	st := nsm.status
	nsm.mu.RUnlock()
	switch mode {
	case "off":
		return "off"
	case "legacy_stt":
		return "legacy speech-to-text (" + legacyVanillaTextStatus() + ")"
	}
	if !isConnected() {
		return mode + ": waiting for the game"
	}
	if st.At.IsZero() {
		return mode + ": waiting for ViceNet.asi (an older ViceNet.asi doesn't support it)"
	}
	if !st.SpeechHook && !st.SubtitleHook {
		why := st.Why
		if why == "" {
			why = "not available"
		}
		return mode + ": not available: " + why + " (choose Legacy Whisper to write lines down from the audio instead)"
	}
	parts := []string{}
	if st.SpeechHook {
		parts = append(parts, "spoken lines")
	}
	if st.SubtitleHook {
		parts = append(parts, "subtitles")
	}
	out := mode + ": on (" + strings.Join(parts, " + ") + ")"
	if st.SpeechTripped || st.SubtitleTripped {
		out += "; " + st.Why
	}
	return out
}

func nativeSpeechDiagnostics() map[string]any {
	nsm.mu.RLock()
	st := nsm.status
	active := len(nsm.active)
	recent := len(nsm.recent)
	session, chain := nsm.session, nsm.chain
	nsm.mu.RUnlock()
	d := nsrDiag
	d.latMu.Lock()
	lat, sub := 0.0, 0.0
	if d.latN > 0 {
		lat = float64(d.latSum.Milliseconds()) / float64(d.latN)
	}
	if d.subN > 0 {
		sub = float64(d.subSum.Milliseconds()) / float64(d.subN)
	}
	lastErr, lastErrAt := d.lastDecodeErr, d.lastDecodeErrTime
	d.latMu.Unlock()
	nsrConvMu.Lock()
	convs := len(nsm.conversations)
	nsrConvMu.Unlock()
	return map[string]any{
		"mode": gameSpeechRecognitionMode(), "status": nativeSpeechStatusText(), "session": session, "chain": chain,
		"plugin": map[string]any{"supported": st.Supported, "wanted": st.Wanted, "speech_hook": st.SpeechHook, "subtitle_hook": st.SubtitleHook,
			"voice_text_hook": st.VoiceTextHook, "speech_tripped": st.SpeechTripped, "subtitle_tripped": st.SubtitleTripped, "why": st.Why,
			"active": st.Active, "starts": st.Starts, "updates": st.Updates, "ends": st.Ends, "with_text": st.WithText, "subtitles": st.Subtitles,
			"mod_subtitles_skipped": st.ModSkipped, "duplicates_suppressed": st.DupSuppressed, "dropped": st.Dropped, "pending": st.Pending,
			"read_failures": st.ReadFailures, "speech_faults": st.SpeechFaults, "subtitle_faults": st.SubtitleFaults,
			"speakers_resolved": st.Resolved, "speakers_unresolved": st.Unresolved, "listeners": st.Listeners,
			"text_key_agree": st.KeyAgree, "text_key_disagree": st.KeyDisagree, "text_keys_trusted": st.KeyTrusted, "labels": st.Labels,
			"drained": st.Drained, "reported_at": st.At},
		"companion": map[string]any{"processed": d.processed.Load(), "occurrences": d.occurrences.Load(), "merged": d.merged.Load(),
			"presented": d.presented.Load(), "committed": d.committed.Load(), "events": d.events.Load(), "reactions": d.reactions.Load(),
			"reactions_cancelled": d.reactionsCancelled.Load(), "queue_dropped": d.queueDropped.Load(), "stale_dropped": d.staleDropped.Load(),
			"decode_errors": d.decodeErrors.Load(), "last_decode_error": lastErr, "last_decode_error_at": lastErrAt, "session_resets": d.sessionResets.Load(),
			"no_text": d.noText.Load(), "media": d.media.Load(), "vicenet_suppressed": d.viceNetSuppressed.Load(), "muted_not_committed": d.mutedNotCommitted.Load(),
			"unresolved_speakers": d.unresolvedSpeakers.Load(), "confirmed_recipients": d.confirmedRecipients.Load(), "unknown_recipients": d.unknownRecipients.Load(),
			"whisper_fallback_calls": d.fallbackCalls.Load(), "whisper_fallback_merged": d.fallbackMerged.Load(), "experiences": d.experiences.Load(),
			"memories_promoted": d.promoted.Load(), "conversation_memories": d.conversationMemories.Load(), "relationship_signals": d.relationshipSignals.Load(),
			"voice_examples": d.voiceExamples.Load(), "voice_bank_votes": d.voiceBankVotes.Load(), "lines_with_words": d.lines.Load(),
			"processing_latency_ms": lat, "subtitle_latency_ms": sub, "active": active, "recent": recent, "conversations": convs},
	}
}

// nativeSpeechPublic: one occurrence for the API (names, no raw ids or pointers)
func nativeSpeechPublic(sp *NativeSpeech) map[string]any {
	out := map[string]any{"id": sp.ID, "text": sp.Text, "source": "native_speech", "reported_by": sp.Source, "category": sp.Category,
		"conversationId": sp.ConversationID, "audible": sp.Audible, "muted": sp.Muted, "interrupted": sp.Interrupted,
		"durationMs": sp.DurationMS, "startedAt": sp.StartedAt, "committed": sp.Committed, "vicenetGenerated": sp.IsViceNETGenerated,
		"textSource": sp.TextSource, "location": sp.Location}
	if sp.SpeakerResolved {
		out["speaker"] = map[string]any{"id": sp.SpeakerID, "name": npcNameOrPlayer(sp.SpeakerID)}
	} else {
		out["speaker"] = map[string]any{"id": "", "name": sp.SpeakerTag, "resolved": false}
	}
	if sp.RecipientID != "" {
		out["recipient"] = map[string]any{"id": sp.RecipientID, "name": npcNameOrPlayer(sp.RecipientID), "confidence": sp.RecipientConfidence}
	} else {
		out["recipient"] = map[string]any{"confidence": sp.RecipientConfidence}
	}
	aud := append([]string{}, sp.AudienceIDs...)
	out["audience"] = aud
	if sp.Meaning != nil {
		out["meaning"] = sp.Meaning
	}
	return out
}

func nativeConversationPublic(c NativeConversation, withLines bool) map[string]any {
	names := make([]map[string]string, 0, len(c.Participants))
	for _, p := range c.Participants {
		names = append(names, map[string]string{"id": p, "name": npcNameOrPlayer(p)})
	}
	out := map[string]any{"id": c.ID, "participants": names, "audience": c.Audience, "startedAt": c.StartedAt, "lastSpeechAt": c.LastSpeechAt,
		"endedAt": c.EndedAt, "location": c.Location, "active": c.Active, "scripted": c.Scripted, "importance": c.Importance, "summary": c.Summary,
		"speechIds": c.SpeechIDs}
	if withLines {
		var lines []map[string]any
		nsm.mu.RLock()
		for _, sp := range nsm.recent {
			if sp.ConversationID == c.ID {
				lines = append(lines, nativeSpeechPublic(sp))
			}
		}
		nsm.mu.RUnlock()
		out["lines"] = lines
	}
	return out
}

func webNativeSpeech(mux *http.ServeMux) {
	mux.HandleFunc("/api/v1/native-speech/status", func(w http.ResponseWriter, r *http.Request) {
		d := nativeSpeechDiagnostics()
		p := d["plugin"].(map[string]any)
		cm := d["companion"].(map[string]any)
		writeJSON(w, map[string]any{"mode": d["mode"], "status": d["status"], "speech_hook": p["speech_hook"], "subtitle_hook": p["subtitle_hook"],
			"voice_text_hook": false, "why": p["why"], "lines": cm["occurrences"], "with_text": p["with_text"], "committed": cm["committed"],
			"presented": cm["presented"], "active": cm["active"]})
	})
	mux.HandleFunc("/api/v1/native-speech/recent", func(w http.ResponseWriter, r *http.Request) {
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit <= 0 || limit > 300 {
			limit = 50
		}
		nsm.mu.RLock()
		var out []map[string]any
		for _, sp := range nsm.active {
			out = append(out, nativeSpeechPublic(sp))
		}
		for i := len(nsm.recent) - 1; i >= 0 && len(out) < limit; i-- {
			out = append(out, nativeSpeechPublic(nsm.recent[i]))
		}
		nsm.mu.RUnlock()
		sort.SliceStable(out, func(i, j int) bool {
			a, _ := out[i]["startedAt"].(time.Time)
			b, _ := out[j]["startedAt"].(time.Time)
			return a.After(b)
		})
		if len(out) > limit {
			out = out[:limit]
		}
		writeJSON(w, map[string]any{"recent": out})
	})
	mux.HandleFunc("/api/v1/native-speech/conversations", func(w http.ResponseWriter, r *http.Request) {
		nsrConvMu.Lock()
		list := make([]NativeConversation, 0, len(nsm.convOrder))
		for i := len(nsm.convOrder) - 1; i >= 0; i-- {
			if c := nsm.conversations[nsm.convOrder[i]]; c != nil {
				list = append(list, *c)
			}
		}
		nsrConvMu.Unlock()
		out := make([]map[string]any, 0, len(list))
		for _, c := range list {
			out = append(out, nativeConversationPublic(c, false))
		}
		writeJSON(w, map[string]any{"conversations": out})
	})
	mux.HandleFunc("/api/v1/native-speech/conversations/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/v1/native-speech/conversations/")
		nsrConvMu.Lock()
		c := nsm.conversations[id]
		var cp NativeConversation
		if c != nil {
			cp = *c
		}
		nsrConvMu.Unlock()
		if c == nil {
			http.Error(w, "no such conversation", http.StatusNotFound)
			return
		}
		writeJSON(w, nativeConversationPublic(cp, true))
	})
	mux.HandleFunc("/api/v1/native-speech/diagnostics", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, nativeSpeechDiagnostics())
	})
	mux.HandleFunc("/api/v1/native-speech/voice-examples/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/v1/native-speech/voice-examples/")
		n, ok := apiPerson(id)
		if !ok || n.Key == "" {
			http.Error(w, "no such person", http.StatusNotFound)
			return
		}
		nsm.mu.RLock()
		ex := append([]NativeVoiceExample(nil), nsm.examples[n.Key]...)
		nsm.mu.RUnlock()
		writeJSON(w, map[string]any{"npc": n.Key, "name": n.Name, "examples": ex})
	})
}
