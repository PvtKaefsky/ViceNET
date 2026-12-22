package main

import (
	"fmt"
	"net/http"
	"testing"
)

func answerWith(w http.ResponseWriter, content string) {
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"choices":[{"message":{"content":%s}}]}`, jsonQuote(content))
}

func Test_STORE_23_LateReplyStaysInItsChain(t *testing.T) {
	const key, kept = "vn:vn-0001", "Bo Lind"
	defer manualAI.Add(-1)
	manualAI.Add(1)
	reply := `{"first":"Zed","last":"Zorn","summary":"The other one.","occupation":"florist"}`
	for name, tc := range map[string]struct {
		request int
		ask     func() bool
	}{
		"bio":          {1, func() bool { _, err := generateBio(key, ""); return err == nil }},
		"persona name": {1, func() bool { return enrichPersona(key) }},
		"persona bio":  {2, func() bool { return enrichPersona(key) }},
	} {
		t.Run(name, func(t *testing.T) {
			withChain(t, "store23a")
			asked := 0
			withAI(t, func(w http.ResponseWriter, _ *http.Request) {
				if asked++; asked == tc.request {
					if err := switchChain("store23b"); err != nil {
						t.Error(err)
					}
					addPerson(&NPC{Key: key, VNID: "vn-0001", Persistent: true, Name: kept, First: "Bo", Last: "Lind", Age: 41})
				}
				answerWith(w, reply)
			})
			addPerson(&NPC{Key: key, VNID: "vn-0001", Persistent: true, Name: "Ana", First: "Ana", KeepFirst: true})
			if tc.ask() {
				t.Error("the late reply counts as stored")
			}
			if asked < tc.request {
				t.Fatalf("%d requests, the chain was never switched", asked)
			}
			if n := npcSnapshot(key); n.Name != kept || n.Age != 41 || n.Bio != nil || n.DOB != "" || n.Occupation != "" {
				t.Errorf("the other person changed: %+v", n)
			}
		})
	}
}

func Test_STORE_23_LateAgencySuggestion(t *testing.T) {
	defer manualAI.Add(-1)
	manualAI.Add(1)
	for _, late := range []bool{false, true} {
		withChain(t, "store23c")
		p := testPed("92", 2)
		prev := currentWorld()
		setWorld(snap(p))
		t.Cleanup(func() { setWorld(prev) })
		observeNPCs(snap(p))
		withAI(t, func(w http.ResponseWriter, _ *http.Request) {
			if late {
				if err := switchChain("store23d"); err != nil {
					t.Error(err)
				}
			}
			answerWith(w, `{"speaker":"Ana","direction":"You ask about the boat."}`)
		})
		updateConfig(func(c *Config) { c.Roles["default"] = c.Roles["meta"] })
		withNPC(p.ID, func(n *NPC) { n.Name = "Ana" })
		clearQueue := locked(&agMu, func() { agQueue = nil })
		clearQueue()
		t.Cleanup(clearQueue)
		agAsk(pluginByID("agency"), agBuiltinLenses[1], []Ped{p})
		agMu.Lock()
		if got := len(agQueue); (got == 0) != late {
			t.Errorf("chain switched %v: %d suggestions", late, got)
		}
		agMu.Unlock()
	}
}
