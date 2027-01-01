package main

// (2.5.10) Native Speech Recognition: the pipeline on a stand-in for the game (no game, no plugin).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	nsA = "aa00000000000000000000000000ns01"
	nsB = "aa00000000000000000000000000ns02"
	nsC = "aa00000000000000000000000000ns03"
	nsD = "aa00000000000000000000000000ns04"
	nsE = "aa00000000000000000000000000ns05" // arrives later, far off
)

func nsrWorld(t *testing.T) {
	t.Helper()
	in := int64(0)
	worldMu.Lock()
	old, oldConn := world, connected
	world = &Snapshot{Player: Player{ID: "player", X: 0, Y: 0}, Peds: []Ped{
		{ID: nsA, Human: true, HP: 150, X: 2, Int: &in},
		{ID: nsB, Human: true, HP: 150, X: 3, Int: &in},
		{ID: nsC, Human: true, HP: 150, X: 6, Y: 2, Int: &in},
		{ID: nsD, Human: true, HP: 150, X: 8, Y: 2, Int: &in},
		{ID: nsE, Human: true, HP: 150, X: 400, Int: &in},
	}}
	connected = true
	worldMu.Unlock()
	t.Cleanup(func() { worldMu.Lock(); world, connected = old, oldConn; worldMu.Unlock() })
	oldCfg := C()
	updateConfig(func(c *Config) {
		c.GameSpeechRecognitionMode, c.LogVanillaSpeech, c.NativeSubtitles, c.NativeRecordConversations = "native", true, true, true
		c.NativeReactions, c.NativeLivingExperience, c.NativeScriptedContext, c.HearingRadius = true, true, "conservative", 20
	})
	t.Cleanup(func() { updateConfig(func(c *Config) { *c = oldCfg }) })
	resetNativeSpeechChain()
}

func nsrItem(ph string, inst int64, spk, lis, text string, mod func(w *nativeSpeechWire)) nativeSpeechItem {
	s, c := nativeSpeechScope()
	w := nativeSpeechWire{Phase: ph, Instance: inst, Src: "speech_object", Cat: "ambient", Speaker: spk, Listener: lis, Text: text, TextSrc: "memory"}
	if text == "" {
		w.TextSrc = ""
	}
	if lis == "player" {
		w.Listener, w.LisPl = "", true
	}
	if mod != nil {
		mod(&w)
	}
	return nativeSpeechItem{w: w, session: s, chain: c, at: time.Now()}
}

func nsrLine(inst int64, spk, lis, text string, mod func(w *nativeSpeechWire)) {
	processNativeSpeech(nsrItem("start", inst, spk, lis, text, mod))
	processNativeSpeech(nsrItem("end", inst, spk, lis, "", nil))
}

func nsrDialogue(id string) (DLine, bool) {
	for _, d := range dialogueLog() {
		if d.NativeSpeechID == id {
			return d, true
		}
	}
	return DLine{}, false
}

func nsrID(inst int64) string {
	s, _ := nativeSpeechScope()
	return "nsr-" + s + "-" + itoa(int(inst))
}

// The game's own words stay as they are: only its ~formatting~ goes. No speech-to-text filter applies.
func TestNativeTextClean(t *testing.T) {
	for in, want := range map[string]string{
		"~z~You need to ~b~back~s~ up.": "You need to back up.",
		"Fuck off, pendejo!":            "Fuck off, pendejo!",
		"  Hey.  ":                      "Hey.",
		"Thanks":                        "Thanks", // Whisper's junk list has it: a real native "Thanks" stays
		"~n~":                           "",
	} {
		if got := cleanNativeSpeechText(in); got != want {
			t.Fatalf("%q -> %q, want %q", in, got, want)
		}
	}
}

// One line, reported by the speech object and again by its subtitle: one occurrence, one dialogue entry, with
// the audience of the time; someone far off isn't in it.
func TestNativeOneOccurrence(t *testing.T) {
	nsrWorld(t)
	processNativeSpeech(nsrItem("start", 11, nsA, "player", "", nil))
	processNativeSpeech(nsrItem("update", 11, nsA, "player", "What are you looking at?", nil))
	processNativeSpeech(nsrItem("start", 0x80000001, nsA, "", "What are you looking at?", func(w *nativeSpeechWire) { w.Src, w.TextSrc = "subtitle", "subtitle" }))
	nsm.mu.RLock()
	n := len(nsm.active)
	nsm.mu.RUnlock()
	if n != 1 {
		t.Fatalf("%d active occurrences, want 1 (the subtitle merged)", n)
	}
	processNativeSpeech(nsrItem("end", 0x80000001, nsA, "", "", nil))
	processNativeSpeech(nsrItem("end", 11, nsA, "", "", nil))
	d, ok := nsrDialogue(nsrID(11))
	if !ok {
		t.Fatal("not written down")
	}
	if d.TargetID != "player" || d.RecipientConfidence != "native" || d.Origin != "native" || !d.Vanilla {
		t.Fatalf("entry %+v", d)
	}
	if !containsStr(d.AudienceIDs, "player") || !containsStr(d.AudienceIDs, nsB) || containsStr(d.AudienceIDs, nsE) {
		t.Fatalf("audience %v", d.AudienceIDs)
	}
	count := 0
	for _, x := range dialogueLog() {
		if x.Text == "What are you looking at?" && x.SpeakerID == nsA {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("%d dialogue entries for one line", count)
	}
}

// Two speech objects are two lines (a repeated greeting is said twice); two speakers at once stay apart.
func TestNativeNoFalseMerge(t *testing.T) {
	nsrWorld(t)
	processNativeSpeech(nsrItem("start", 21, nsA, "", "Hey.", nil))
	processNativeSpeech(nsrItem("start", 22, nsA, "", "Hey.", nil))
	processNativeSpeech(nsrItem("start", 23, nsB, "", "Hey.", nil))
	processNativeSpeech(nsrItem("start", 0x80000002, nsC, "", "Hey.", func(w *nativeSpeechWire) { w.Src = "subtitle" }))
	nsm.mu.RLock()
	n := len(nsm.active)
	nsm.mu.RUnlock()
	if n != 4 {
		t.Fatalf("%d occurrences, want 4", n)
	}
}

// A line from a session or chain that's over is dropped; a new session starts empty.
func TestNativeSessionIsolation(t *testing.T) {
	nsrWorld(t)
	it := nsrItem("start", 31, nsA, "", "Old session line.", nil)
	resetNativeSpeechSession()
	processNativeSpeech(it)
	processNativeSpeech(nativeSpeechItem{w: nativeSpeechWire{Phase: "end", Instance: 31}, session: it.session, chain: it.chain, at: time.Now()})
	for _, d := range dialogueLog() {
		if d.Text == "Old session line." {
			t.Fatal("a line of an old session was written")
		}
	}
	it2 := nsrItem("start", 32, nsA, "", "Wrong chain.", nil)
	it2.chain = "some-other-chain"
	processNativeSpeech(it2)
	nsm.mu.RLock()
	n := len(nsm.active)
	nsm.mu.RUnlock()
	if n != 0 {
		t.Fatal("a line of another chain was taken")
	}
}

// What someone heard is what was said while they were there: a later arrival doesn't know it, wherever they
// stand now; the old distance rule stays for lines without a recorded audience.
func TestNativeHistoricalOverhearing(t *testing.T) {
	nsrWorld(t)
	nsrLine(41, nsA, "player", "Keep this between us, it's confidential.", nil)
	// E walks up to where it was said
	worldMu.Lock()
	w2 := *world
	w2.Peds = append([]Ped(nil), world.Peds...)
	w2.Peds[4].X = 2.5
	world = &w2
	worldMu.Unlock()
	if strings.Contains(heardBy(nsE, 20), "confidential") {
		t.Fatal("someone who came later heard it")
	}
	if !strings.Contains(heardBy(nsB, 20), "confidential") {
		t.Fatal("someone who was there didn't hear it")
	}
	addDialogue(nsA, "", "An ordinary line nearby.", "ai", false, "")
	if !strings.Contains(heardBy(nsE, 20), "An ordinary line nearby.") {
		t.Fatal("a line without a recorded audience should still go by distance")
	}
}

// Three lines back and forth: one conversation; unrelated talk a little further off: its own.
func TestNativeConversationGrouping(t *testing.T) {
	nsrWorld(t)
	nsrLine(51, nsA, nsB, "You been working here long?", nil)
	nsrLine(52, nsB, nsA, "About three years.", nil)
	nsrLine(53, nsA, nsB, "That's longer than I expected.", nil)
	nsrLine(54, nsC, nsD, "Did you see the game last night?", nil)
	nsrConvMu.Lock()
	defer nsrConvMu.Unlock()
	var ab, cd *NativeConversation
	for _, c := range nsm.conversations {
		if c.has(nsA) {
			ab = c
		}
		if c.has(nsC) {
			cd = c
		}
	}
	if ab == nil || len(ab.SpeechIDs) != 3 || !strings.Contains(ab.Summary, "About three years.") {
		t.Fatalf("A-B conversation: %+v", ab)
	}
	if cd == nil || cd == ab || cd.has(nsA) {
		t.Fatal("C-D was grouped with A-B")
	}
}

// ViceNet's own lines (lip sync, a game line it asked for) never become dialogue or an event (no loops); a
// muted line isn't heard by anyone; TV and radio belong to nobody.
func TestNativeLoopsMutedMedia(t *testing.T) {
	nsrWorld(t)
	nsrLine(61, nsA, "", "Lip-sync filler line.", func(w *nativeSpeechWire) { w.ViceNet = true })
	expectGameLine(nsB)
	nsrLine(62, nsB, "", "A game line ViceNet asked for.", nil)
	nsrLine(63, nsC, "", "A muted line.", func(w *nativeSpeechWire) { w.Muted = true })
	nsrLine(64, "", "", "Tonight on the news...", func(w *nativeSpeechWire) { w.Cat, w.Src = "media", "subtitle" })
	for _, d := range dialogueLog() {
		switch d.Text {
		case "Lip-sync filler line.", "A game line ViceNet asked for.", "A muted line.", "Tonight on the news...":
			t.Fatalf("written down: %q", d.Text)
		}
	}
	// the marker is used up: B's next line is theirs
	nsrLine(65, nsB, "", "Now my own words.", nil)
	if _, ok := nsrDialogue(nsrID(65)); !ok {
		t.Fatal("B's own line after the game line wasn't written down")
	}
}

// Which lines may be answered: not ViceNet's, not scripted, not a trivial greeting; an insult at someone may.
func TestNativeReactionGate(t *testing.T) {
	base := func() *NativeSpeech {
		return &NativeSpeech{Committed: true, Audible: true, SpeakerResolved: true, SpeakerID: nsA, RecipientID: "player", RecipientConfidence: "native", Category: "ambient"}
	}
	old := C()
	updateConfig(func(c *Config) { c.NativeReactions = true })
	defer updateConfig(func(c *Config) { *c = old })
	sp := base()
	sp.Text = "Fuck off, asshole."
	sp.Meaning = classifyNativeSpeechMeaning(sp)
	if pub, react := shouldPublishNativeSpeechEvent(sp); !pub || !react {
		t.Fatalf("an insult at the player: publish %v react %v (%+v)", pub, react, sp.Meaning)
	}
	sp = base()
	sp.Text = "Hey."
	sp.Meaning = classifyNativeSpeechMeaning(sp)
	if _, react := shouldPublishNativeSpeechEvent(sp); react {
		t.Fatal("a greeting was reactable")
	}
	sp = base()
	sp.Text, sp.IsScripted = "You're dead, you hear me?", true
	sp.Meaning = classifyNativeSpeechMeaning(sp)
	if _, react := shouldPublishNativeSpeechEvent(sp); react {
		t.Fatal("scripted dialogue was reactable")
	}
	sp = base()
	sp.Text, sp.IsViceNETGenerated = "Anything.", true
	if pub, _ := shouldPublishNativeSpeechEvent(sp); pub {
		t.Fatal("ViceNet's own line was published")
	}
}

func TestNativeMeaning(t *testing.T) {
	for text, want := range map[string]string{
		"Back up, man.":               "warning",
		"Thanks, I appreciate it.":    "gratitude",
		"I'll kill you, I swear.":     "threat",
		"I'm so tired of this job.":   "personal_disclosure",
		"Hey, how's it going":         "greeting",
		"Nice weather for it, right?": "question",
	} {
		sp := &NativeSpeech{Text: text, RecipientID: nsB, RecipientConfidence: "native"}
		if m := classifyNativeSpeechMeaning(sp); m.Intent != want {
			t.Fatalf("%q: %s, want %s", text, m.Intent, want)
		}
	}
	// an inferred listener isn't "directed": nothing lasting comes of it
	sp := &NativeSpeech{Text: "Fuck you.", RecipientID: nsB, RecipientConfidence: "inferred"}
	if m := classifyNativeSpeechMeaning(sp); m.Directed || m.RelationshipRelevant {
		t.Fatalf("inferred listener: %+v", m)
	}
}

// Native mode never sends game audio to speech-to-text; hybrid only for a line without the game's words.
func TestNativeWhisperRetired(t *testing.T) {
	nsrWorld(t)
	if transcribeWanted() {
		t.Fatal("native mode wants speech-to-text")
	}
	if gameClipTranscribe(nsA, time.Now().Add(-2*time.Second), time.Now(), true) {
		t.Fatal("native mode transcribes a clip")
	}
	withText := &NativeSpeech{Text: "Words.", SpeakerResolved: true, Audible: true}
	updateConfig(func(c *Config) { c.GameSpeechRecognitionMode = "hybrid" })
	if shouldTranscribeGameSpeech(withText, true) {
		t.Fatal("hybrid transcribes a line the game gave words for")
	}
	if shouldTranscribeGameSpeech(nil, true) {
		t.Fatal("hybrid transcribes a clip no line owns")
	}
	if mergeWhisperFallback(nsA, "Made-up words", time.Now().Add(-5*time.Second)) {
		t.Fatal("a transcription nobody asked for was merged")
	}
}

// 2.5.9 settings: someone who had writing down the game's lines off starts with it off.
func TestNativeMigration(t *testing.T) {
	dir := t.TempDir()
	defer loadConfig(baseDir)
	for _, c := range []struct {
		json, want string
	}{
		{`{"config_version":"2.5.9","transcribe_vanilla":false,"log_vanilla_speech":true}`, "off"},
		{`{"config_version":"2.5.9","transcribe_vanilla":true,"log_vanilla_speech":false}`, "off"},
		{`{"config_version":"2.5.9","transcribe_vanilla":true,"log_vanilla_speech":true}`, "native"},
		{`{"config_version":"2.5.10","game_speech_recognition_mode":"hybrid","transcribe_vanilla":true,"log_vanilla_speech":true}`, "hybrid"},
	} {
		if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(c.json), 0o644); err != nil {
			t.Fatal(err)
		}
		loadConfig(dir)
		if got := C().GameSpeechRecognitionMode; got != c.want {
			t.Fatalf("%s: mode %q, want %q", c.json, got, c.want)
		}
	}
	d := defaultConfig()
	if d.GameSpeechRecognitionMode != "native" || !d.NativeSubtitles || d.NativeCutsceneContext || d.NativeShowRecipients || d.NativeSpeechDiagnostics || d.NativeScriptedContext != "conservative" {
		t.Fatal("defaults")
	}
	page, _ := webFS.ReadFile("web/index.html")
	for _, k := range []string{"game_speech_recognition_mode", "native_speech_subtitles", "native_speech_reactions", "native_speech_living_experience", "native_speech_scripted_context", "native_speech_cutscene_context", "native_speech_diagnostics", "native_speech_show_recipients", "native_speech_speaker_names", "native_speech_record_conversations", "native_speech_skip_game_subtitled"} {
		if !strings.Contains(string(page), k) {
			t.Fatalf("no dashboard setting for %s", k)
		}
	}
}

// The wire format ViceNet.asi sends decodes; junk doesn't.
func TestNativeDecode(t *testing.T) {
	w, err := decodeNativeSpeech([]byte(`{"t":"nspeech","ph":"start","i":7,"src":"speech_object","cat":"ambient","ms":1,"spk":"` + nsA + `","rs":393217,"pl":false,"lpl":true,"vh":1234,"key":99,"dm":1,"txt":"Hey you.","tsrc":"memory","mut":false,"vn":false,"legacy":false}`))
	if err != nil || w.Instance != 7 || w.Speaker != nsA || !w.LisPl || w.Text != "Hey you." || w.Voice != 1234 {
		t.Fatalf("%+v %v", w, err)
	}
	if _, err := decodeNativeSpeech([]byte(`{"t":"nspeech","ph":"sideways","i":7}`)); err == nil {
		t.Fatal("bad phase accepted")
	}
	if _, err := decodeNativeSpeech([]byte(`{"t":"nspeech","ph":"start"}`)); err == nil {
		t.Fatal("no instance accepted")
	}
}

// (2.5.12) a line whose speaker ViceNet couldn't place still reaches the log and the Live Feed (and its subtitle
// goes to the bottom), and the speech object's words arriving later are one occurrence with its subtitle
func TestNativeUnplacedLine(t *testing.T) {
	nsrWorld(t)
	before := nsrDiag.lines.Load()
	processNativeSpeech(nsrItem("start", 71, "", "", "", func(w *nativeSpeechWire) { w.RawSpk = 393300 }))
	processNativeSpeech(nsrItem("update", 71, "", "", "Watch where you're going!", func(w *nativeSpeechWire) { w.RawSpk = 393300 }))
	processNativeSpeech(nsrItem("start", 0x80000071, "", "", "Watch where you're going!", func(w *nativeSpeechWire) { w.RawSpk, w.Src, w.TextSrc = 393300, "subtitle", "subtitle" }))
	nsm.mu.RLock()
	n := len(nsm.active)
	nsm.mu.RUnlock()
	if n != 1 {
		t.Fatalf("%d occurrences, want 1 (same game id)", n)
	}
	processNativeSpeech(nsrItem("end", 0x80000071, "", "", "", nil))
	processNativeSpeech(nsrItem("end", 71, "", "", "", nil))
	if got := nsrDiag.lines.Load() - before; got != 1 {
		t.Fatalf("%d lines noted, want 1", got)
	}
	for _, d := range dialogueLog() {
		if d.Text == "Watch where you're going!" {
			t.Fatal("an unplaced speaker's line was written as someone's dialogue")
		}
	}
}

// (2.5.13) subtitles only for what you can hear: TV shows (named speakers, no speaker id) and far-off people aren't
// shown; someone next to you is
func TestNativeSubtitleOnlyWhatYouHear(t *testing.T) {
	nsrWorld(t)
	shown := nsrDiag.presented.Load()
	nsrLine(81, "", "", "That's it for tonight! See you next time!", func(w *nativeSpeechWire) {
		w.Src, w.Cat, w.TextSrc, w.Name = "subtitle", "scripted", "subtitle", "Host"
	})
	nsrLine(82, "", "", "♪ go and get a bag ♪", func(w *nativeSpeechWire) { w.Src, w.TextSrc = "subtitle", "subtitle" })
	nsrLine(83, nsE, "", "Yo, over here!", nil) // placed, but 400 m off
	if got := nsrDiag.presented.Load() - shown; got != 0 {
		t.Fatalf("%d subtitles shown for lines you couldn't hear", got)
	}
	nsm.mu.RLock()
	var tv *NativeSpeech
	for _, sp := range nsm.recent {
		if sp.instance == 81 {
			tv = sp
		}
	}
	nsm.mu.RUnlock()
	if tv == nil || !tv.IsMedia || tv.IsScripted {
		t.Fatalf("a TV line with a named speaker and no speaker id isn't TV: %+v", tv)
	}
	nsrLine(84, nsA, "player", "You're looking good, socio!", nil)
	if got := nsrDiag.presented.Load() - shown; got != 1 {
		t.Fatalf("%d subtitles for the person next to you, want 1", got)
	}
}
