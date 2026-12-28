package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// (2.3.6) the role's reasoning setting reaches OpenAI-compatible providers other than OpenRouter (it did nothing
// there), DeepSeek's thinking switch follows it, and the role's Parameters box goes into the request last.
func TestRoleReasoningAndParams236(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = map[string]any{}
		_ = json.Unmarshal(b, &got)
		w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer srv.Close()
	var oldRole Role
	var oldP []Provider
	updateConfig(func(c *Config) {
		oldRole = c.Roles["meta"]
		oldP = append([]Provider(nil), c.Providers...)
		for i := range c.Providers {
			if c.Providers[i].ID == "nvidia" || c.Providers[i].ID == "deepseek" {
				c.Providers[i].BaseURL, c.Providers[i].APIKey = srv.URL+"/v1", "k"
			}
		}
		r := c.Roles["meta"]
		r.ReasoningEffort, r.Params = "high", nil
		c.Roles["meta"] = r
	})
	t.Cleanup(func() { updateConfig(func(c *Config) { c.Roles["meta"] = oldRole; c.Providers = oldP }) })
	msgs := []Msg{{Role: "user", Content: "hi"}}
	if _, err := chatWith("meta", "nvidia", ModelParam{Name: "some/model", Temperature: 0.7}, 100, 10, msgs, "test"); err != nil {
		t.Fatal(err)
	}
	if got["reasoning_effort"] != "high" {
		t.Fatalf("an OpenAI-compatible provider gets the role's reasoning: %v", got)
	}
	if _, err := chatWith("meta", "deepseek", ModelParam{Name: "deepseek-flash"}, 100, 10, msgs, "test"); err != nil {
		t.Fatal(err)
	}
	if th, _ := got["thinking"].(map[string]any); th["type"] != "enabled" {
		t.Fatalf("DeepSeek thinks when the role asks for reasoning: %v", got)
	}
	updateConfig(func(c *Config) {
		r := c.Roles["meta"]
		r.ReasoningEffort = ""
		r.Params = map[string]any{"max_tokens": 5000.0, "temperature": 1.0, "top_p": 1.0, "stop": []any{"#"}, "model": "nope",
			"extra_body": map[string]any{"reasoning": map[string]any{"exclude": true, "enabled": true, "effort": "max"}}}
		c.Roles["meta"] = r
	})
	if _, err := chatWith("meta", "nvidia", ModelParam{Name: "some/model", Temperature: 0.7}, 100, 10, msgs, "test"); err != nil {
		t.Fatal(err)
	}
	re, _ := got["reasoning"].(map[string]any)
	if got["max_tokens"] != 5000.0 || got["temperature"] != 1.0 || got["top_p"] != 1.0 || got["model"] != "some/model" || re["effort"] != "max" || got["extra_body"] != nil {
		t.Fatalf("the role's parameters win (model stays): %v", got)
	}
	if _, err := chatWith("meta", "deepseek", ModelParam{Name: "deepseek-flash"}, 100, 10, msgs, "test"); err != nil {
		t.Fatal(err)
	}
	if th, _ := got["thinking"].(map[string]any); th["type"] != "disabled" {
		t.Fatalf("no reasoning setting: DeepSeek's thinking stays off: %v", got)
	}
}
