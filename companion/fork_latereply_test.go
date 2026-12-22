package main

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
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

const lateKey = "vn:vn-0001"

func latePerson(name string) *NPC {
	on := true
	return &NPC{Key: lateKey, VNID: "vn-0001", Persistent: true, Name: name, DynamicBio: &on, Bio: &Bio{Looks: name + "'s looks", Summary: name + "'s life"},
		Meta: map[string]any{bioDayField: "2030-01-01"}}
}

// switchedReply answers each request with content after a switch to chain, where Bo Lind has the key of lateKey.
func switchedReply(t *testing.T, chain, content string) *int {
	asked := 0
	withAI(t, func(w http.ResponseWriter, _ *http.Request) {
		if asked++; asked == 1 {
			if err := switchChain(chain); err != nil {
				t.Error(err)
			}
			addPerson(latePerson("Bo Lind"))
		}
		answerWith(w, content)
	})
	return &asked
}

func Test_STORE_26_LateDescription(t *testing.T) {
	defer manualAI.Add(-1)
	manualAI.Add(1)
	shot := filepath.Join(t.TempDir(), "shot.png")
	f, err := os.Create(shot)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(png.Encode(f, image.NewRGBA(image.Rect(0, 0, 64, 64))), f.Close()); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VICENET_TEST_IMAGE", shot)
	if _, err := captureGame(); err != nil {
		t.Skip("the screenshot stand-in is not for Windows")
	}
	withChain(t, "store26a")
	p, mid := testPed("93", 2), 0.5
	p.SX, p.SY = &mid, &mid
	prev := currentWorld()
	setWorld(snap(p))
	t.Cleanup(func() { setWorld(prev) })
	asked := switchedReply(t, "store26b", `{"description":"A tall woman in red.","tattoos":"a snake","clothing":"a red coat"}`)
	updateConfig(func(c *Config) { c.Roles["vision"] = c.Roles["meta"] })
	mux := http.NewServeMux()
	webV3(mux)
	describe := func() int {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/fw/persistent/describe", strings.NewReader(`{"vn":"vn-0001"}`)))
		return w.Code
	}
	onScreen := func(name string) {
		n := latePerson(name)
		n.ID = p.ID
		addPerson(n)
	}
	onScreen("Ana")
	if code := describe(); code != 409 || *asked != 1 {
		t.Errorf("HTTP %d after %d requests, want 409 after 1", code, *asked)
	}
	if n := npcSnapshot(lateKey); n.Appearance.Description != "" || n.Bio.Looks != "Bo Lind's looks" {
		t.Errorf("the other person changed: %+v, %+v", n.Appearance, n.Bio)
	}
	onScreen("Bo Lind")
	if code := describe(); code != 200 || npcSnapshot(lateKey).Bio.Looks != "A tall woman in red." {
		t.Errorf("without a switch: HTTP %d, %+v", code, npcSnapshot(lateKey).Bio)
	}
}

func Test_STORE_27_NameAndDataChangeTogether(t *testing.T) {
	names := map[string]string{"store27a": "Ana", "store27b": "Bo Lind"}
	withChain(t, "store27a")
	fill := func() {
		name := names[C().SaveChain]
		addPerson(latePerson(name))
		locked(&memMu, func() { memories[lateKey], memDirty = []*Memory{{Actor: lateKey, Content: name}}, true })()
		locked(&relMu, func() { rels["player|"+lateKey] = &Relation{A: "player", B: lateKey, Notes: []string{name}} })()
	}
	fill()
	if err := switchChain("store27b"); err != nil {
		t.Fatal(err)
	}
	fill()
	stop := make(chan struct{})
	var wg sync.WaitGroup
	var switches atomic.Int32
	for what, read := range map[string]func() string{
		"person": func() string {
			if n := npcSnapshot(lateKey); n.Key != "" {
				return n.Name
			}
			return "nobody"
		},
		"memory": func() (got string) {
			locked(&memMu, func() {
				for _, m := range memories[lateKey] {
					got = m.Content
				}
			})()
			return got
		},
		"relation": func() (got string) {
			locked(&relMu, func() {
				if r := rels["player|"+lateKey]; r != nil {
					got = r.Notes[0]
				}
			})()
			return got
		},
	} {
		atOnce(&wg, func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				before, chain := switches.Load(), C().SaveChain
				if got := read(); got != "" && got != names[chain] && C().SaveChain == chain && switches.Load() == before {
					t.Errorf("a request of chain %s sees the %s of %q", chain, what, got)
					return
				}
			}
		})
	}
	for range 10 {
		for _, name := range []string{"store27a", "store27b"} {
			if err := switchChain(name); err != nil {
				t.Error(err)
			}
			switches.Add(1)
		}
	}
	close(stop)
	wg.Wait()
}

func Test_STORE_28_LateDailyBio(t *testing.T) {
	defer manualAI.Add(-1)
	manualAI.Add(1)
	withChain(t, "store28a")
	asked := switchedReply(t, "store28b", `{"summary":"A new day.","occupation":"florist"}`)
	addPerson(latePerson("Ana"))
	updateDynamicBio("2030-01-02")
	if *asked != 1 {
		t.Fatalf("%d requests, want 1", *asked)
	}
	n := npcSnapshot(lateKey)
	if n.Name != "Bo Lind" || n.Bio.Summary != "Bo Lind's life" || n.Meta[bioDayField] != "2030-01-01" {
		t.Errorf("the other person changed: %+v, %v", n.Bio, n.Meta)
	}
	updateDynamicBio("2030-01-02")
	if n := npcSnapshot(lateKey); n.Bio.Summary != "A new day." || n.Meta[bioDayField] != "2030-01-02" {
		t.Errorf("their own daily bio: %+v, %v", n.Bio, n.Meta)
	}
}
