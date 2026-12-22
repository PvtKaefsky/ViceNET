package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func Test_ENG_15_DecisionHasRoomToThink(t *testing.T) {
	var asked float64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &in)
		asked, _ = in["max_tokens"].(float64)
		w.Write([]byte(`{"choices":[{"message":{"content":"{\"choice\": \"s2\", \"confidence\": 0.9}"}}]}`))
	}))
	t.Cleanup(srv.Close)
	old := C()
	t.Cleanup(func() { updateConfig(func(c *Config) { *c = old }) })
	for set, want := range map[int]float64{0: 1024, 200: 200, 60: 60, 20: 60} {
		updateConfig(func(c *Config) {
			c.Roles["decisions"] = Role{Provider: "lmstudio", Models: []ModelParam{{"local-model", 0}}, MaxTokens: set}
			for i := range c.Providers {
				if c.Providers[i].ID == "lmstudio" {
					c.Providers[i].BaseURL = srv.URL + "/v1"
				}
			}
		})
		got, _, err := decide("target", nil, DecisionQuestion{Criteria: map[string]string{"s1": "Bob", "s2": "Lucia"}}, "player target")
		if err != nil || got != "s2" || asked != want {
			t.Errorf("max_tokens %d: asked for %v and got %q (%v), want %v", set, asked, got, err, want)
		}
	}
}
