package main

// (2.5.10) Native Speech Recognition: what a native line leaves behind. Tiered, so greetings never bury what
// matters:
//   tier 1  the dialogue log (what was said around: prompts get it for the people who heard it) and the
//           speaker's own history: every written-down line
//   tier 2  an episode (Living Experiences' conversation acts: an insult, a threat, thanks...) between two known
//           people when the game itself named the listener; a witness's history only for lines that matter
//   tier 3  a lasting memory: a repeated pattern (three times in a day), or a meaningful conversation a companion
//           or persistent person witnessed, with its provenance (what someone said is never a verified fact)
// Relationships move a little, rate-limited, only between known people the game paired itself; an inferred
// listener, an interrupted line or scripted dialogue never moves anything.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------- the dialogue log (tier 1)

// shouldCommitNativeSpeech: written to the dialogue log at all? (cutscenes and scripted scenes by setting; TV
// and radio, ViceNet's own lines, lines nobody heard and unknown speakers never)
func shouldCommitNativeSpeech(sp *NativeSpeech) bool {
	ok := nativeCommittable(sp)
	if !ok && !sp.Audible && sp.SpeakerResolved && sp.Text != "" && !sp.IsMedia && !sp.IsViceNETGenerated {
		nsrDiag.mutedNotCommitted.Add(1) // captured (diagnostics keep it), but nobody heard it
	}
	return ok
}

func nativeCommittable(sp *NativeSpeech) bool {
	c := C()
	if !c.NativeRecordConversations || !sp.SpeakerResolved || sp.Text == "" || sp.IsMedia || sp.IsViceNETGenerated || !sp.Audible {
		return false
	}
	if sp.IsCutscene && !c.NativeCutsceneContext {
		return false
	}
	if sp.IsScripted && c.NativeScriptedContext == "off" {
		return false
	}
	return sp.Chain == currentChainName()
}

// commitNativeSpeechDialogue: once per occurrence
func commitNativeSpeechDialogue(sp *NativeSpeech) {
	if sp == nil || sp.Committed || sp.Text == "" || !sp.SpeakerResolved || sp.IsViceNETGenerated {
		return
	}
	if !shouldCommitNativeSpeech(sp) {
		return
	}
	if sp.Meaning == nil {
		m := classifyNativeSpeechMeaning(sp)
		nsm.mu.Lock()
		sp.Meaning = m
		nsm.mu.Unlock()
	}
	ctx := buildNativeSpeechContext(sp)
	d := addNativeDialogue(sp, ctx)
	nsm.mu.Lock()
	sp.Committed, sp.DLineID = true, d.ID
	nsm.mu.Unlock()
	nsrDiag.committed.Add(1)
	name := npcNameOrPlayer(sp.SpeakerID)
	if !sp.IsPlayer {
		if n := resolveExistingNPC(sp.SpeakerID); n != nil {
			addHistory(sp.SpeakerID, name, sp.Text) // their own words (as the written-down vanilla lines always were)
			if h := voiceHex(*n); h != "" && !sp.FallbackSpeaker {
				saveVoiceLine(h, name, sp.Text) // how this game voice really talks (style examples)
			}
		}
	}
	// tier 2 history: said to a known person by name of the game, or a line that matters to a witness
	if sp.RecipientID != "" && sp.RecipientID != "player" && confirmedRecipient(sp.RecipientConfidence) && resolveExistingNPC(sp.RecipientID) != nil {
		addHistory(sp.RecipientID, name, sp.Text)
	}
	if sp.Meaning != nil && sp.Meaning.Importance >= 0.5 && shouldPersistInterruptedSpeech(sp) {
		to := ""
		if sp.RecipientID != "" && confirmedRecipient(sp.RecipientConfidence) {
			to = " (to " + npcNameOrPlayer(sp.RecipientID) + ")"
		}
		for _, id := range resolveNativeSpeechWitnesses(sp) {
			addHistory(id, name, sp.Text+to)
		}
	}
	publish("vanilla", name, fmt.Sprintf("%q [native %s]", sp.Text, sp.Category), nil)
	docWrite("nsr", nativeSpeechContextText(ctx))
}

// addNativeDialogue: the dialogue log entry, with the audience recorded and none of a player line's side effects
func addNativeDialogue(sp *NativeSpeech, ctx NativeSpeechContext) DLine {
	target := ""
	if sp.RecipientID != "" && (confirmedRecipient(sp.RecipientConfidence) || sp.RecipientConfidence == string(RecipientContext)) {
		target = sp.RecipientID // a guess is never written as who it was said to
	}
	source := "native"
	switch {
	case sp.IsCutscene:
		source = "cutscene"
	case sp.IsScripted:
		source = "scripted"
	case sp.TextSource == string(DialogueFallbackSTT):
		source = "vanilla"
	}
	origin := DialogueNative
	if sp.TextSource == string(DialogueFallbackSTT) {
		origin = DialogueFallbackSTT
	}
	ex := &dlineExtra{NativeSpeechID: sp.ID, ConversationID: sp.ConversationID, RecipientConfidence: sp.RecipientConfidence,
		Audience: append([]string(nil), ctx.AudienceIDs...), HasAudience: true, X: sp.X, Y: sp.Y, Z: sp.Z, HasPos: true}
	return addDialogueWith(origin, sp.SpeakerID, target, sp.Text, source, true, "native:"+sp.Category, ex)
}

// ---------------------------------------------------------------- meaning (local, no AI)

type nsrIntentRule struct {
	intent, tone string
	importance   float64
	rel, mem     bool
	re           *regexp.Regexp
}

var nsrIntentRules = []nsrIntentRule{
	{"threat", "hostile", 0.85, true, true, regexp.MustCompile(`(?i)\b(i('| wi)ll (kill|cut|shoot|end|fuck you up|beat)|you('re| are) dead|watch your back|i('ll| will) find you|last warning|or else)\b`)},
	{"warning", "tense", 0.6, true, false, regexp.MustCompile(`(?i)\b(back (up|off)|step back|get away from|don'?t (touch|come closer)|stay away|leave (me|us) alone|walk away|keep (your )?distance|careful|watch it)\b`)},
	{"insult", "hostile", 0.6, true, false, regexp.MustCompile(`(?i)\b(asshole|idiot|moron|loser|creep|freak|bitch|bastard|dumbass|prick|pendejo|cabr[oó]n|piece of shit|jackass|scumbag|fuck (you|off))\b`)},
	{"fear", "afraid", 0.55, false, false, regexp.MustCompile(`(?i)\b(help( me)?!|oh (god|shit|no)|please (don'?t|no)|don'?t shoot|i don'?t want (any )?trouble|call (the )?(cops|police))\b`)},
	{"annoyance", "irritated", 0.4, true, false, regexp.MustCompile(`(?i)\b(what the (hell|fuck) are you|what are you (looking|staring) at|excuse you|seriously\?|come on,? man|personal space|too close|you mind|get out of my (face|way)|move it)\b`)},
	{"apology", "contrite", 0.4, true, false, regexp.MustCompile(`(?i)\b(sorry|my bad|apolog|forgive me|excuse me)\b`)},
	{"gratitude", "warm", 0.35, true, false, regexp.MustCompile(`(?i)\b(thank(s| you)|appreciate( it)?|gracias|you'?re the best)\b`)},
	{"compliment", "warm", 0.4, true, false, regexp.MustCompile(`(?i)\b(looking good|nice (shirt|car|ride|outfit|shoes|jacket)|you look (great|good|nice)|love (your|the) (style|look)|beautiful|handsome|cute)\b`)},
	{"personal_disclosure", "open", 0.65, false, true, regexp.MustCompile(`(?i)\b(i('m| am) (so |really |just )?(tired of|sick of|done with|pregnant|broke|getting divorced|moving)|my (wife|husband|girlfriend|boyfriend|kid|mom|dad|boss) (is|left|said|wants)|i (lost|quit|got fired from) my job|i('ve| have) been (working|living) here)\b`)},
	{"disagreement", "tense", 0.35, false, false, regexp.MustCompile(`(?i)\b(no way|that'?s (bullshit|not true|wrong)|you'?re wrong|i don'?t think so|whatever,? man|nah)\b`)},
	{"humor", "playful", 0.2, false, false, regexp.MustCompile(`(?i)\b(haha|lol|just kidding|you'?re funny|that'?s hilarious)\b`)},
	{"concern", "worried", 0.35, false, false, regexp.MustCompile(`(?i)\b(are you (ok|okay|alright|all right)|you good\?|what happened|is everything)\b`)},
	{"instruction", "neutral", 0.3, false, false, regexp.MustCompile(`(?i)^(go|come|get|give|take|put|wait|stop|move|look|listen|hurry)\b`)},
	{"farewell", "neutral", 0.1, false, false, regexp.MustCompile(`(?i)\b(bye|see (you|ya)|later|take care|good ?night|adi[oó]s)\b`)},
	{"greeting", "friendly", 0.1, true, false, regexp.MustCompile(`(?i)^\W*(hey|hi|hello|yo|sup|what'?s up|how'?s it going|morning|evening|hola|buenas)\b`)},
	{"question", "neutral", 0.2, false, false, regexp.MustCompile(`\?\s*$`)},
}

var nsrTopicWords = map[string]*regexp.Regexp{
	"work":      regexp.MustCompile(`(?i)\b(job|work(ing)?|shift|boss|paycheck)\b`),
	"money":     regexp.MustCompile(`(?i)\b(money|cash|rent|broke|bucks|pay)\b`),
	"police":    regexp.MustCompile(`(?i)\b(cops?|police|sheriff|arrest)\b`),
	"family":    regexp.MustCompile(`(?i)\b(mom|dad|wife|husband|kids?|family|brother|sister)\b`),
	"going out": regexp.MustCompile(`(?i)\b(tonight|party|club|bar|drinks?|going out)\b`),
	"violence":  regexp.MustCompile(`(?i)\b(gun|shoot|kill|fight|dead)\b`),
}

// classifyNativeSpeechMeaning: the line's intent and weight, from its words and how it was said (directed or
// not). Lightweight and local: no line goes to an AI for this.
func classifyNativeSpeechMeaning(sp *NativeSpeech) *NativeSpeechMeaning {
	m := &NativeSpeechMeaning{Intent: "casual_conversation", EmotionalTone: "neutral", Importance: 0.15, Confidence: 0.4}
	for _, r := range nsrIntentRules {
		if r.re.MatchString(sp.Text) {
			m.Intent, m.EmotionalTone, m.Importance, m.RelationshipRelevant, m.MemoryRelevant, m.Confidence = r.intent, r.tone, r.importance, r.rel, r.mem, 0.7
			break
		}
	}
	m.Directed = sp.RecipientID != "" && confirmedRecipient(sp.RecipientConfidence)
	m.Personal = m.Intent == "personal_disclosure" || (m.Directed && (m.Intent == "threat" || m.Intent == "insult" || m.Intent == "compliment"))
	for t, re := range nsrTopicWords {
		if re.MatchString(sp.Text) {
			m.Topics = append(m.Topics, t)
		}
	}
	if !m.Directed {
		m.Importance *= 0.6 // said to nobody in particular
		m.RelationshipRelevant = false
	}
	if sp.IsScripted || sp.IsCutscene {
		m.RelationshipRelevant = false
	}
	if !shouldPersistInterruptedSpeech(sp) {
		m.MemoryRelevant, m.RelationshipRelevant = false, false
	}
	return m
}

// identifyNativeSpeechSignificance: tier 1 (context only), 2 (an episode) or 3 (memory-worthy)
func identifyNativeSpeechSignificance(m *NativeSpeechMeaning) int {
	switch {
	case m == nil:
		return 1
	case m.MemoryRelevant && m.Importance >= 0.6:
		return 3
	case m.Importance >= 0.35:
		return 2
	}
	return 1
}

func classifyNativeSpeechExperience(sp *NativeSpeech) int {
	return identifyNativeSpeechSignificance(sp.Meaning)
}

// ---------------------------------------------------------------- experiences (tier 2)

// shouldPersistNativeSpeechExperience: known people, a listener the game named, heard in full, street dialogue
// (scripted only when the setting says full)
func shouldPersistNativeSpeechExperience(sp *NativeSpeech) bool {
	c := C()
	if !c.NativeLivingExperience || !expOn() || !sp.Committed || !shouldPersistInterruptedSpeech(sp) {
		return false
	}
	if sp.IsCutscene || (sp.IsScripted && c.NativeScriptedContext != "full") {
		return false
	}
	return sp.RecipientID != "" && confirmedRecipient(sp.RecipientConfidence) && sp.Chain == currentChainName()
}

func nativeExpKey(id string) string {
	if id == "player" {
		return "player"
	}
	if n := resolveExistingNPC(id); n != nil {
		return n.Key
	}
	return ""
}

// recordNativeSpeechExperience: the line into the two people's conversation episode (Living Experiences keeps
// only its meaningful acts and writes it up when the conversation is quiet), then patterns and relationships
func recordNativeSpeechExperience(sp *NativeSpeech) {
	if !shouldPersistNativeSpeechExperience(sp) {
		return
	}
	a, b := nativeExpKey(sp.SpeakerID), nativeExpKey(sp.RecipientID)
	if a == "" || b == "" || a == b {
		return
	}
	if classifyNativeSpeechExperience(sp) >= 2 {
		recordDeliveredSpeechExperience(a, b, sp.Text, sp.Location)
		nsrDiag.experiences.Add(1)
	}
	applyNativeInteractionExperience(sp)
	accumulateNativeSpeechPattern(sp)
}

// recordNativeConversationExperience: a finished conversation with something meaningful in it: the companions
// and persistent people who only witnessed it keep a memory of it, as something they heard (not a fact)
func recordNativeConversationExperience(c *NativeConversation) {
	cfg := C()
	if !cfg.NativeLivingExperience || c.Importance < 0.6 || c.Summary == "" || c.Chain != currentChainName() {
		return
	}
	if c.Scripted && cfg.NativeScriptedContext != "full" {
		return
	}
	names := make([]string, 0, len(c.Participants))
	for _, p := range c.Participants {
		names = append(names, npcNameOrPlayer(p))
	}
	kept := 0
	for _, id := range c.Audience {
		if kept >= 4 || id == "player" || containsStr(c.Participants, id) {
			continue
		}
		n := resolveExistingNPC(id)
		if n == nil || !(n.Persistent || isCompanionNPC(*n)) {
			continue
		}
		addMemory(id, fmt.Sprintf("(%s) You overheard %s: %s", provObservedStatement, strings.Join(names, " and "), truncate(c.Summary, 260)))
		kept++
	}
	if kept > 0 {
		nsrDiag.conversationMemories.Add(1)
	}
}

// promoteNativeExperience: a lasting memory for someone, once per topic a day, with its provenance
func promoteNativeExperience(id, prov, text string) {
	if n := resolveExistingNPC(id); n == nil || !(n.Persistent || isCompanionNPC(*n)) {
		return
	}
	k := id + "|" + text
	nsrPatMu.Lock()
	if t, ok := nsrPromoted[k]; ok && time.Since(t) < 24*time.Hour {
		nsrPatMu.Unlock()
		return
	}
	nsrPromoted[k] = time.Now()
	nsrPatMu.Unlock()
	addMemory(id, "("+prov+") "+text)
	nsrDiag.promoted.Add(1)
}

// ---------------------------------------------------------------- patterns (tier 3)

var (
	nsrPatMu    sync.Mutex
	nsrPatterns = map[string][]time.Time{} // "speaker|recipient|polarity" -> when (chain-scoped: reset with the chain)
	nsrPromoted = map[string]time.Time{}
)

func resetNativeSpeechPatterns() {
	nsrPatMu.Lock()
	nsrPatterns = map[string][]time.Time{}
	nsrPromoted = map[string]time.Time{}
	nsrPatMu.Unlock()
}

func nativePolarity(intent string) string {
	switch intent {
	case "insult", "annoyance", "threat", "warning":
		return "negative"
	case "greeting", "gratitude", "compliment", "humor", "apology":
		return "positive"
	}
	return ""
}

func countNativePattern(key string) int {
	nsrPatMu.Lock()
	defer nsrPatMu.Unlock()
	now := time.Now()
	keep := nsrPatterns[key][:0]
	for _, t := range nsrPatterns[key] {
		if now.Sub(t) < 24*time.Hour {
			keep = append(keep, t)
		}
	}
	keep = append(keep, now)
	nsrPatterns[key] = keep
	if len(nsrPatterns) > 2000 {
		nsrPatterns = map[string][]time.Time{key: keep}
	}
	return len(keep)
}

// accumulateNativeSpeechPattern: the same kind of thing again and again becomes something people know: the one
// who keeps saying it, and the companions who keep seeing strangers react to the player that way
func accumulateNativeSpeechPattern(sp *NativeSpeech) {
	m := sp.Meaning
	if m == nil || !m.Directed {
		return
	}
	pol := nativePolarity(m.Intent)
	if pol == "" {
		return
	}
	if n := countNativePattern(sp.SpeakerID + "|" + sp.RecipientID + "|" + pol); n == 3 {
		recordNativeRelationshipPattern(sp, pol)
	}
	if sp.RecipientID == "player" && pol == "negative" {
		for _, id := range sp.AudienceIDs { // a companion who saw it happen three times in a day
			if id == "player" || id == sp.SpeakerID {
				continue
			}
			if w := resolveExistingNPC(id); w != nil && isCompanionNPC(*w) && countNativePattern(id+"|saw|player-negative") >= 3 {
				promoteNativeExperience(id, provInferredPattern, fmt.Sprintf("You've noticed %s keeps rubbing strangers the wrong way; people around here often react badly to them.", playerName()))
			}
		}
	}
}

// recordNativeRelationshipPattern: the third time in a day: a note on the relationship and a memory for the speaker
func recordNativeRelationshipPattern(sp *NativeSpeech, pol string) {
	who := npcNameOrPlayer(sp.RecipientID)
	if pol == "negative" {
		bumpRelationNative(sp, 0, -2, fmt.Sprintf("keeps having words with %s (game dialogue)", who))
		promoteNativeExperience(sp.SpeakerID, provInferredPattern, fmt.Sprintf("You keep getting irritated with %s; it's happened again and again lately.", who))
	} else {
		bumpRelationNative(sp, 0.3, 1, fmt.Sprintf("friendly with %s again and again (game dialogue)", who))
		promoteNativeExperience(sp.SpeakerID, provInferredPattern, fmt.Sprintf("You and %s have been getting along; you keep running into each other on good terms.", who))
	}
}

// ---------------------------------------------------------------- relationships

var nsrRelAt = map[string]time.Time{} // pair -> last native bump (under nsrPatMu)

// applyNativeInteractionExperience / updateNativeRelationshipSignals: one line moves a relationship a little at
// most, once per pair every 10 minutes, and only between known people the game itself paired
func applyNativeInteractionExperience(sp *NativeSpeech) {
	m := sp.Meaning
	if m == nil || !m.RelationshipRelevant || !m.Directed {
		return
	}
	updateNativeRelationshipSignals(sp, m)
}

func updateNativeRelationshipSignals(sp *NativeSpeech, m *NativeSpeechMeaning) {
	switch nativePolarity(m.Intent) {
	case "positive":
		aff := 0.3
		if m.Intent == "greeting" {
			aff = 0 // a greeting makes people more familiar, not friends
		}
		bumpRelationNative(sp, 0.05, aff, "")
	case "negative":
		aff := -0.5
		if m.Intent == "threat" {
			aff = -1.5
		}
		bumpRelationNative(sp, 0.02, aff, "")
	}
}

func bumpRelationNative(sp *NativeSpeech, fam, aff float64, note string) {
	a, b := nativeExpKey(sp.SpeakerID), nativeExpKey(sp.RecipientID)
	if a == "" || b == "" || a == b || sp.Chain != currentChainName() {
		return
	}
	k := a + "|" + b
	nsrPatMu.Lock()
	if t, ok := nsrRelAt[k]; ok && time.Since(t) < 10*time.Minute && note == "" {
		nsrPatMu.Unlock()
		return
	}
	nsrRelAt[k] = time.Now()
	nsrPatMu.Unlock()
	bumpRelation(sp.SpeakerID, sp.RecipientID, fam, aff, note)
	nsrDiag.relationshipSignals.Add(1)
}

// ---------------------------------------------------------------- voice harvesting

// attachNativeSpeechToHarvest: a voice clip harvested from the game's audio, with the words the game says that
// line holds: a text file next to it (same name, .txt), and an example for the person
func attachNativeSpeechToHarvest(id string, start, end time.Time, wavPath string, durMS int, clean bool) {
	sp := nativeSpeechForClip(id, start, end)
	if sp == nil {
		return
	}
	ex := finalizeNativeVoiceExample(sp, wavPath, durMS, clean)
	if !validateNativeVoiceExample(ex, sp) {
		return
	}
	_ = os.WriteFile(strings.TrimSuffix(wavPath, filepath.Ext(wavPath))+".txt", []byte(ex.Text+"\n"), 0o644)
	n := resolveExistingNPC(id)
	if n == nil {
		return
	}
	nsm.mu.Lock()
	list := append(nsm.examples[n.Key], ex)
	if len(list) > 30 {
		list = list[len(list)-30:]
	}
	nsm.examples[n.Key] = list
	nsm.mu.Unlock()
	nsrDiag.voiceExamples.Add(1)
}

func finalizeNativeVoiceExample(sp *NativeSpeech, wavPath string, durMS int, clean bool) NativeVoiceExample {
	conf := 0.5
	if sp.TextSource == "memory" || sp.TextSource == "subtitle" {
		conf = 0.9
	}
	if !clean {
		conf = 0
	}
	return NativeVoiceExample{SpeechID: sp.ID, NPCID: sp.SpeakerID, VoiceHash: sp.VoiceHash, Text: sp.Text, AudioPath: wavPath, DurationMS: durMS, Confidence: conf, CapturedAt: time.Now()}
}

// validateNativeVoiceExample: the game's own words (not a transcription), a speaker it named, heard, one voice
func validateNativeVoiceExample(ex NativeVoiceExample, sp *NativeSpeech) bool {
	return ex.Confidence >= 0.9 && ex.Text != "" && sp.SpeakerResolved && !sp.FallbackSpeaker && sp.Audible && !sp.IsViceNETGenerated && !sp.IsPlayer
}

// nsrCorrelateVoiceBankRecord: the line's voice hash with its speaker the game named: a vote for which voice
// bank this person speaks with (the same learning the voice-line hook feeds, tied for certain this time)
func nsrCorrelateVoiceBankRecord(sp *NativeSpeech) {
	if !C().LearnVoiceBanks {
		return
	}
	onVoiceBank(sp.SpeakerID, sp.VoiceHash, 0, sp.TextKey, 1, 1, false)
	nsrDiag.voiceBankVotes.Add(1)
}

// nsrCaptureVoiceText: issue #183's third argument of the voice-line function (0x02A91C10) is not read: nobody
// has run it, and ViceNet doesn't read game memory on a guess. Reported as voiceTextHook=false.
func nsrCaptureVoiceText() bool { return false }
