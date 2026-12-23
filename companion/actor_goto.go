package main

// (2.2.7) POST /api/v1/actors/{id}/goto: send someone somewhere and hear back how it went.
//
// A companion keeps being a companion: their following is paused for the trip (the plugin's detour, with no
// distance or car limit), and given back when it ends, whatever the result. Nobody else's relationship or
// packages change. The result comes as one actor_goto_finished event: arrived, failed (dead, gone, or a
// companion called back) or timeout.

import (
	"fmt"
	"math"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

var (
	gotoSeq  atomic.Int64
	gotoMu   sync.Mutex
	gotoLive = map[string]string{} // ped id -> the goto running for them
)

func init() {
	schema("actor_goto_finished", "goto finished", "(2.2.7) A goto sent through the API ended. Data: gotoId, result (arrived | failed | timeout), reason, vn_id, entity, x, y, z.", false, 10*time.Minute, "{{ text }}",
		sf("gotoId", "string", "the id the goto call returned"), sf("result", "string", "arrived | failed | timeout"), sf("reason", "string", ""),
		sf("vn_id", "string", "their ViceNet ID"), sf("entity", "string", "their ped id"))
}

func apiGoto(h func(string, func(http.ResponseWriter, *http.Request))) {
	h("POST /api/v1/actors/{id}/goto", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			X, Y, Z  float64
			Place    string  `json:"place"`
			Radius   float64 `json:"radius"`
			TimeoutS float64 `json:"timeoutSeconds"`
			Run      bool    `json:"run"`
		}
		if readJSON(r, &in) != nil {
			fail(w, 400, "bad JSON")
			return
		}
		n, found := apiPerson(r.PathValue("id"))
		if !found || n.ID == "" {
			fail(w, 404, "no such actor in the world")
			return
		}
		s := currentWorld()
		p, here := Ped{}, false
		if s != nil {
			p, here = s.ped(n.ID)
		}
		if !here || p.Dead {
			fail(w, 409, n.Name+" isn't in the world right now")
			return
		}
		if in.Place != "" {
			l := &QuestLocation{Place: in.Place}
			if err := resolveQuestLocation(&Quest{GiverKey: n.Key}, "goto", l); err != nil {
				fail(w, 400, err.Error())
				return
			}
			in.X, in.Y, in.Z = l.X, l.Y, l.Z
		}
		if in.X == 0 && in.Y == 0 {
			fail(w, 400, "give x, y, z or a place")
			return
		}
		if in.Radius <= 0 {
			in.Radius = 2.5
		}
		if in.TimeoutS <= 0 {
			in.TimeoutS = 120
		}
		if in.TimeoutS > 1800 {
			in.TimeoutS = 1800
		}
		gid := fmt.Sprintf("goto_%d", gotoSeq.Add(1))
		go runGoto(gid, n, in.X, in.Y, in.Z, in.Radius, time.Duration(in.TimeoutS*float64(time.Second)), in.Run)
		ok(w, map[string]any{"gotoId": gid, "vn_id": n.VNID, "entity": n.ID, "x": in.X, "y": in.Y, "z": in.Z})
	})
}

func runGoto(gid string, n NPC, x, y, z, radius float64, timeout time.Duration, run bool) {
	gotoMu.Lock()
	gotoLive[n.ID] = gid // a newer goto for them replaces this one
	gotoMu.Unlock()
	comp := n.Following || n.Guard
	if comp {
		// following paused for the trip (no distance or car limit), nothing else about them changes
		sendCmd("ACT", "detour", n.ID, noID, fmt.Sprintf("%d,1000,stay", (timeout+10*time.Second).Milliseconds()))
		registerPackage(n.ID, DetourPackage, 40, 0, false, "none", "", "goto")
		withNPC(n.Key, func(x *NPC) { x.DetourUntil = time.Now().Add(timeout + 10*time.Second) })
	}
	cmd := "goto"
	arg := fmt.Sprintf("%.1f,%.1f,%.1f", x, y, z)
	if run {
		arg += ",run"
	}
	sendCmd("ACT", cmd, n.ID, noID, arg)
	docWrite("action", fmt.Sprintf("%s: goto %s (%s)", n.Name, arg, gid))
	result, reason := "timeout", fmt.Sprintf("not there after %.0f s", timeout.Seconds())
	start := time.Now()
	lastSend := start
	for time.Since(start) < timeout {
		time.Sleep(time.Second)
		gotoMu.Lock()
		cur := gotoLive[n.ID]
		gotoMu.Unlock()
		if cur != gid {
			result, reason = "failed", "replaced by a newer goto"
			break
		}
		s := currentWorld()
		if s == nil {
			continue
		}
		p, ok := s.ped(n.ID)
		if !ok {
			result, reason = "failed", "they left the world"
			break
		}
		if p.Dead {
			result, reason = "failed", "they died"
			break
		}
		if comp {
			if m := npcSnapshot(n.Key); m.DetourUntil.IsZero() || !(m.Following || m.Guard) {
				result, reason = "failed", "called back"
				break
			}
		}
		if math.Hypot(p.X-x, p.Y-y) <= radius && math.Abs(p.Z-z) < 4 {
			result, reason = "arrived", ""
			break
		}
		if time.Since(lastSend) > 15*time.Second && (p.Mv == "" || p.Mv == "still") {
			sendCmd("ACT", cmd, n.ID, noID, arg) // stopped short (bumped, a door): told again
			lastSend = time.Now()
		}
	}
	gotoMu.Lock()
	if gotoLive[n.ID] == gid {
		delete(gotoLive, n.ID)
	}
	gotoMu.Unlock()
	if comp && reason != "called back" && reason != "replaced by a newer goto" {
		endDetour(n.Key, n.ID, "goto "+result)
	}
	text := fmt.Sprintf("%s's goto: %s", n.Name, result)
	if reason != "" {
		text += " (" + reason + ")"
	}
	emitEvent("actor_goto_finished", map[string]any{"gotoId": gid, "result": result, "reason": reason, "vn_id": n.VNID, "entity": n.ID, "x": x, "y": y, "z": z}, n.ID, "", EmitOpts{Text: text, Importance: 2, TTL: 10 * time.Minute})
	docWrite("action", text)
}
