package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
)

const speechWordsStyle = "Southern drawl: ain't, dropped g's. Signature phrases: 'Hell yeah'."

// speechWordsCast is two people with speechWordsStyle beside the player, the first of them the manager of a workplace.
// The model answers OK to everything, and asked returns the requests with that style that it got since the last call.
func speechWordsCast(t *testing.T, lang string) (ids []string, asked func() []string) {
	t.Helper()
	ids = numPeople(t, "Mia Torres", "Ray Reyes")
	for _, id := range ids {
		withNPC(id, func(n *NPC) { n.Bio = &Bio{Source: "ai", FullName: n.Name, SpeechStyle: speechWordsStyle} })
	}
	key := npcSnapshot(ids[0]).Key
	loadStaff()
	staffMu.Lock()
	old := staff.Employees
	staff.Employees = map[string]*Employee{key: {Key: key, Name: "Mia Torres", Status: "active", WorkName: "Rusty Anchor", Manager: true}}
	staffMu.Unlock()
	t.Cleanup(func() { staffMu.Lock(); staff.Employees = old; staffMu.Unlock() })
	var mu sync.Mutex
	var got []string
	talkAI(t, func(body string) string {
		var in struct {
			Model    string
			Messages []struct{ Content any }
		}
		if err := json.Unmarshal([]byte(body), &in); err != nil {
			t.Error(err)
		}
		text := in.Model
		for _, m := range in.Messages {
			text += "\n" + fmt.Sprint(m.Content)
		}
		if strings.Contains(text, "Hell yeah") {
			mu.Lock()
			got = append(got, text)
			mu.Unlock()
		}
		return "OK."
	})
	updateConfig(func(c *Config) {
		c.Language, c.PlayerName = lang, "Kyle Wilson"
		c.Roles["UniversalTranslator"] = c.Roles["default"]
		c.Roles["combat"] = Role{Provider: "lmstudio", Models: []ModelParam{{"fight-model", 0}}}
	})
	return ids, func() []string {
		mu.Lock()
		defer mu.Unlock()
		out := got
		got = nil
		return out
	}
}

func Test_TALK_35_EnglishSlangShowsOnlyTheManner(t *testing.T) {
	for _, lang := range []string{"ru", "en"} {
		ids, asked := speechWordsCast(t, lang)
		near := currentWorld()
		fight := *near
		fight.Peds = slices.Clone(near.Peds)
		fight.Peds[0].Shoot = true
		away := *near
		away.Peds = nil
		n := npcSnapshot(ids[0])
		line := []gmLine{{text: "Чего тебе?"}, {b: true, text: "Ничего."}}
		for _, c := range []struct {
			name  string
			world *Snapshot
			mark  string
			ask   func()
		}{
			{"a reply", near, "local-model", func() { npcRespondT(ids[0], "player", "(Say something.)", 0, &SpeechTurn{}) }},
			{"a fight line", &fight, "fight-model", func() { npcRespondT(ids[0], "player", "(Say something.)", 0, &SpeechTurn{}) }},
			{"a text", &away, "local-model", func() { npcAnswersText(n.Key) }},
			{"a group text", &away, "local-model", func() {
				groupReplyU(&PhoneGroup{ID: "slang", Name: "Slang", Members: []string{n.Key}}, n.Key, false, false)
			}},
			{"a text from the workplace", &away, "Rusty Anchor", func() { placeStaffText("Rusty Anchor", "Text the boss.", "Come over.") }},
			{"a reaction", near, "A car crashed nearby.", func() { reactAs(near, near.Peds[0], "A car crashed nearby.", false) }},
			{"a scene", near, "local-model", func() { gmConversation() }},
			{"a speech-style request", near, "Чего тебе?", func() { dialectPass(n, ids[0], line[0].text, "") }},
			{"a speech-style request for a scene", near, "Чего тебе?", func() { dialectGM(n, npcSnapshot(ids[1]), ids[0], ids[1], line) }},
		} {
			setWorld(c.world)
			talkClear(t)
			asked()
			c.ask()
			got := asked()
			if len(got) == 0 || !strings.Contains(got[0], c.mark) {
				t.Errorf("%s, %s: no request with the description, got %d", lang, c.name, len(got))
			}
			for _, text := range got {
				rule := strings.Index(text, "show only the manner")
				if lang == "en" {
					if rule >= 0 || strings.Contains(text, "(LANGUAGE:") {
						t.Errorf("en, %s: the request has a language rule", c.name)
					}
					continue
				}
				for _, example := range []string{"ain't", "Hell yeah"} {
					if last := strings.LastIndex(text, example); last < 0 || last > rule {
						t.Errorf("%s: the last %q is at %d, the rule at %d", c.name, example, last, rule)
					}
				}
				for _, want := range []string{"just as strong, in natural spoken Russian", "never write the English words themselves, in any alphabet", "Words of another language a character speaks, such as Spanish, may stay"} {
					if strings.LastIndex(text, want) < rule || rule < 0 {
						t.Errorf("%s: no %q in the rule", c.name, want)
					}
				}
			}
		}
	}
}

func Test_TALK_36_SoundsOfTheWounded(t *testing.T) {
	old := groans
	t.Cleanup(func() { groans = old })
	sounds := map[string]string{
		"*groans* Nnngh...": "*кряхтит от боли* Ннгх...",
		"*groans*":          "*кряхтит от боли*",
		"Ugh... hhh...":     "Ох... ххх...",
		"*coughs* Mmmh...":  "*кашляет* Ммм...",
		"Aaah... *wheezes*": "А-а-а... *хрипит*",
		"Hnnngh...":         "Хн-н-нгх...",
	}
	for _, en := range old {
		if sounds[en] == "" {
			t.Errorf("the sound %q has no Russian form", en)
		}
	}
	for _, lang := range []string{"ru", "en"} {
		id := numPeople(t, "Mia Torres")[0]
		updateConfig(func(c *Config) { c.Language = lang })
		for state, hurt := range map[string]func(*Ped){
			"Down":    func(p *Ped) { p.Down = true },
			"Ragdoll": func(p *Ped) { p.Ragdoll, p.HP = true, 100 },
		} {
			s := *currentWorld()
			s.Peds = slices.Clone(s.Peds)
			s.Peds[0].Down, s.Peds[0].Ragdoll = false, false
			hurt(&s.Peds[0])
			setWorld(&s)
			for en, want := range sounds {
				if lang == "en" {
					want = en
				}
				groans = []string{en}
				npcRespondT(id, "player", "(Say something.)", 0, &SpeechTurn{})
				h := npcSnapshot(id).History
				var shown FeedItem
				hubMu.Lock()
				if len(feed) > 0 {
					shown = feed[len(feed)-1]
				}
				hubMu.Unlock()
				if len(h) == 0 || h[len(h)-1].Text != want || shown.Kind != "speech" || shown.Text != want {
					t.Errorf("%s, %s, %q: recorded %+v, shown %q, want %q", lang, state, en, h, shown.Text, want)
				}
				if lang == "ru" && !russianOnly(want) {
					t.Errorf("%q has other letters than Russian ones", want)
				}
			}
		}
	}
}
