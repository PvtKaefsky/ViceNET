package main

import (
	"encoding/json"
	"testing"
)

func TestConversationsOnly255(t *testing.T) {
	cfgMu.Lock()
	old := *cfg
	cfg.ConversationsOnly, cfg.Narration, cfg.WorldEvents, cfg.GMReactions, cfg.GameMaster = true, true, true, true, true
	cfgMu.Unlock()
	defer func() { cfgMu.Lock(); *cfg = old; cfgMu.Unlock() }()
	c := C()
	if c.Narration || c.WorldEvents || c.GMReactions || c.GMTexts || c.Customers {
		t.Fatal("event systems still on")
	}
	if !c.GameMaster {
		t.Fatal("NPC conversations turned off")
	}
	if s := storedConfig(); !s.Narration || !s.WorldEvents {
		t.Fatal("the saved settings were changed")
	}
	// every key named in the list is a real setting that reads false while on
	b, _ := json.Marshal(c)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	for _, k := range conversationsOnlyOff {
		v, ok := m[k].(bool)
		if !ok || v {
			t.Errorf("%s: %v %v", k, m[k], ok)
		}
	}
}
