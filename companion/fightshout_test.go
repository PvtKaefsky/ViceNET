package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime/debug"
	"sync/atomic"
	"testing"
	"time"
)

// A bystander's fight shout (runCombatChatter: npcRespond with chain 99) has no speech turn. Reading the
// turn's mode for the line's priority ended ViceNet.exe in the middle of a fight.
func TestFightShoutWithoutATurnIsSaid(t *testing.T) {
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": "Get down, get down!"}}}})
	}))
	defer srv.Close()
	old := C()
	worldMu.RLock()
	oldWorld, on, at, moved, bg := world, connected, lastSnapAt, lastGTMove, inBackground
	worldMu.RUnlock()
	updateConfig(func(c *Config) {
		c.Providers = append([]Provider(nil), c.Providers...)
		for i := range c.Providers {
			c.Providers[i].BaseURL, c.Providers[i].APIKey = srv.URL+"/v1", "key"
		}
		c.TTSEngine, c.AIOn = "off", true
	})
	t.Cleanup(func() {
		updateConfig(func(c *Config) { *c = old })
		worldMu.Lock()
		// the clock too: left as a game that stopped ticking, later tests' orders would be dropped as "paused"
		world, connected, lastSnapAt, lastGTMove, inBackground = oldWorld, on, at, moved, bg
		worldMu.Unlock()
	})
	who := func(i int) string { return fmt.Sprintf("%032x", 0x5afe0+i) }
	ped := func(i int) map[string]any {
		return map[string]any{"id": who(i), "x": 3.0 + float64(i), "y": 2.0, "z": 1.0, "model": 7700 + i, "mk": fmt.Sprintf("%016X", 7700+i),
			"male": true, "human": true, "hp": 200, "mhp": 200, "flee": true, "mv": "run"}
	}
	b, _ := json.Marshal(map[string]any{"t": "snap", "ms": 1000, "gt": 1000, "fg": true, "clock": map[string]any{"h": 14},
		"player": map[string]any{"x": 1.0, "y": 1.0, "z": 1.0, "hp": 200, "mhp": 200, "combat": true, "shooting": true, "armed": true, "male": true},
		"peds":   []any{ped(1), ped(2)}})
	handleGameLine(b)
	for i := 1; i <= 2; i++ {
		withNPC(npcSnapshot(who(i)).Key, func(n *NPC) { n.Name = fmt.Sprintf("Bystander %d", i) })
	}
	before := asked.Load()
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("the shout ended the program: %v\n%s", r, debug.Stack())
			}
		}()
		npcRespond(who(1), who(2), "*Shooting and fighting all around; shout at this person. One quick shout, at most eight words.*", 99)
	}()
	for end := time.Now().Add(3 * time.Second); asked.Load() == before && time.Now().Before(end); {
		time.Sleep(20 * time.Millisecond)
	}
	if asked.Load() == before {
		t.Fatal("the shout never reached the dialogue model")
	}
}
