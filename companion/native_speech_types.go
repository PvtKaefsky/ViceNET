package main

// (2.5.10) Native Speech Recognition (NSR): the data model. See native_speech.go for the flow.

import (
	"sync"
	"time"
)

// NativeRecipientConfidence: how sure ViceNet is of who a native line was said to. Only native and subtitle are
// the game's own word; context and inferred are ViceNet's reading and never have lasting consequences.
type NativeRecipientConfidence string

const (
	RecipientNative   NativeRecipientConfidence = "native"
	RecipientSubtitle NativeRecipientConfidence = "subtitle"
	RecipientContext  NativeRecipientConfidence = "context"
	RecipientInferred NativeRecipientConfidence = "inferred"
	RecipientUnknown  NativeRecipientConfidence = "unknown"
)

// confirmedRecipient: the game itself named the listener
func confirmedRecipient(c string) bool {
	return c == string(RecipientNative) || c == string(RecipientSubtitle)
}

// DialogueOrigin: where a dialogue line came from, and so which of addDialogue's side effects it may have.
// Native lines are knowledge and context; they never act as something the player said to an NPC (no intent
// answered, no hangout accepted, no quest step, no attraction, no names learned from a script).
type DialogueOrigin string

const (
	DialogueLegacy      DialogueOrigin = ""             // every line before 2.5.10: as it always was
	DialoguePlayerInput DialogueOrigin = "player_input" // typed or spoken by the player
	DialogueViceNET     DialogueOrigin = "vicenet"      // an AI line
	DialogueNative      DialogueOrigin = "native"       // the game's own line, read from the game
	DialogueFallbackSTT DialogueOrigin = "fallback_stt" // the game's own line, written down from its audio (hybrid)
)

// nativeSpeechWire: one "nspeech" line from ViceNet.asi (native_speech.h, nsrSend)
type nativeSpeechWire struct {
	Phase    string `json:"ph"`
	Instance int64  `json:"i"`
	Src      string `json:"src"` // speech_object, subtitle
	Cat      string `json:"cat"` // ambient, scripted, cutscene, media, unknown
	Ms       int64  `json:"ms"`
	Speaker  string `json:"spk"` // entity id (the snapshot's), when the game's id matched a ped around
	Listener string `json:"lis"`
	RawSpk   int64  `json:"rs"`
	RawLis   int64  `json:"rl"`
	Player   bool   `json:"pl"`  // the player character speaks
	LisPl    bool   `json:"lpl"` // said to the player character
	Voice    int64  `json:"vh"`
	Key      int64  `json:"key"`
	Type     int64  `json:"st"`
	Display  int64  `json:"dm"`
	Pieces   int64  `json:"pc"`
	Text     string `json:"txt"`
	TextSrc  string `json:"tsrc"` // memory, label, subtitle
	Name     string `json:"name"` // the subtitle's speaker name (the game's text for its key)
	Dur      int64  `json:"dur"`  // the subtitle's duration field as read (units unverified: diagnostics only)
	Muted    bool   `json:"mut"`  // ViceNet stops this ped's vanilla lines: not heard
	ViceNet  bool   `json:"vn"`   // ViceNet's own line (lip sync, a voice sample)
	Legacy   bool   `json:"legacy"`
	Fallback bool   `json:"fb"`  // the speaker came from the fallback id, not the voice's ped
	Int      bool   `json:"int"` // ended early (muted / interrupted)
}

// NativeSpeech: one canonical occurrence. Every source (the speech object, the subtitle, a hybrid-mode
// transcription) lands on the same one; it is written to the dialogue log once.
type NativeSpeech struct {
	ID      string `json:"id"`
	Session string `json:"session"`
	Chain   string `json:"chain"`

	Phase    string `json:"phase"`
	Source   string `json:"source"`
	Category string `json:"category"`

	SpeakerID   string `json:"speaker_id,omitempty"`
	RecipientID string `json:"recipient_id,omitempty"`

	RawSpeakerID   uint32 `json:"-"`
	RawRecipientID uint32 `json:"-"`

	SpeakerResolved   bool `json:"speaker_resolved"`
	RecipientResolved bool `json:"recipient_resolved"`

	RecipientConfidence string `json:"recipient_confidence"`

	Text       string `json:"text,omitempty"`
	TextSource string `json:"text_source,omitempty"` // memory, label, subtitle, fallback_stt
	TextKey    uint32 `json:"-"`
	VoiceHash  uint32 `json:"-"`
	SpeakerTag string `json:"speaker_name_label,omitempty"` // the game's own name for the speaker (subtitle)

	StartedAt time.Time `json:"started_at"`
	UpdatedAt time.Time `json:"updated_at"`
	EndedAt   time.Time `json:"ended_at,omitempty"`

	DurationMS int `json:"duration_ms"`

	Audible     bool `json:"audible"`
	Muted       bool `json:"muted"`
	Interrupted bool `json:"interrupted"`

	ConversationID string   `json:"conversation_id,omitempty"`
	AudienceIDs    []string `json:"audience,omitempty"`

	Location string  `json:"location,omitempty"`
	X, Y, Z  float64 `json:"-"`
	Interior int64   `json:"-"`

	IsViceNETGenerated bool `json:"vicenet_generated"`
	IsScripted         bool `json:"scripted"`
	IsMedia            bool `json:"media"`
	IsCutscene         bool `json:"cutscene"`
	IsPlayer           bool `json:"player_speaks"`
	FallbackSpeaker    bool `json:"-"`
	SubtitleSeen       bool `json:"-"`

	Presented bool `json:"presented"`
	Committed bool `json:"committed"`

	Meaning *NativeSpeechMeaning `json:"meaning,omitempty"`
	DLineID int64                `json:"dialogue_id,omitempty"`

	instance  int64 // the plugin's instance number (unique within one session)
	markerHit bool  // ViceNet asked the game for this line (a game line for them to say)
	reacted   bool
	seq       int64
}

// NativeSpeechContext: what is known about a native line when it is written down (dialogue log, prompts)
type NativeSpeechContext struct {
	SpeechID       string
	ConversationID string

	SpeakerID   string
	RecipientID string
	AudienceIDs []string

	Text     string
	Source   string
	Category string

	Location  string
	Timestamp time.Time

	RecipientConfidence string

	Observed    bool
	Audible     bool
	Interrupted bool
	Scripted    bool
}

// NativeConversation: native lines that belong together (an exchange between the same people, close in time)
type NativeConversation struct {
	ID      string `json:"id"`
	Session string `json:"session"`
	Chain   string `json:"chain"`

	Participants []string `json:"participants"`
	Audience     []string `json:"audience"`

	SpeechIDs []string `json:"speech_ids"`

	StartedAt    time.Time `json:"started_at"`
	LastSpeechAt time.Time `json:"last_speech_at"`
	EndedAt      time.Time `json:"ended_at,omitempty"`

	Location string `json:"location,omitempty"`

	Active   bool `json:"active"`
	Scripted bool `json:"scripted"`

	Importance float64 `json:"importance"`
	Summary    string  `json:"summary,omitempty"`
	lines      []string
	x, y       float64
}

// NativeSpeechMeaning: a local (no AI) reading of a line
type NativeSpeechMeaning struct {
	Intent        string  `json:"intent"`
	EmotionalTone string  `json:"tone"`
	Importance    float64 `json:"importance"`
	Confidence    float64 `json:"confidence"`

	Directed bool `json:"directed"`
	Personal bool `json:"personal"`

	RelationshipRelevant bool `json:"relationship_relevant"`
	MemoryRelevant       bool `json:"memory_relevant"`

	Topics []string `json:"topics,omitempty"`
}

// provenance of anything remembered from native dialogue: what someone said is not a fact
const (
	provObservedStatement = "observed_statement"
	provFirstHand         = "first_hand_experience"
	provInferredPattern   = "inferred_pattern"
	provVerifiedFact      = "verified_world_fact"
)

// NativeVoiceExample: a harvested voice clip with the words the game says it holds
type NativeVoiceExample struct {
	SpeechID   string    `json:"speech_id"`
	NPCID      string    `json:"npc_id"`
	VoiceHash  uint32    `json:"voice_hash"`
	Text       string    `json:"text"`
	AudioPath  string    `json:"audio_path"`
	DurationMS int       `json:"duration_ms"`
	Confidence float64   `json:"confidence"`
	CapturedAt time.Time `json:"captured_at"`
}

// ViceNETSpeechMarker: a line ViceNet itself asked the game to play on someone (a game line for them to say), so
// its native capture completes ViceNet's occurrence instead of starting a new one
type ViceNETSpeechMarker struct {
	ID           string
	NPCID        string
	StartedAt    time.Time
	ExpiresAt    time.Time
	VoiceHash    uint32
	ExpectedText string
}

// nativeSpeechStatusWire: "nspeechstatus" from ViceNet.asi
type nativeSpeechStatusWire struct {
	Supported       bool   `json:"supported"`
	Wanted          bool   `json:"wanted"`
	SpeechHook      bool   `json:"speechHook"`
	SubtitleHook    bool   `json:"subtitleHook"`
	VoiceTextHook   bool   `json:"voiceTextHook"`
	SpeechTripped   bool   `json:"speechTripped"`
	SubtitleTripped bool   `json:"subtitleTripped"`
	Why             string `json:"why"`
	Active          int64  `json:"active"`
	Starts          int64  `json:"starts"`
	Updates         int64  `json:"updates"`
	Ends            int64  `json:"ends"`
	WithText        int64  `json:"withText"`
	Subtitles       int64  `json:"subtitles"`
	ModSkipped      int64  `json:"modSubtitlesSkipped"`
	DupSuppressed   int64  `json:"dupSuppressed"`
	Dropped         int64  `json:"dropped"`
	Pending         int64  `json:"pending"`
	ReadFailures    int64  `json:"readFailures"`
	SpeechFaults    int64  `json:"speechFaults"`
	SubtitleFaults  int64  `json:"subtitleFaults"`
	Resolved        int64  `json:"resolved"`
	Unresolved      int64  `json:"unresolved"`
	Listeners       int64  `json:"listeners"`
	KeyAgree        int64  `json:"keyAgree"`
	KeyDisagree     int64  `json:"keyDisagree"`
	KeyTrusted      bool   `json:"keyTrusted"`
	Labels          bool   `json:"labels"`
	Drained         int64  `json:"drained"`
	At              time.Time
}

// NativeSpeechManager: every native occurrence of this game session and save chain
type NativeSpeechManager struct {
	mu sync.RWMutex

	active map[string]*NativeSpeech // by ID, still being spoken (or waiting for more sources)
	recent []*NativeSpeech          // finished, newest last (bounded)

	conversations map[string]*NativeConversation
	convOrder     []string

	session string
	chain   string
	sessN   int64
	seq     int64
	convSeq int64

	status   nativeSpeechStatusWire
	markers  []ViceNETSpeechMarker
	examples map[string][]NativeVoiceExample // npc key -> examples
}

var nsm = &NativeSpeechManager{active: map[string]*NativeSpeech{}, conversations: map[string]*NativeConversation{}, examples: map[string][]NativeVoiceExample{}}
