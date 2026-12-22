package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func Test_COMP_14_KnownModConnectsByHeaderAlone(t *testing.T) {
	modMu.Lock()
	oldMods, oldKnown := mods, knownMods
	mods = map[string]*ModInfo{}
	knownMods = map[string]*ModInfo{"pandamart": {Name: "PandaMart"}}
	modMu.Unlock()
	t.Cleanup(func() {
		modMu.Lock()
		mods, knownMods = oldMods, oldKnown
		modMu.Unlock()
	})
	mux := http.NewServeMux()
	apiV1(mux)
	call := func(mod string) {
		r := httptest.NewRequest("GET", "/api/v1/mods", nil)
		r.Header.Set("X-ViceNet-Mod", mod)
		mux.ServeHTTP(httptest.NewRecorder(), r)
	}
	connected := func() map[string]bool {
		got := map[string]bool{}
		for _, v := range apiModsList() {
			got[v.Key] = v.Connected
		}
		return got
	}
	if connected()["pandamart"] {
		t.Fatal("a mod from an earlier session is connected before it called")
	}
	call("PandaMart")
	call("Stranger")
	got := connected()
	if !got["pandamart"] {
		t.Error("a known mod that sent only its header is not connected")
	}
	if _, listed := got["stranger"]; listed {
		t.Error("a header with an unknown name listed a new mod")
	}
}
