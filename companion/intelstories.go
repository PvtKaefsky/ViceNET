package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// (2.1.31) The IntelEngine page's story list: every story the Director (or "Start a story now") set going, with
// who, why, what to expect, how they're coming and where they are now. Visits show their live state (on the way,
// driving, walking, arrived, failed) and distance; from the page you can bring them closer (out of sight), have
// them say their line now, or call it off.

type StoryRec struct {
	ID      int       `json:"id"`
	Kind    string    `json:"kind"`
	Who     string    `json:"who"`
	WhoKey  string    `json:"-"`
	Target  string    `json:"target"`
	Reason  string    `json:"reason"`
	Expect  string    `json:"expect"`
	Hostile bool      `json:"hostile"`
	Started time.Time `json:"started"`
	// (2.2.67) its own ID (BV-1227-1044-K7Q2), the same in the log, on its missions and after a restart; and a business
	// visit as it was at the end
	UID   string         `json:"uid"`
	Final map[string]any `json:"final,omitempty"`
}

var (
	storyMu  sync.Mutex
	storyLog []*StoryRec
	storySeq int

	storyChain string // the save chain they were read for
	storyDirty atomic.Bool
)

var storyKindLabel = map[string]string{
	"friend_visit": "A friend comes to see you", "companion_visit": "A friend comes to see a companion", "grudge": "Grudge",
	"ambush": "Ambush (nemesis)", "police_hit": "Police hit", "companion_hit": "Hit on a companion", "visit": "Visit",
}

// storyStart: records a story and puts a full Director note in the log.
func storyStart(kind, who, whoKey, target, reason, expect string, hostile bool) {
	storyMu.Lock()
	storyLoadLocked()
	storySeq++
	now := time.Now()
	uid := storyUID(kind, storySeq, now)
	storyLog = append(storyLog, &StoryRec{ID: storySeq, Kind: kind, Who: who, WhoKey: whoKey, Target: target, Reason: reason, Expect: expect, Hostile: hostile, Started: now, UID: uid})
	if len(storyLog) > storyKeep {
		storyLog = storyLog[len(storyLog)-storyKeep:]
	}
	storyMu.Unlock()
	storyDirty.Store(true)
	verb := " is coming to see "
	if hostile {
		verb = " is coming after "
	}
	tn := target
	if tn == playerName() {
		tn = "you"
	}
	note := uid + ": " + who + verb + tn
	if reason != "" {
		note += ": " + reason
	}
	if expect != "" {
		note += " (expect: " + expect + ")"
	}
	inDirNote(note)
}

func storyView(r *StoryRec, s *Snapshot) map[string]any {
	m := map[string]any{"id": r.ID, "uid": r.UID, "kind": r.Kind, "label": firstNonEmpty(storyKindLabel[r.Kind], r.Kind), "who": r.Who, "target": r.Target,
		"reason": r.Reason, "expect": r.Expect, "hostile": r.Hostile, "started": r.Started, "age": humanAgo(r.Started)}
	state, live := "started", false
	if v := visitOf(r.WhoKey); v != nil && v.Started.After(r.Started.Add(-time.Minute)) {
		visitMu.Lock()
		state, live = v.State, v.State != "arrived" && v.State != "failed"
		m["by"] = v.By
		m["crew"] = v.Crew
		m["greeted"] = v.greeted
		ent := v.Ent
		visitMu.Unlock()
		if state == "" {
			state = "setting off"
		}
		if s != nil && ent != "" {
			if p, ok := s.ped(ent); ok {
				m["distance_m"] = math.Round(s.distToPlayer(p))
				m["in_car"] = p.Veh
				if p.Follower || p.Guard {
					m["companion"] = true
				}
			} else if e, ok := entityInfo(ent); ok && e.Exists {
				m["distance_m"] = math.Round(math.Hypot(e.X-s.Player.X, e.Y-s.Player.Y))
				m["in_car"] = e.Veh
			}
		}
		m["visit"] = true
	}
	if ev := storyBizOf(r.ID); ev != nil { // (2.2.41) a business visit: its real stage, outcomes and timeline
		bv := bizView(ev, s)
		m["business"] = bv
		state = fmt.Sprint(bv["stage"])
		live = ev.Result == nil || ev.Result.Load() == 0 || !(ev.Life != nil && ev.Life.has("Resolved"))
		m["result"] = bizResultWords(ev.decided(), ev.Outcomes, !live || (ev.Life != nil && ev.Life.has("Over")))
		if ev.Life != nil && ev.Life.has("Over") {
			live = false
		}
	} else if r.Final != nil { // (2.2.67) from an earlier session, as it ended
		m["business"], m["earlier"] = r.Final, true
		state = "from an earlier session"
		var ol []bizOutcome
		if b, err := json.Marshal(r.Final["outcomes"]); err == nil {
			_ = json.Unmarshal(b, &ol)
		}
		sel, _ := r.Final["selected_outcome"].(string)
		m["result"] = bizResultWords(sel, ol, true)
	}
	if m["result"] == nil {
		m["result"] = map[string]string{"arrived": "They got to " + map[bool]string{true: "you", false: r.Target}[r.Target == playerName()] + ".", "failed": "It didn't happen."}[state]
	}
	m["state"] = state
	m["live"] = live
	return m
}

// bizResultWords (2.2.67): how a visit went, in a sentence.
func bizResultWords(sel string, outs []bizOutcome, over bool) string {
	for _, o := range outs {
		if o.ID != sel || sel == "" {
			continue
		}
		w := map[string]string{"accept": "You agreed", "refuse": "You refused"}[sel]
		return w + ": " + strings.TrimSuffix(o.Description, ".") + "."
	}
	if over {
		return "They left without an answer."
	}
	return "Waiting for your answer."
}

func storyByID(id int) *StoryRec {
	storyMu.Lock()
	defer storyMu.Unlock()
	for _, r := range storyLog {
		if r.ID == id {
			return r
		}
	}
	return nil
}

func webIntelStories(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/fw/intel/stories", func(w http.ResponseWriter, r *http.Request) {
		s := currentWorld()
		storyMu.Lock()
		storyLoadLocked()
		list := append([]*StoryRec(nil), storyLog...)
		storyMu.Unlock()
		out := []map[string]any{}
		for i := len(list) - 1; i >= 0; i-- {
			out = append(out, storyView(list[i], s))
		}
		inMu.Lock()
		logc := append([]string{}, inLog...) // (2.1.63) [] not null when nothing's logged yet: the page broke on it
		next := ""
		if !inNextDir.IsZero() {
			next = time.Until(inNextDir).Round(time.Second).String()
		}
		inMu.Unlock()
		ok(w, map[string]any{"stories": out, "log": logc, "director_next": next, "nemeses": nemStatus(), "nemesis_counts": nemCounts()})
	})
	mux.HandleFunc("POST /api/fw/nemeses/remove", func(w http.ResponseWriter, r *http.Request) { // (2.2.65)
		var in struct {
			Mode string   `json:"mode"` // keys | dead | all
			Keys []string `json:"keys"`
			Keep bool     `json:"keep_enemies"`
		}
		_ = readBody(r, &in)
		if in.Mode != "keys" && in.Mode != "dead" && in.Mode != "all" {
			fail(w, 400, "mode: keys, dead or all")
			return
		}
		ok(w, map[string]any{"removed": nemRemove(in.Mode, in.Keys, !in.Keep), "counts": nemCounts()})
	})
	webStoryFollowUp(mux)
	// what=cancel|bring|say
	mux.HandleFunc("POST /api/fw/intel/stories/{id}/{what}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.Atoi(r.PathValue("id"))
		rec := storyByID(id)
		if rec == nil {
			fail(w, 404, "no such story")
			return
		}
		v := visitOf(rec.WhoKey)
		if v == nil {
			fail(w, 400, "this story isn't a visit: nothing to control")
			return
		}
		visitMu.Lock()
		running := v.State != "arrived" && v.State != "failed"
		switch r.PathValue("what") {
		case "cancel":
			v.cancel = running
		case "bring":
			v.bring = running
		case "say":
			if v.Ent != "" {
				v.say = running
				if !running {
					go arrivalLine(v)
				}
			}
		default:
			visitMu.Unlock()
			fail(w, 400, "unknown control")
			return
		}
		visitMu.Unlock()
		if r.PathValue("what") == "cancel" && !running {
			fail(w, 400, "it's already over ("+v.State+")")
			return
		}
		ok(w, map[string]any{"done": r.PathValue("what"), "who": rec.Who})
	})
}

var _ = json.Marshal
var _ = fmt.Sprint
