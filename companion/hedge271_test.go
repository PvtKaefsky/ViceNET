package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// The first call hangs; the second, sent after the hedge time, answers: its answer is used, well before the first.
func TestHedgedAnswer271(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if n == 1 {
			time.Sleep(3 * time.Second)
		}
		b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": map[int32]string{1: "slow", 2: "fast"}[n]}}}})
		w.Write(b)
	}))
	defer srv.Close()
	cfgMu.Lock()
	old := cfg
	c := *cfg
	c.Roles = map[string]Role{}
	for k, v := range old.Roles {
		c.Roles[k] = v
	}
	c.Roles["default"] = Role{Provider: "lmstudio", Models: []ModelParam{{"m", 0}}}
	c.Providers = append(c.Providers[:0:0], c.Providers...)
	for i := range c.Providers {
		if c.Providers[i].ID == "lmstudio" {
			c.Providers[i].BaseURL = srv.URL + "/v1"
		}
	}
	cfg = &c
	cfgMu.Unlock()
	defer func() { cfgMu.Lock(); cfg = old; cfgMu.Unlock() }()
	t0 := time.Now()
	out, err := chatStreamHedged("default", []Msg{{Role: "user", Content: "hi"}}, "test", 500*time.Millisecond, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if out != "fast" || time.Since(t0) > 2500*time.Millisecond {
		t.Fatalf("the second answer, in time: %q after %v", out, time.Since(t0))
	}
	// quick enough: one call only
	calls.Store(1) // the next is "call 2": answers at once
	out, _ = chatStreamHedged("default", []Msg{{Role: "user", Content: "hi"}}, "test", 2*time.Second, func(string) {})
	if out != "fast" || calls.Load() != 2 {
		t.Fatalf("no second request when the first is quick: %q, %d calls", out, calls.Load())
	}
}

func TestPossessiveNotThird271(t *testing.T) {
	if aboutNameThird("I'm handing you Yaneisy's lease papers.", "Yaneisy") {
		t.Fatal("whose papers isn't talking about her")
	}
	if !aboutNameThird("Natasha's been acting shady lately.", "Natasha") {
		t.Fatal("Natasha has been: still about her")
	}
}
