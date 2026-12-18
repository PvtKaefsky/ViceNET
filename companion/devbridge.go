package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// (2.1.51) VISE DevBridge (VISE 0.8.0): a debug API the game offers on this computer only (127.0.0.1), when it's
// switched on in vise.ini ([dev_bridge] enabled = true). ViceNet uses it to check its own work in the game:
//   - at start: whether it's there (the session log says so, and how to switch it on);
//   - a picture of the game a moment after an AimAt starts, and once when ViceNet's phone app is first shown,
//     saved next to the session's logs (session-...-aimat-N.png, session-...-phone.png), so what happened on
//     screen can be seen afterwards.
// Off in Settings (Debug), or not switched on in vise.ini: nothing is asked.

var (
	dbMu      sync.Mutex
	dbUp      bool
	dbChecked time.Time
	dbShots   int
	dbPhoneOK bool
)

func devBridgeBase() string {
	u := strings.TrimRight(strings.TrimSpace(C().DevBridgeURL), "/")
	if u == "" {
		u = "http://127.0.0.1:19660"
	}
	return u
}

func devBridgeReq(method, path string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequest(method, devBridgeBase()+path, body)
	if err != nil {
		return nil, err
	}
	if t := strings.TrimSpace(C().DevBridgeToken); t != "" {
		req.Header.Set("Authorization", "Bearer "+t)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	cl := &http.Client{Timeout: 4 * time.Second}
	return cl.Do(req)
}

// devBridgeCheck: whether the bridge answers (checked at most once a minute).
func devBridgeCheck() bool {
	if !C().DevBridge {
		return false
	}
	dbMu.Lock()
	if time.Since(dbChecked) < time.Minute {
		up := dbUp
		dbMu.Unlock()
		return up
	}
	dbChecked = time.Now()
	was := dbUp
	dbMu.Unlock()
	up := false
	info := ""
	if r, err := devBridgeReq("GET", "/v1/health", nil); err == nil {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
		r.Body.Close()
		up = r.StatusCode == 200
		info = strings.TrimSpace(string(b))
	}
	dbMu.Lock()
	dbUp = up
	dbMu.Unlock()
	if up != was {
		if up {
			docWrite("devbridge", "VISE DevBridge is on: ViceNet can check its work in the game ("+truncate(info, 160)+")")
		} else {
			docWrite("devbridge", "VISE DevBridge isn't answering (to switch it on: [dev_bridge] enabled = true in vise.ini, next to vise_core.dll)")
		}
	}
	return up
}

// devBridgeShot: a picture of the game, saved next to the session's logs as session-...-<name>.png.
func devBridgeShot(name string) {
	if !devBridgeCheck() {
		return
	}
	r, err := devBridgeReq("GET", "/v1/screenshot?max_width=1600&format=png", nil)
	if err != nil {
		return
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		docWrite("devbridge", fmt.Sprintf("no picture for %s (DevBridge said %d: the overlay must be on)", name, r.StatusCode))
		return
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 20<<20))
	if err != nil || len(b) < 100 {
		return
	}
	p := filepath.Join(docDir, docSession+"-"+name+".png")
	if os.WriteFile(p, b, 0o644) == nil {
		docWrite("devbridge", "picture saved: "+filepath.Base(p))
	}
}

// devBridgeEval: a Luau chunk run on the game's script thread; its answer as text (for the log).
func devBridgeEval(code string) string {
	if !devBridgeCheck() {
		return ""
	}
	body, _ := json.Marshal(map[string]any{"code": code, "timeout_ms": 2000})
	r, err := devBridgeReq("POST", "/v1/eval", strings.NewReader(string(body)))
	if err != nil {
		return ""
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 8192))
	return strings.TrimSpace(string(b))
}

// devBridgeAimCheck: 1.5 s into an AimAt, a picture (at most 6 a session), and the player's own state.
func devBridgeAimCheck(who, target string) {
	dbMu.Lock()
	if dbShots >= 6 {
		dbMu.Unlock()
		return
	}
	dbShots++
	n := dbShots
	dbMu.Unlock()
	time.Sleep(1500 * time.Millisecond)
	docWrite("devbridge", fmt.Sprintf("AimAt check %d: %s aiming at %s", n, who, target))
	devBridgeShot(fmt.Sprintf("aimat-%d", n))
	if a := devBridgeEval(`local me = vise.native.call("PLAYER::PLAYER_PED_ID", "->h"); return { shooting_near = vise.native.call("PED::IS_PED_SHOOTING", "h->b", me) }`); a != "" {
		docWrite("devbridge", "AimAt check "+fmt.Sprint(n)+": "+truncate(a, 300))
	}
}

// devBridgePhoneCheck: once a session, a picture with ViceNet's phone app up (where it sits on the glass).
func devBridgePhoneCheck() {
	dbMu.Lock()
	if dbPhoneOK {
		dbMu.Unlock()
		return
	}
	dbPhoneOK = true
	dbMu.Unlock()
	time.Sleep(1200 * time.Millisecond)
	devBridgeShot("phone")
}

func runDevBridge() {
	time.Sleep(20 * time.Second)
	for {
		devBridgeCheck()
		time.Sleep(time.Minute)
	}
}
