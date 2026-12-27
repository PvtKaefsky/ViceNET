package main

import (
	"strings"
	"testing"
	"time"
)

// (2.2.61) §28: the structured frame: one answer, validated section by section.
func TestOmniFrameParse261(t *testing.T) {
	out := "```json\n" + `{"scene":{"type":"Restaurant","desc":"A small diner with booths.","cond":"normal","light":"bright"},
	"people":[{"box":[0.2,0.15,0.35,0.9],"act":"standing at the counter","wear":["white shirt","black trousers"],"hold":["handbag"]},{"box":[2,0,3,1],"act":"bad box"}],
	"vehicles":"not a list",
	"objects":[{"name":"bar stool","use":"sit","pos":"by the counter"},{"name":"coffee machine","use":"brew","price":""}],
	"signs":["Coffee $4.00"],"hazards":[],"center":"coffee machine"}` + "\n```"
	f := parseOmniFrame(out)
	if !f.Structured || f.Scene.Type != "restaurant" || f.Scene.Desc == "" {
		t.Fatalf("scene: %+v", f.Scene)
	}
	if len(f.People) != 1 || f.People[0].Ref != "p1" || len(f.People[0].Clothing) != 2 {
		t.Fatalf("one valid person (the bad box dropped): %+v", f.People)
	}
	if len(f.Vehicles) != 0 || !containsStr(f.Invalid, "vehicles") {
		t.Fatal("a broken section is dropped, the rest survives")
	}
	if len(f.Objects) != 2 || f.Objects[1].Use != "" {
		t.Fatalf("objects kept, an unknown use cleared: %+v", f.Objects)
	}
	if f.Center != "coffee machine" || len(f.Signs) != 1 {
		t.Fatal("centre and signs")
	}
	// not JSON at all: the text is the description (malformed answers never break anything)
	g := parseOmniFrame("A sunny beach with palm trees.")
	if g.Structured || g.Scene.Desc != "A sunny beach with palm trees." {
		t.Fatal("plain text: kept as the description")
	}
	for _, bad := range []string{"", "{", `{"people":[{"box":"x"}]}`, `{"scene":5}`, strings.Repeat("{", 50)} {
		_ = parseOmniFrame(bad) // never panics
	}
}

// one prompt, smaller than the old scene prompt with its "described a moment ago" text (no previous description)
func TestOmniFramePromptBudget261(t *testing.T) {
	nw := omniFramePrompt("Ocean Beach, outdoors", false, "14:00", "sunny")
	if strings.Contains(nw, "moment ago") {
		t.Fatal("no previous description in the request")
	}
	prev := strings.Repeat("word ", 90) // a typical 90-word previous description
	old := renderPrompt("omnisight_scene.tmpl", map[string]any{"Place": "Ocean Beach, outdoors", "Indoors": false, "Weather": "sunny", "Time": "14:00", "Previous": prev})
	if len(nw) > len(old)+len(renderPrompt("omnisight_items", map[string]any{"Place": "Ocean Beach", "Indoors": false}))/3 {
		t.Fatalf("the one prompt (%d chars) is about the size of the old scene prompt (%d)", len(nw), len(old))
	}
	if len(nw) > 1500 {
		t.Fatalf("compact: %d chars", len(nw))
	}
}

// the inventory and the centre object come from the same frame: no request of their own
func TestOmniFrameInventory261(t *testing.T) {
	f := OmniFrame{Player: [3]float64{1000, 2000, 0}, Place: "test spot", Objects: []OFObject{{Name: "vending machine", Use: "buy", Price: "$2"}}, Signs: []string{"OPEN"}}
	before := callCount()
	if n := ingestFrameInventory(f); n == 0 {
		t.Fatal("ingested")
	}
	inventoryScene(nil, "", false)
	nameLookedObject(nil, "x")
	if callCount() != before {
		t.Fatal("no vision request from the inventory or the object name")
	}
	key := spotKey(1000, 2000, 0)
	invMu.Lock()
	inv := invs[key]
	invMu.Unlock()
	if inv == nil || inv.Items[0].Price != "$2" {
		t.Fatal("kept per spot")
	}
}

func callCount() int { return len(listCalls()) }

var _ = time.Now
