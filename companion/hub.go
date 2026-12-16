package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Live feed for the dashboard (Server-Sent Events).

type FeedItem struct {
	ID   int64    `json:"id"`
	Time string   `json:"time"`
	Kind string   `json:"kind"` // event, speech, player, narration, action, system, ai
	Text string   `json:"text"`
	Who  string   `json:"who,omitempty"`
	Data any      `json:"data,omitempty"`
	GT   string   `json:"gt,omitempty"`  // (2.1.28) in-game time when it happened
	LLM  *FeedLLM `json:"llm,omitempty"` // (2.1.28) the AI call behind it: model, latency, cost
}

type FeedLLM struct {
	ID       int64   `json:"id"`       // (2.1.31) the AI call (opens in the feed's detail window)
	Job      string  `json:"job"`      // (2.1.29) the job in plain words: Dialogue, Action, Meta, Game Master...
	Provider string  `json:"provider"` // OpenRouter, Inworld...
	Model    string  `json:"model"`
	Role     string  `json:"role,omitempty"`
	MS       int64   `json:"ms"`
	Cost     float64 `json:"cost"`
	Tok      int     `json:"tok,omitempty"`
}

// feedGameTime: "Tue 2:05 PM" in the game, "" when the game isn't running.
func feedGameTime() string {
	s := currentWorld()
	if s == nil || (s.Clock.H == 0 && s.Clock.M == 0 && s.Clock.Dow == 0) {
		return ""
	}
	h12, ap := s.Clock.H%12, "AM"
	if h12 == 0 {
		h12 = 12
	}
	if s.Clock.H >= 12 {
		ap = "PM"
	}
	d := ""
	if s.Clock.Dow >= 0 && s.Clock.Dow < 7 {
		d = dayNames[s.Clock.Dow][:3] + " "
	}
	return fmt.Sprintf("%s%d:%02d %s", d, h12, s.Clock.M, ap)
}

// feedLLM: the AI call an item points at ("call" in its data), for the feed.
func feedLLM(kind, who string, data any) *FeedLLM {
	var id int64
	if m, ok := data.(map[string]any); ok {
		id, _ = m["call"].(int64)
	}
	callMu.Lock()
	defer callMu.Unlock()
	if id <= 0 && who != "" {
		// (2.1.29) a memory, bio, thought, scene or narration published right after the AI call made for that person:
		// that call (only within 15 s, and only one made for exactly this name)
		switch kind {
		case "memory", "bio", "thought", "gm", "narration", "diary":
			if cid := lastCallBy[who]; cid > 0 {
				for i := len(calls) - 1; i >= 0 && i >= len(calls)-60; i-- {
					if c := calls[i]; c.ID == cid && time.Since(c.Time) < 15*time.Second {
						id = cid
					}
				}
			}
		}
	}
	if id <= 0 {
		return nil
	}
	for i := len(calls) - 1; i >= 0 && i >= len(calls)-400; i-- {
		if c := calls[i]; c.ID == id {
			return &FeedLLM{ID: c.ID, Job: jobLabel(c.Role, c.Kind), Provider: providerLabel(c.Provider), Model: c.Model, Role: c.Role, MS: c.LatencyMS, Cost: c.Cost, Tok: c.PromptTok + c.OutTok}
		}
	}
	return nil
}

// jobLabel: an AI role in plain words for the Live Feed.
func jobLabel(role, kind string) string {
	switch role {
	case "default", "dialogue":
		return "Dialogue"
	case "combat":
		return "Combat lines"
	case "meta":
		return "Meta"
	case "action_evaluation", "actions":
		return "Action"
	case "gamemaster_evaluation", "gamemaster":
		return "Game Master"
	case "memory":
		return "Memory"
	case "CharacterProfileGeneration":
		return "Character bio"
	case "vision":
		return "Vision"
	case "listening":
		return "Listening"
	case "decisions":
		return "Decision"
	case "DiaryGeneration":
		return "Diary"
	case "UniversalTranslator":
		return "Speech style"
	case "narration":
		return "Narration"
	case "tts":
		return "Voice"
	case "stt":
		return "Speech-to-text"
	}
	for _, d := range roleDefs {
		if d.Name == role {
			return d.Label
		}
	}
	if role == "" && kind != "" {
		return strings.ToUpper(kind[:1]) + kind[1:]
	}
	return role
}

func providerLabel(p string) string {
	switch p {
	case "openrouter", "openrouter_decisions":
		return "OpenRouter"
	case "openai":
		return "OpenAI"
	case "inworld":
		return "Inworld"
	case "elevenlabs":
		return "ElevenLabs"
	case "groq":
		return "Groq"
	case "nvidia":
		return "NVIDIA"
	case "lmstudio":
		return "LM Studio"
	case "ollama":
		return "Ollama"
	case "gemini", "gemini_tts":
		return "Gemini"
	}
	return p
}

var (
	hubMu   sync.Mutex
	hubSubs = map[chan []byte]bool{}
	feed    []FeedItem
	feedID  int64
)

func publish(kind, who, text string, data any) {
	gt, llm := feedGameTime(), feedLLM(kind, who, data) // outside hubMu (they take other locks)
	hubMu.Lock()
	feedID++
	it := FeedItem{ID: feedID, Time: time.Now().Format("15:04:05"), Kind: kind, Who: who, Text: text, Data: data, GT: gt, LLM: llm}
	feed = append(feed, it)
	if len(feed) > 500 {
		feed = feed[len(feed)-500:]
	}
	if who != "" {
		docWrite(kind, who+": "+text)
	} else {
		docWrite(kind, text)
	}
	b, _ := json.Marshal(map[string]any{"type": "feed", "item": it})
	for ch := range hubSubs {
		select {
		case ch <- b:
		default:
		}
	}
	hubMu.Unlock()
}

// broadcast sends a non-feed message (e.g. "call" when an AI call is logged).
func broadcast(typ string, v any) {
	b, _ := json.Marshal(map[string]any{"type": typ, "data": v})
	hubMu.Lock()
	for ch := range hubSubs {
		select {
		case ch <- b:
		default:
		}
	}
	hubMu.Unlock()
}

func subscribe() chan []byte {
	ch := make(chan []byte, 64)
	hubMu.Lock()
	hubSubs[ch] = true
	hubMu.Unlock()
	return ch
}

func unsubscribe(ch chan []byte) {
	hubMu.Lock()
	delete(hubSubs, ch)
	hubMu.Unlock()
}

func feedSnapshot() []FeedItem {
	hubMu.Lock()
	defer hubMu.Unlock()
	out := make([]FeedItem, len(feed))
	copy(out, feed)
	return out
}
