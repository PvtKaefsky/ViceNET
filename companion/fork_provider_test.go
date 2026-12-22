package main

import (
	"strings"
	"testing"
)

func Test_ENG_11_MalformedProviderAddress(t *testing.T) {
	engConfig(t)
	updateConfig(func(c *Config) {
		for i := range c.Providers {
			c.Providers[i].BaseURL, c.Providers[i].APIKey = "http://localhost :1234/v1", engKey
		}
		c.ElevenLabsKey = engKey
		c.Roles["decisions"] = Role{Provider: "openrouter_decisions", Models: []ModelParam{{Name: "eng-11"}}}
	})
	callMu.Lock()
	first := callID
	callMu.Unlock()
	for name, call := range map[string]func() error{
		"chat": func() error {
			_, err := chatWith("default", "openrouter", ModelParam{Name: "eng-11"}, 10, 1, []Msg{{Role: "user", Content: "hi"}}, "")
			return err
		},
		"decide": func() error {
			_, _, err := decide("next", map[string]any{}, DecisionQuestion{Type: "choice"}, "")
			return err
		},
		"account": func() error {
			_, err := providerReq("elevenlabs", "GET", "http://localhost :1234/v1/voices")
			return err
		},
		"pull":   func() error { return ollamaPull("http://localhost :1234/v1", "m") },
		"models": func() error { _, err := listModels("openrouter"); return err },
		"gemini": func() error { _, err := geminiGenerate(engKey, "m", "hi", "Kore", "", true); return err },
	} {
		if err := call(); err == nil || !strings.Contains(err.Error(), "invalid character") {
			t.Errorf("%s: %v", name, err)
		}
	}
	callMu.Lock()
	defer callMu.Unlock()
	recorded := 0
	for _, c := range calls {
		if c.ID > first && c.Model == "eng-11" && c.Error != "" {
			recorded++
		}
	}
	if recorded != 2 {
		t.Errorf("%d failed calls recorded, want chat and decide", recorded)
	}
}
