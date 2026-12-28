package main

// (2.3.6) Everyone knows the full names of the people on their World list (the dashboard's NPC profile, World
// tab: the people they're bonded to, the people they know, the contacts thought up for them, and the people in
// power they know: their workplace's owner and manager among them). Those names are never masked as "that
// woman" in their prompt or in what they say, whether the person is a full character yet or only a World
// Registry record: Travis Martin, who manages The Baker's Rack, says "Shanelle Pierre-Louis", not "that woman
// Pierre-Louis".

import (
	"strings"
	"sync"
	"time"
)

type worldNames struct {
	at    time.Time
	names []string
}

var (
	worldNamesMu sync.Mutex
	worldNamesBy = map[string]worldNames{}
)

// toldNames (2.3.8): names their own prompt gives them as facts ("You know who owns it: Kelsey Harris", "The owner
// is Hayes Greene"): known to them too, for 15 minutes after it was last given.
var toldNames = map[string]map[string]time.Time{}

func toldName(key, name string) {
	name = strings.TrimSpace(name)
	if key == "" || name == "" || !strings.Contains(name, " ") || strings.EqualFold(name, playerName()) {
		return
	}
	worldNamesMu.Lock()
	if toldNames[key] == nil {
		toldNames[key] = map[string]time.Time{}
	}
	toldNames[key][name] = time.Now()
	worldNamesMu.Unlock()
}

func withTold(key string, names []string) []string {
	worldNamesMu.Lock()
	defer worldNamesMu.Unlock()
	out := append([]string(nil), names...)
	for k, at := range toldNames[key] {
		if time.Since(at) < 15*time.Minute {
			out = append(out, k)
		} else {
			delete(toldNames[key], k)
		}
	}
	return out
}

// worldListNames: the full names on this person's World list (cached for 20 s), and the names their prompt gave
// them as facts. compute=false: only what's cached (for callers that may hold other locks).
func worldListNames(id string, compute bool) []string {
	n := npcSnapshot(id)
	if n.Key == "" {
		return nil
	}
	worldNamesMu.Lock()
	c, ok := worldNamesBy[n.Key]
	worldNamesMu.Unlock()
	if ok && time.Since(c.at) < 20*time.Second || !compute {
		return withTold(n.Key, c.names)
	}
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || s == "someone" || seen[strings.ToLower(s)] {
			return
		}
		seen[strings.ToLower(s)] = true
		out = append(out, s)
	}
	for _, b := range bondsOf(n.Key) {
		other := b.B
		if b.B == n.Key {
			other = b.A
		}
		if o, ok := personaByKey(other); ok {
			add(o.Name)
		}
	}
	for _, r := range relationsOf(n.Key, 0.2) {
		if w, _ := r["with"].(string); w != "" && w != "player" {
			if o, ok := personaByKey(w); ok {
				add(o.Name)
			}
		}
	}
	for _, g := range gcFor(n.Key) {
		add(strings.TrimSpace(g.First + " " + g.Last))
	}
	if C().WorldRegistry {
		for _, v := range vipContactsOf(n) {
			add(v.Name)
		}
	}
	worldNamesMu.Lock()
	worldNamesBy[n.Key] = worldNames{time.Now(), out}
	worldNamesMu.Unlock()
	return withTold(n.Key, out)
}

// onWorldList: name (a full name, or the first name of one) is someone on the speaker's World list.
func onWorldList(names []string, name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	for _, k := range names {
		if strings.EqualFold(k, name) {
			return true
		}
	}
	return false
}

// worldListFirsts: the first names of the people on the list.
func worldListFirsts(names []string) map[string]bool {
	out := map[string]bool{}
	for _, k := range names {
		if f := strings.Fields(k); len(f) > 0 {
			out[f[0]] = true
		}
	}
	return out
}
