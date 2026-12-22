package main

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const pcJason, pcLucia = 0x072B3FF4, 0xD058819F

func playAs(pc int64) {
	s := snap()
	s.Player.PC = pc
	setWorld(s)
}

func bioCall(t *testing.T, mux http.Handler, method, path, body string) string {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
	}
	var out struct {
		Name string            `json:"name"`
		Bio  map[string]string `json:"bio"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out.Name + ": " + out.Bio["appearance"]
}

func Test_TALK_15_LeadsNameFollowsTheGame(t *testing.T) {
	old := currentWorld()
	t.Cleanup(func() { setWorld(old) })
	for _, c := range []struct {
		stored        string
		pc            int64
		name, partner string
	}{
		{"Lucia", pcJason, "Jason", "Lucia"}, {"Lucia", pcLucia, "Lucia", "Jason"}, {"Jason", pcLucia, "Lucia", "Jason"}, {"Jason", pcJason, "Jason", "Lucia"},
		{"Лючия", pcJason, "Jason", "Lucia"}, {"лусия", pcLucia, "Lucia", "Jason"}, {"Джейсон", pcLucia, "Lucia", "Jason"}, {"Люся", pcJason, "Люся", ""},
		{"lucia ", pcJason, "Jason", "Lucia"}, {"", pcJason, "Jason", "Lucia"}, {"Diana", pcJason, "Diana", ""}, {"Diana", pcLucia, "Diana", ""},
		{"Lucia", 0, "Lucia", "Jason"}, {"", 0, "the player", ""},
	} {
		withPlayerName(t, c.stored)
		playAs(c.pc)
		if name, partner := playerName(), partnerName(); name != c.name || partner != c.partner {
			t.Errorf("stored %q, character %X: %q with %q, want %q with %q", c.stored, c.pc, name, partner, c.name, c.partner)
		}
	}
}

func Test_TALK_19_EachLeadHasABiography(t *testing.T) {
	old, world := C(), currentWorld()
	t.Cleanup(func() { updateConfig(func(c *Config) { *c = old }); setWorld(world) })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		playAs(pcLucia)
		w.Write([]byte(`{"choices":[{"message":{"content":"{\"appearance\": \"tall\"}"}}]}`))
	}))
	t.Cleanup(srv.Close)
	updateConfig(func(c *Config) {
		c.PlayerName, c.PlayerBio, c.PlayerBios = "", nil, map[string]map[string]string{}
		c.Roles["CharacterProfileGeneration"] = Role{Provider: "lmstudio", Models: []ModelParam{{"local-model", 0}}}
		for i := range c.Providers {
			if c.Providers[i].ID == "lmstudio" {
				c.Providers[i].BaseURL = srv.URL + "/v1"
			}
		}
	})
	mux := http.NewServeMux()
	playerBioAPI(mux)
	sees := func(when string, pc int64, want, npc string) {
		t.Helper()
		playAs(pc)
		if got := bioCall(t, mux, "GET", "/api/player/bio", ""); got != want {
			t.Errorf("%s the page shows %q, want %q", when, got, want)
		}
		if got := playerBioFor(""); got != npc {
			t.Errorf("%s people read %q, want %q", when, got, npc)
		}
	}
	playAs(pcLucia)
	bioCall(t, mux, "POST", "/api/player/bio", `{"bio":{"appearance":"scar"}}`)
	sees("before Jason has one,", pcJason, "Jason: ", "")
	bioCall(t, mux, "POST", "/api/player/bio/generate", `{}`)
	sees("after both,", pcLucia, "Lucia: scar", "What they look like: scar")
	sees("after both,", pcJason, "Jason: tall", "What they look like: tall")
	bioCall(t, mux, "POST", "/api/player/bio", `{"of":"Lucia","bio":{"appearance":"long scar"}}`)
	bioCall(t, mux, "POST", "/api/player/bio", `{"name":"Diana","bio":{"appearance":"red hair"}}`)
	sees("under an own name,", pcJason, "Diana: red hair", "What they look like: red hair")
	sees("under an own name,", pcLucia, "Diana: red hair", "What they look like: red hair")
	bioCall(t, mux, "POST", "/api/player/bio", `{"name":"Люсия"}`)
	sees("back to the leads,", pcLucia, "Lucia: long scar", "What they look like: long scar")
	sees("back to the leads,", pcJason, "Jason: tall", "What they look like: tall")
	bioCall(t, mux, "POST", "/api/player/bio", `{"name":"Diana","bio":{"appearance":"taller"}}`)
	sees("under the own name again,", pcJason, "Diana: red hair", "What they look like: red hair")
	bioCall(t, mux, "POST", "/api/player/bio", `{"name":""}`)
	dashPost(api, "/api/settings", `{"player_bios":{"Jason":{}}}`)
	sees("without a name again,", pcJason, "Jason: taller", "What they look like: taller")
}

func Test_TALK_20_OldBiographyKeepsItsCharacter(t *testing.T) {
	world := currentWorld()
	t.Cleanup(func() { setWorld(world) })
	for name, want := range map[string][2]string{"Lucia": {"Lucia: scar", "Jason: "}, "": {"Lucia: scar", "Jason: scar"}, "Diana": {"Diana: scar", "Diana: scar"}} {
		dir, _ := engConfig(t)
		engWrite(t, dir, "config.json", []byte(`{"player_name":"`+name+`","player_bio":{"appearance":"scar"}}`))
		loadConfig(dir)
		mux := http.NewServeMux()
		playerBioAPI(mux)
		for i, pc := range []int64{pcLucia, pcJason} {
			playAs(pc)
			if got := bioCall(t, mux, "GET", "/api/player/bio", ""); got != want[i] {
				t.Errorf("stored name %q: %q, want %q", name, got, want[i])
			}
		}
		bioCall(t, mux, "POST", "/api/player/bio", `{"of":"Jason","bio":{"appearance":"tall"}}`)
		bioCall(t, mux, "POST", "/api/player/bio", `{"name":"Lucia"}`)
		before := C().PlayerBios
		if loadConfig(dir); !maps.EqualFunc(before, C().PlayerBios, maps.Equal) {
			t.Errorf("stored name %q: a restart changes %v to %v", name, before, C().PlayerBios)
		}
		var kept struct {
			Bio map[string]string `json:"player_bio"`
		}
		if err := json.Unmarshal(engRead(t, dir, "config.json"), &kept); err != nil || kept.Bio["appearance"] != "scar" {
			t.Errorf("stored name %q: player_bio is now %v (%v)", name, kept.Bio, err)
		}
	}
}
