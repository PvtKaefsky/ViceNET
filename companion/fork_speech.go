package main

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"time"
)

// aiSpeechTime holds when the last AI speech ends or ended. Every read and write takes its lock.
type aiSpeechTime struct {
	mu sync.Mutex
	at time.Time
}

func (a *aiSpeechTime) Set(t time.Time) {
	a.mu.Lock()
	a.at = t
	a.mu.Unlock()
}

func (a *aiSpeechTime) Get() time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.at
}

var (
	junkPhrases = map[string]bool{
		"продолжение следует": true, "конец": true, "поет": true, "субтитры": true, "спасибо за просмотр": true,
		"подписывайтесь на канал": true, "музыкальная заставка": true, "динамичная музыка": true,
	}
	junkCredit = regexp.MustCompile(`^(?:субтитры (?:сделал|делал|создал|создавал|подогнал|подготовил|добавил)а? \S+(?: \S+)?|редактор субтитров \S+(?: \S+){0,4})$`)
	junkSplit  = regexp.MustCompile(`[.!?…]+(?:\s+|$)`)
)

// ruJunk reports whether text consists only of phrases Whisper writes in Russian for noise or silence, whatever their
// case and end punctuation. A subtitle credit with a name is one.
func ruJunk(text string) bool {
	low := strings.ReplaceAll(strings.ToLower(strings.Join(strings.Fields(text), " ")), "ё", "е")
	if junkPhrase(low) {
		return true
	}
	found := false
	for _, part := range junkSplit.Split(low, -1) {
		if strings.Trim(part, " ") == "" {
			continue
		}
		if !junkPhrase(part) {
			return false
		}
		found = true
	}
	return found
}

func junkPhrase(s string) bool {
	s = strings.Trim(s, ".!?…,-– ")
	return junkPhrases[s] || junkCredit.MatchString(s)
}

const playerFirstWhy = "your own words come first"

var (
	sttMu       sync.Mutex
	gameLineOn  bool
	playerClips int
)

// playerSpeech transcribes a clip of the player in the chosen language, ahead of game lines on local Whisper. The text
// is empty where Whisper wrote only a junk phrase.
func playerSpeech(p *PCM) (string, error) { return playerSpeechContext(context.Background(), p) }

func playerSpeechContext(ctx context.Context, p *PCM) (string, error) {
	sttMu.Lock()
	playerClips++
	sttMu.Unlock()
	defer func() {
		sttMu.Lock()
		playerClips--
		sttMu.Unlock()
	}()
	text, err := transcribeContext(ctx, p, nameHints(), C().STTLanguage)
	if err != nil || ruJunk(text) {
		return "", err
	}
	return text, nil
}

// referenceText transcribes a voice reference with the sample key sk: a recording the player made for a person in the
// language Whisper hears, any other sample as the game's English. The local Whisper server takes a request with no
// language as English and detects it only for "auto".
func referenceText(sk string, p *PCM) (string, error) {
	lang := "en"
	if strings.HasPrefix(sk, "npc:") {
		lang = ""
		if C().STTProvider == "whisper_local" {
			lang = "auto"
		}
	}
	return transcribeContext(context.Background(), resample(p, 16000), "", lang)
}

// localGameSlot takes the one slot local Whisper has for game lines. It is free while no game line holds it and no
// clip of the player waits. freeGameSlot gives it back.
func localGameSlot() bool {
	sttMu.Lock()
	defer sttMu.Unlock()
	if gameLineOn || playerClips > 0 {
		return false
	}
	gameLineOn = true
	return true
}

func freeGameSlot() {
	sttMu.Lock()
	gameLineOn = false
	sttMu.Unlock()
}

// playerFirst returns why a game line may not go to the recognizer now: on local Whisper, a clip of the player waits
// or is transcribed. It returns "" otherwise.
func playerFirst() string {
	sttMu.Lock()
	defer sttMu.Unlock()
	if playerClips > 0 && C().STTProvider == "whisper_local" {
		return playerFirstWhy
	}
	return ""
}

// gameLineWords returns what the game line in pcm says, or why it is not written down. It gives the line's slot back.
func gameLineWords(id string, pcm *PCM) (text, why string) {
	defer freeGameSlot()
	if why := playerFirst(); why != "" {
		return "", why
	}
	text, err := transcribe(resample(pcm, 16000))
	return vanillaWords(id, text, err)
}

// slotTakenWhy returns why a game line got no slot.
func slotTakenWhy() string {
	if C().STTProvider != "whisper_local" {
		return "three lines already being written down"
	}
	sttMu.Lock()
	defer sttMu.Unlock()
	if !gameLineOn && playerClips > 0 {
		return playerFirstWhy
	}
	return "another line already being written down"
}

// hintPrompt returns the recognizer's prompt for the comma-separated names in the language lang, with the names' Cyrillic
// forms for ru. It is empty where no name is left.
func hintPrompt(names, lang string) string {
	if lang != "ru" {
		return "Names: " + names + "."
	}
	var list []string
	for _, n := range strings.Split(names, ", ") {
		if n != "the player" {
			list = append(list, displayName(n))
		}
	}
	if list == nil {
		return ""
	}
	return "Имена: " + strings.Join(list, ", ") + "."
}
