package main

// (2.2.28) Working memory and causal context. Each person keeps what they themselves saw or took part in for 15
// minutes (events keep their witnesses and actors; the event list itself forgets short-lived events in minutes),
// where the things they have came from (a hand-over, a purchase: kept per save chain in provenance.json), and
// what they set out to do (the actions they chose). A line's prompt gets these as facts, with what they can't
// know said plainly: whatever happened out of their sight they only know if someone told them. Nothing here is
// guessed: no inference is written in that the game didn't report.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type wmEntry struct {
	At      time.Time `json:"at"`
	EventID int64     `json:"event_id,omitempty"`
	Type    string    `json:"type"`
	Text    string    `json:"text"`
	How     string    `json:"how"` // saw | did | done_to_them | chose
	Imp     int       `json:"importance"`
}

type provEntry struct {
	Item  string    `json:"item"`
	From  string    `json:"from"` // who it came from (a name, or a place for a purchase)
	How   string    `json:"how"`  // handed | given | bought
	At    time.Time `json:"at"`
	Where string    `json:"where,omitempty"`
}

const wmKeep = 15 * time.Minute

var (
	wmMu sync.Mutex
	wm   = map[string][]wmEntry{} // relation key -> newest last

	provMu   sync.Mutex
	provPath string
	provData struct {
		Items map[string][]provEntry `json:"items"` // holder key -> where their things came from
	}

	// GameMaster: the events a pair already talked about (pair key -> event ids)
	gmDiscussedMu sync.Mutex
	gmDiscussed   = map[string]map[int64]time.Time{}
)

// wmSkip: event types that aren't developments (talk is in the dialogue history; movement noise)
func wmSkip(typ string) bool {
	switch typ {
	case "dialogue", "standing_close", "player_said", "package_add", "package_apply", "package_remove", "npc_name_learned", "action": // (2.5.7) package_apply: the real name of the event ("got package ViceNet_TalkPackage" reached people's prompts)
		return true
	}
	return strings.HasPrefix(typ, "locomotion_")
}

// wmNote: an event happened: everyone who saw it or was in it keeps it.
func wmNote(e Event) {
	if wmSkip(e.Type) || strings.TrimSpace(e.Text) == "" {
		return
	}
	add := func(id, how string) {
		k := relKey(id)
		if k == "" || k == "player" {
			return
		}
		wmMu.Lock()
		l := wm[k]
		for _, x := range l {
			if x.EventID == e.ID && e.ID != 0 {
				wmMu.Unlock()
				return
			}
		}
		l = append(l, wmEntry{At: e.Time, EventID: e.ID, Type: e.Type, Text: e.Text, How: how, Imp: e.Importance})
		wm[k] = wmTrim(l)
		wmMu.Unlock()
	}
	for i, a := range e.Actors {
		if i == 0 {
			add(a, "did")
		} else {
			add(a, "done_to_them")
		}
	}
	for _, w := range e.Witnesses {
		add(w, "saw")
	}
	provFromEvent(e)
	actsOnEvent(e) // (2.2.29) evidence for the situations going on
}

func wmTrim(l []wmEntry) []wmEntry {
	cut := 0
	for cut < len(l) && time.Since(l[cut].At) > wmKeep {
		cut++
	}
	l = l[cut:]
	if len(l) > 40 {
		l = l[len(l)-40:]
	}
	return l
}

// wmChose: someone chose an action (what they set out to do).
func wmChose(id, what string) {
	k := relKey(id)
	if k == "" || what == "" {
		return
	}
	wmMu.Lock()
	wm[k] = wmTrim(append(wm[k], wmEntry{At: time.Now(), Type: "intention", Text: what, How: "chose", Imp: 2}))
	wmMu.Unlock()
}

func wmOf(id string) []wmEntry {
	k := relKey(id)
	wmMu.Lock()
	defer wmMu.Unlock()
	wm[k] = wmTrim(wm[k])
	return append([]wmEntry(nil), wm[k]...)
}

func provFile() string { return filepath.Join(chainDir(), "provenance.json") }

func provLoadLocked() {
	f := provFile()
	if f == provPath && provData.Items != nil {
		return
	}
	provPath = f
	provData.Items = map[string][]provEntry{}
	if b, err := os.ReadFile(f); err == nil {
		_ = json.Unmarshal(b, &provData)
	}
	if provData.Items == nil {
		provData.Items = map[string][]provEntry{}
	}
}

func provSaveLocked() {
	b, err := json.MarshalIndent(provData, "", " ")
	if err != nil || provPath == "" {
		return
	}
	_ = os.WriteFile(provPath+".tmp", b, 0o644)
	_ = os.Rename(provPath+".tmp", provPath)
}

// provNote: holder got item from someone (or somewhere).
func provNote(holder, item, from, how, where string) {
	k := relKey(holder)
	item = strings.TrimSpace(item)
	if k == "" || k == "player" || item == "" || item == "something" {
		return
	}
	provMu.Lock()
	defer provMu.Unlock()
	provLoadLocked()
	l := append(provData.Items[k], provEntry{Item: item, From: from, How: how, At: time.Now(), Where: where})
	if len(l) > 30 {
		l = l[len(l)-30:]
	}
	provData.Items[k] = l
	provSaveLocked()
}

func provFromEvent(e Event) {
	switch e.Type {
	case "item_given", "item_handed", "gun_given":
	default:
		return
	}
	item, _ := e.Data["item"].(string)
	if g, _ := e.Data["gun"].(string); g != "" {
		item = g
	}
	from := "someone"
	if e.Originator == "player" {
		from = playerName()
	} else if n := npcName(e.Originator); n != "" {
		from = n
	}
	how := "handed"
	if e.Type == "item_given" {
		how = "given"
	}
	provNote(e.Target, item, from, how, "")
}

func provOf(id string) []provEntry {
	k := relKey(id)
	provMu.Lock()
	defer provMu.Unlock()
	provLoadLocked()
	return append([]provEntry(nil), provData.Items[k]...)
}

func wmAgo(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < 2*time.Minute:
		return "a minute ago"
	case d < time.Hour:
		return fmt.Sprintf("%d minutes ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d hours ago", int(d.Hours()))
	}
	return fmt.Sprintf("%d days ago", int(d.Hours()/24))
}

// causalContext: the facts of the last 15 minutes as this person knows them, where their things came from, and
// what they can't know. Names they don't know come out as how the person looks.
func causalContext(speaker string) []string {
	ents := wmOf(speaker)
	prov := provOf(speaker)
	if len(ents) == 0 && len(prov) == 0 {
		return nil
	}
	var b strings.Builder
	if len(ents) > 0 {
		b.WriteString("WHAT YOU KNOW HAPPENED IN THE LAST 15 MINUTES (facts: you were there; newest last):\n")
		from := 0
		if len(ents) > 10 {
			from = len(ents) - 10
		}
		for _, x := range ents[from:] {
			pre := ""
			switch x.How {
			case "did":
				pre = "(you did this) "
			case "done_to_them":
				pre = "(this was done to you) "
			case "chose":
				pre = "(your own action) "
			}
			b.WriteString("- " + wmAgo(x.At) + ": " + pre + x.Text + "\n")
		}
	}
	if len(prov) > 0 {
		b.WriteString("WHERE THINGS YOU HAVE CAME FROM:\n")
		from := 0
		if len(prov) > 6 {
			from = len(prov) - 6
		}
		for _, p := range prov[from:] {
			line := p.Item + ": "
			switch p.How {
			case "bought":
				line += "you bought it at " + p.From
			case "given", "handed":
				line += p.From + " handed it to you"
			default:
				line += "from " + p.From
			}
			b.WriteString("- " + line + " (" + wmAgo(p.At) + ")\n")
		}
	}
	b.WriteString("What you DON'T know: anything that happened out of your sight, unless someone told you. Don't explain why something happened beyond what you saw.")
	return []string{maskUnknownNames(speaker, b.String())}
}

// gmSharedDevelopments: what both of a pair saw in the last 15 minutes and haven't talked about yet, best first
// (importance, then how recent); and what only one of them saw (they can tell the other).
func gmSharedDevelopments(a, b string, max int) (both []wmEntry, onlyA, onlyB []wmEntry) {
	ea, eb := wmOf(a), wmOf(b)
	inB := map[int64]bool{}
	for _, x := range eb {
		if x.EventID != 0 {
			inB[x.EventID] = true
		}
	}
	inA := map[int64]bool{}
	pk := pairKeyGM(a, b)
	gmDiscussedMu.Lock()
	done := gmDiscussed[pk]
	gmDiscussedMu.Unlock()
	for _, x := range ea {
		if x.EventID == 0 || done[x.EventID] != (time.Time{}) {
			continue
		}
		inA[x.EventID] = true
		if inB[x.EventID] {
			both = append(both, x)
		} else if x.Imp >= 3 {
			onlyA = append(onlyA, x)
		}
	}
	for _, x := range eb {
		if x.EventID != 0 && !inA[x.EventID] && x.Imp >= 3 && done[x.EventID] == (time.Time{}) {
			onlyB = append(onlyB, x)
		}
	}
	score := func(x wmEntry) float64 { return float64(x.Imp)*10 - time.Since(x.At).Minutes() }
	sortW := func(l []wmEntry) []wmEntry {
		for i := 1; i < len(l); i++ {
			for j := i; j > 0 && score(l[j]) > score(l[j-1]); j-- {
				l[j], l[j-1] = l[j-1], l[j]
			}
		}
		if len(l) > max {
			l = l[:max]
		}
		return l
	}
	return sortW(both), sortW(onlyA), sortW(onlyB)
}

func pairKeyGM(a, b string) string {
	ka, kb := relKey(a), relKey(b)
	if ka > kb {
		ka, kb = kb, ka
	}
	return ka + "|" + kb
}

// gmMarkDiscussed: the pair's scene was about these events: not brought up again by the GameMaster for an hour.
func gmMarkDiscussed(a, b string, l []wmEntry) {
	pk := pairKeyGM(a, b)
	gmDiscussedMu.Lock()
	defer gmDiscussedMu.Unlock()
	m := gmDiscussed[pk]
	if m == nil {
		m = map[int64]time.Time{}
		gmDiscussed[pk] = m
	}
	for id, t := range m {
		if time.Since(t) > time.Hour {
			delete(m, id)
		}
	}
	for _, x := range l {
		if x.EventID != 0 {
			m[x.EventID] = time.Now()
		}
	}
}

func webWorkingMemory(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/memory/working", func(w http.ResponseWriter, r *http.Request) {
		id := resolveWho(r.URL.Query().Get("id"))
		if id == "" {
			fail(w, 400, "id (entity id, NPC key or name) is needed")
			return
		}
		writeJSON(w, map[string]any{"id": id, "name": npcName(id), "working": wmOf(id), "items": provOf(id), "prompt": causalContext(id)})
	})
}
