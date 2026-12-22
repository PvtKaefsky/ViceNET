package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func Test_COMP_14_KnownModConnectsOnAnyPath(t *testing.T) {
	modMu.Lock()
	oldMods, oldKnown := mods, knownMods
	mods, knownMods = map[string]*ModInfo{}, map[string]*ModInfo{"pandamart": {Name: "PandaMart"}}
	modMu.Unlock()
	t.Cleanup(func() {
		modMu.Lock()
		mods, knownMods = oldMods, oldKnown
		modMu.Unlock()
	})
	h := forkWebGuard(http.NotFoundHandler())
	call := func(method, host, path string) bool {
		r := httptest.NewRequest(method, path, nil)
		r.Host = host
		r.Header.Set("Origin", "http://evil.example")
		r.Header.Set("X-ViceNet-Mod", "PandaMart")
		h.ServeHTTP(httptest.NewRecorder(), r)
		modMu.Lock()
		defer modMu.Unlock()
		return mods["pandamart"] != nil
	}
	local := fmt.Sprintf("localhost:%d", portInUse.Load())
	if call("GET", "evil.example", "/api/v1/mods") || call("POST", local, "/api/v1/mods") || call("GET", local, "/api/npcs") {
		t.Error("connected by a refused call or one outside the API")
	}
	if !call("GET", local, "/api/v1/devbridge/any") {
		t.Error("a known mod that calls another route of the API is not connected")
	}
}
