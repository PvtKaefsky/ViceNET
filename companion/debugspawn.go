package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// (2.1.33) The dashboard's Debug page: the game connection at a glance, spawn any ped model (it goes through
// ViceNet's normal new-NPC creation: record, name, bio, look, voice) or any vehicle in front of you, and the list
// of what you spawned this session, to talk to, open or remove.
// (2.1.34) 2.1.33's spawner was never registered (the dashboard got a 404, so the list stayed empty).

type debugSpawned struct {
	ID    string    `json:"id"`
	Kind  string    `json:"kind"` // ped, vehicle
	Model string    `json:"model"`
	Key   string    `json:"key"` // NPC key (peds)
	Name  string    `json:"name"`
	At    time.Time `json:"at"`
	Gone  bool      `json:"gone"`
}

var (
	debugMu     sync.Mutex
	debugSpawns []*debugSpawned
)

// inFront: a point d m in front of you (away from the camera), shifted side m to the right, and the heading that
// faces back at you.
func inFront(s *Snapshot, d, side float64) (float64, float64, float64, float64) {
	fx, fy := -math.Sin(s.Player.H*math.Pi/180), math.Cos(s.Player.H*math.Pi/180)
	if cx, cy := s.Cam.X-s.Player.X, s.Cam.Y-s.Player.Y; s.Cam.X != 0 && math.Hypot(cx, cy) > 0.5 {
		l := math.Hypot(cx, cy)
		fx, fy = -cx/l, -cy/l
	}
	x := s.Player.X + fx*d + fy*side
	y := s.Player.Y + fy*d - fx*side
	face := math.Atan2(fx, -fy) * 180 / math.Pi
	return x, y, s.Player.Z + 0.3, face
}

func webDebugSpawn(mux *http.ServeMux) {
	// (2.1.51) Settings > Persistent NPCs: new names now (the AI), or names typed in
	mux.HandleFunc("POST /api/fw/names/generate", func(w http.ResponseWriter, r *http.Request) {
		before, bl := nameCounts()
		if err := genNames(C().NameGenCount); err != nil {
			fail(w, 500, err.Error())
			return
		}
		after, al := nameCounts()
		writeJSON(w, map[string]any{"msg": fmt.Sprintf("%d new first names and %d new last names", after-before, al-bl)})
	})
	mux.HandleFunc("POST /api/fw/names/add", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Names string }
		_ = json.NewDecoder(r.Body).Decode(&req)
		n := addTypedNames(req.Names)
		writeJSON(w, map[string]any{"msg": fmt.Sprintf("%d names added", n)})
	})
	// (2.1.37) Settings > Notices: a test notice in the chosen style
	mux.HandleFunc("POST /api/fw/notice/test", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Which string }
		_ = json.NewDecoder(r.Body).Decode(&req)
		if !isConnected() {
			fail(w, 409, "the game isn't connected")
			return
		}
		switch req.Which {
		case "notice_action":
			noticeAction("Test: Dex Moore is following you")
		case "notice_picture":
			key := ""
			if s := currentWorld(); s != nil {
				for _, p := range s.Peds {
					if p.Follower || p.Guard {
						key = npcSnapshot(p.ID).Key
						break
					}
				}
			}
			noticePicture(key, firstNonEmpty(npcName(key), "ViceNet"), "Test: a message about someone, with their picture")
		default:
			noticeInfo("info", "ViceNet", "Test: info and help, no picture")
		}
		ok(w, map[string]any{"sent": req.Which})
	})
	mux.HandleFunc("GET /api/fw/debug/pedmodels", func(w http.ResponseWriter, r *http.Request) {
		loadModelNames()
		modelMu.Lock()
		out := make([]map[string]string, 0, len(modelNames))
		for _, m := range modelNames {
			out = append(out, map[string]string{"name": m.Name, "cat": firstNonEmpty(m.Category, "Other")})
		}
		modelMu.Unlock()
		ok(w, out)
	})
	mux.HandleFunc("GET /api/fw/debug/vehmodels", func(w http.ResponseWriter, r *http.Request) {
		loadRuntimeData()
		out := []map[string]string{}
		for k, v := range rtVehicles {
			out = append(out, map[string]string{"key": k, "name": v.Name, "label": v.Label, "make": v.Make, "class": firstNonEmpty(v.Class, "Other")})
		}
		sort.Slice(out, func(i, j int) bool { return out[i]["name"] < out[j]["name"] })
		ok(w, out)
	})
	mux.HandleFunc("GET /api/fw/debug/status", func(w http.ResponseWriter, r *http.Request) {
		st := map[string]any{"version": version, "state": gameState(), "connected": isConnected()}
		if s := currentWorld(); s != nil {
			humans, comps := 0, 0
			for _, p := range s.Peds {
				if p.Human && !p.Dead {
					humans++
					if p.Follower || p.Guard {
						comps++
					}
				}
			}
			st["snapshot_age_s"] = math.Round(time.Since(s.At).Seconds()*10) / 10
			st["player"] = map[string]any{"name": playerName(), "x": math.Round(s.Player.X), "y": math.Round(s.Player.Y), "z": math.Round(s.Player.Z),
				"heading": math.Round(s.Player.H), "in_vehicle": s.Player.Veh, "interior": s.Player.Interior, "hp": s.Player.HP, "male": s.Player.Male}
			st["peds"], st["humans"], st["companions"] = len(s.Peds), humans, comps
			st["clock"] = fmt.Sprintf("%02d:%02d", s.Clock.H, s.Clock.M)
			st["place"] = destName(s.Player.X, s.Player.Y)
		}
		debugMu.Lock()
		list := []debugSpawned{}
		for i := len(debugSpawns) - 1; i >= 0; i-- {
			d := *debugSpawns[i]
			if d.Kind == "ped" {
				if n := npcSnapshot(d.ID); n.Name != "" {
					d.Name = n.Name
				}
			}
			list = append(list, d)
		}
		debugMu.Unlock()
		if s := currentWorld(); s != nil {
			for i := range list {
				if list[i].Kind == "ped" && !list[i].Gone {
					if p, ok := s.ped(list[i].ID); ok {
						if p.Dead {
							list[i].Name += " (dead)"
						}
					}
				}
			}
		}
		st["spawned"] = list
		ok(w, st)
	})
	mux.HandleFunc("POST /api/fw/debug/spawn", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model    string  `json:"model"`
			Distance float64 `json:"distance"`
			Count    int     `json:"count"`
			Keep     bool    `json:"keep"`
			Greet    bool    `json:"greet"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		name := strings.ToLower(strings.TrimSpace(req.Model))
		if name == "" {
			fail(w, 400, "pick a model")
			return
		}
		s := currentWorld()
		if s == nil || !isConnected() {
			fail(w, 409, "the game isn't connected")
			return
		}
		if req.Distance <= 0 || req.Distance > 30 {
			req.Distance = 4
		}
		if req.Count <= 0 {
			req.Count = 1
		}
		if req.Count > 5 {
			req.Count = 5
		}
		mk := modelKeyOf(name)
		var ids, errs []string
		for i := 0; i < req.Count; i++ {
			x, y, z, face := inFront(s, req.Distance, (float64(i)-float64(req.Count-1)/2)*1.5)
			id, err := spawnPedAt(mk, x, y, z, face)
			if err != nil {
				errs = append(errs, err.Error())
				continue
			}
			ids = append(ids, id)
			if req.Keep {
				keepAlive(id)
			}
		}
		if len(ids) == 0 {
			fail(w, 400, "couldn't spawn "+name+": "+strings.Join(errs, "; ")+" (not every name in the list is a model this build can spawn)")
			return
		}
		docWrite("debug", fmt.Sprintf("spawned %d × %s in front of you (%v)", len(ids), name, ids))
		publish("system", "Debug", fmt.Sprintf("Spawned %d × %s", len(ids), name), nil)
		var people []map[string]string
		for _, id := range ids {
			waitSeen(id, 3*time.Second)
			getNPC(id) // ViceNet's new-NPC creation, as for anyone it meets
			n := npcSnapshot(id)
			people = append(people, map[string]string{"id": id, "name": n.Name, "key": n.Key})
			debugMu.Lock()
			debugSpawns = append(debugSpawns, &debugSpawned{ID: id, Kind: "ped", Model: name, Key: n.Key, Name: n.Name, At: time.Now()})
			debugMu.Unlock()
			if req.Greet {
				go debugGreet(id)
			}
		}
		ok(w, map[string]any{"spawned": people, "model": name, "key": mk, "failed": errs})
	})
	mux.HandleFunc("POST /api/fw/debug/spawnveh", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Key      string  `json:"key"`
			Distance float64 `json:"distance"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		s := currentWorld()
		if s == nil || !isConnected() {
			fail(w, 409, "the game isn't connected")
			return
		}
		if req.Key == "" {
			fail(w, 400, "pick a vehicle")
			return
		}
		if req.Distance <= 0 || req.Distance > 40 {
			req.Distance = 7
		}
		x, y, z, _ := inFront(s, req.Distance, 0)
		id, err := spawnVehAt(normKey(req.Key), x, y, z+0.3, s.Player.H+90)
		if err != nil {
			fail(w, 400, "couldn't spawn it: "+err.Error())
			return
		}
		nm := rtVehicles[normKey(req.Key)].Name
		debugMu.Lock()
		debugSpawns = append(debugSpawns, &debugSpawned{ID: id, Kind: "vehicle", Model: nm, Name: firstNonEmpty(rtVehicles[normKey(req.Key)].Label, nm), At: time.Now()})
		debugMu.Unlock()
		publish("system", "Debug", "Spawned a "+firstNonEmpty(nm, req.Key), nil)
		ok(w, map[string]any{"id": id, "name": nm})
	})
	// what: talk (they say something to you) | despawn (removed from the game) | despawn_all
	mux.HandleFunc("POST /api/fw/debug/spawned/{what}", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID string `json:"id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		what := r.PathValue("what")
		debugMu.Lock()
		var targets []*debugSpawned
		for _, d := range debugSpawns {
			if !d.Gone && (what == "despawn_all" || d.ID == req.ID) {
				targets = append(targets, d)
			}
		}
		debugMu.Unlock()
		if len(targets) == 0 {
			fail(w, 404, "nothing like that spawned (or it's already gone)")
			return
		}
		n := 0
		for _, d := range targets {
			switch what {
			case "talk":
				if d.Kind == "ped" {
					go debugGreet(d.ID)
					n++
				}
			case "despawn", "despawn_all":
				if d.Kind == "ped" {
					sendCmd("ACT", "despawn", d.ID, noID, "")
				} else {
					sendCmd("ACT", "release", d.ID, noID, "") // a car: left to the game, which clears it away
				}
				debugMu.Lock()
				d.Gone = true
				debugMu.Unlock()
				n++
			default:
				fail(w, 400, "unknown")
				return
			}
		}
		ok(w, map[string]any{"done": what, "count": n})
	})
}

func debugGreet(id string) {
	time.Sleep(1500 * time.Millisecond)
	trig := "(You just noticed " + playerName() + " right in front of you. Say something to them, whatever you'd say.)"
	requestSpeak(P1Directed, "debug-spawn", trig, 0, func(t *SpeechTurn) { npcRespondT(id, "player", trig, 1, t) })
}
