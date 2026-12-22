package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func apiDelete(name string) int {
	mux := http.NewServeMux()
	apiV1(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("DELETE", "/api/v1/actions/"+name, nil))
	return rec.Code
}

func Test_DASH_53_only_actions_registered_through_the_api_are_deleted(t *testing.T) {
	p := pluginByID("syndicate")
	pluginActions(p, true)
	t.Cleanup(func() { pluginActions(p, false) })
	if code := apiDelete("JoinSyndicate"); code != 404 || actionByName("JoinSyndicate") == nil {
		t.Errorf("DASH-53: deleting JoinSyndicate answers HTTP %d", code)
	}
	if code := engPost(t, "/api/v1/actions", map[string]any{"name": "ApiPageAct", "description": "test", "mod": "A Mod"}); code != 200 {
		t.Fatalf("DASH-53: registering an action answers HTTP %d", code)
	}
	if code := apiDelete("ApiPageAct"); code != 200 || actionByName("ApiPageAct") != nil {
		t.Errorf("DASH-53: deleting a mod's action answers HTTP %d", code)
	}
}

func Test_DASH_52_the_api_page_states_what_the_program_does(t *testing.T) {
	b, err := os.ReadFile("web/API.md")
	if err != nil {
		t.Fatal(err)
	}
	page := strings.Join(strings.Fields(string(b)), " ")
	for _, want := range []string{
		"close friend, confidant (with the player only), enemy",
		"States: pending, scheduled, traveling, waiting, met, expired, cancelled",
		"newest first; the last 4,000 are kept",
		"unless they're within 120 m, or within 250 m and in a car or while the player is indoors: then they come as they are",
		"the sender is `sender_name`, or the `X-ViceNet-Mod` header, or `api` without either",
		"`DELETE /actions/{name}` (only an action a mod registered through the API; 404 for any other)",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("DASH-52: web/API.md does not say %q", want)
		}
	}
	if maxCallsKept != 4000 {
		t.Errorf("DASH-52: %d AI calls are kept", maxCallsKept)
	}
	near := Relation{A: "a", B: "player", Familiarity: 1000, Affinity: 100}
	if got := relationLevel(near); got != "confidant" {
		t.Errorf("DASH-52: the level with the player is %q", got)
	}
	near.B = "b"
	if got := relationLevel(near); got != "close friend" {
		t.Errorf("DASH-52: the level between two others is %q", got)
	}
	r := httptest.NewRequest("POST", "/api/v1/events/mod", nil)
	r.Header.Set("X-ViceNet-Mod", "Header Mod")
	body, header := modName(r, "Body Mod"), modName(r, "")
	r.Header.Del("X-ViceNet-Mod")
	if none := modName(r, ""); body != "Body Mod" || header != "Header Mod" || none != "api" {
		t.Errorf("DASH-52: the senders are %q, %q and %q", body, header, none)
	}
}
