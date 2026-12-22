package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type nameStub struct {
	mu      sync.Mutex
	prompts []string
	finish  string
}

func (s *nameStub) calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.prompts)
}

func withNameAI(t *testing.T, reply string, delay time.Duration) *nameStub {
	t.Helper()
	st := &nameStub{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "in Cyrillic letters") {
			st.mu.Lock()
			st.prompts = append(st.prompts, string(b))
			st.mu.Unlock()
			time.Sleep(delay)
		}
		w.Write([]byte(`{"choices":[{"message":{"content":` + jsonQuote(reply) + `},"finish_reason":"` + st.finish + `"}]}`))
	}))
	t.Cleanup(srv.Close)
	updateConfig(func(c *Config) {
		c.Roles["meta"] = Role{Provider: "lmstudio", Models: []ModelParam{{"local-model", 0}}}
		for i := range c.Providers {
			if c.Providers[i].ID == "lmstudio" {
				c.Providers[i].BaseURL = srv.URL + "/v1"
			}
		}
	})
	return st
}

func withNames(t *testing.T, code string) {
	t.Helper()
	withLanguage(t, code, map[string]string{})
	resetNameAsks()
	t.Cleanup(func() {
		resetNameAsks()
		os.Remove(i18nFile("ru"))
		uiMu.Lock()
		subs = nil
		uiMu.Unlock()
	})
}

func resetNameAsks() {
	nameMu.Lock()
	nameAsks = map[string]*nameAsk{}
	nameMu.Unlock()
}

func nameIdle(t *testing.T, n string) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		nameMu.Lock()
		a := nameAsks[n]
		busy := a != nil && a.busy
		nameMu.Unlock()
		if !busy {
			return
		}
	}
	t.Fatal("the name writer did not answer")
}

func cachedForm(n string) (string, bool) {
	i18nMu.Lock()
	defer i18nMu.Unlock()
	f, ok := i18nLoadLocked("ru")[nameFormKey+n]
	return f, ok
}

func Test_CYRNAME_1_FirstSeenThenCyrillic(t *testing.T) {
	withNames(t, "ru")
	st := withNameAI(t, "Рэй Рейес", 0)
	if out := bottomSub(t, "Ray Reyes", "Hi", ""); !strings.Contains(out, "Ray Reyes:") {
		t.Fatalf("first subtitle: %s", out)
	}
	nameIdle(t, "Ray Reyes")
	if out := bottomSub(t, "Ray Reyes", "Hi", ""); !strings.Contains(out, "Рэй Рейес:") {
		t.Fatalf("second subtitle: %s", out)
	}
	st.mu.Lock()
	prompts := append([]string(nil), st.prompts...)
	st.mu.Unlock()
	if len(prompts) != 1 || !strings.Contains(prompts[0], "Ray Reyes") {
		t.Fatalf("meta calls: %v", prompts)
	}
	b, err := os.ReadFile(i18nFile("ru"))
	var d map[string]string
	if err != nil || json.Unmarshal(b, &d) != nil || d[nameFormKey+"Ray Reyes"] != "Рэй Рейес" {
		t.Fatalf("i18n\\ru.json: %v %s", err, b)
	}
}

func withForm(t *testing.T, n, f string) {
	t.Helper()
	i18nMu.Lock()
	i18nLoadLocked("ru")[nameFormKey+n] = f
	i18nMu.Unlock()
}

func Test_CYRNAME_2_FormEverywhere(t *testing.T) {
	withNames(t, "ru")
	withForm(t, "Ray Reyes", "Рэй Рейес")
	if out := bottomSub(t, "Ray Reyes", "Hi", ""); !strings.Contains(out, "Рэй Рейес:") {
		t.Errorf("bottom subtitle: %s", out)
	}
	uiMu.Lock()
	over := subs[0].name
	uiMu.Unlock()
	if over != "Рэй Рейес" {
		t.Errorf("the overhead line's name is %q", over)
	}
	if got := phoneRowName(Contact{Key: "vn:1", Name: "Ray Reyes"}); got != "Рэй Рейес" {
		t.Errorf("phone row %q", got)
	}
	if got := tr("Ray Reyes is dead"); got != strings.Replace(forkRu["{1} is dead"], "{1}", "Рэй Рейес", 1) {
		t.Errorf("notice %q", got)
	}
	if got := talkLabel("Ray Reyes"); got != "TALK - РЭЙ РЕЙЕС" {
		t.Errorf("talk prompt %q", got)
	}
}

func Test_CYRNAME_3_LabelTemplates(t *testing.T) {
	withNames(t, "ru")
	withForm(t, "Ray Reyes", "Рэй Рейес")
	for vol, key := range map[string]string{"whisper": "{1} (whispering)", "self": "{1} (to themselves)", "phone": "{1} (on the phone)"} {
		want := "\x035DE0C9FF" + strings.Replace(forkRu[key], "{1}", "Рэй Рейес", 1) + ":\x04"
		if out := bottomSub(t, "Ray Reyes", "Hi", vol); !strings.Contains(out, want) {
			t.Errorf("%s: want %q in %s", vol, want, out)
		}
	}
}

func Test_CYRNAME_4_OriginalKept(t *testing.T) {
	withNames(t, "ru")
	withForm(t, "Ray Reyes", "Рэй Рейес")
	bottomSub(t, "Ray Reyes", "Hi", "")
	uiMu.Lock()
	who := subs[0].who
	uiMu.Unlock()
	if who != "Ray Reyes" {
		t.Errorf("the subtitle's speaker is %q", who)
	}
	logVanillaPlaceholder("x", vanillaPending{speaker: "Ray Reyes", ctx: "GENERIC_HI"}, "too far")
	logMu.Lock()
	last := logTail[len(logTail)-1]
	logMu.Unlock()
	if strings.Contains(last, "Рэй") {
		t.Errorf("log line %q", last)
	}
	i18nMu.Lock()
	_, plain := i18nLoadLocked("ru")["Ray Reyes"]
	i18nMu.Unlock()
	if plain {
		t.Error("the name form is cached under the original name")
	}
	npcMu.Lock()
	npcs["cyrname-4"] = &NPC{Key: "cyrname-4", ID: "entity-cyrname-4", Name: "Ray Reyes"}
	byEntity["entity-cyrname-4"] = "cyrname-4"
	npcMu.Unlock()
	t.Cleanup(func() {
		npcMu.Lock()
		delete(npcs, "cyrname-4")
		delete(byEntity, "entity-cyrname-4")
		npcMu.Unlock()
	})
	if n := getNPC("entity-cyrname-4"); n == nil || n.Name != "Ray Reyes" {
		t.Errorf("stored NPC %+v", n)
	}
	prompt := dialogueText([]DLine{{Time: time.Now(), Speaker: npcName("entity-cyrname-4"), Text: "Hi"}})
	if !strings.Contains(prompt, "Ray Reyes") || strings.Contains(prompt, "Рэй") {
		t.Errorf("prompt %q", prompt)
	}
}

func Test_CYRNAME_5_OtherLanguage(t *testing.T) {
	for _, code := range []string{"en", "de"} {
		withNames(t, code)
		st := withNameAI(t, "Рэй Рейес", 0)
		if out := bottomSub(t, "Ray Reyes", "Hi", ""); !strings.Contains(out, "Ray Reyes:") {
			t.Errorf("%s: %s", code, out)
		}
		time.Sleep(100 * time.Millisecond)
		if st.calls() != 0 {
			t.Errorf("%s: meta asked %d times", code, st.calls())
		}
	}
}

func Test_CYRNAME_6_NoMeta(t *testing.T) {
	withNames(t, "ru")
	updateConfig(func(c *Config) { c.Roles["meta"] = Role{} })
	if out := bottomSub(t, "Ray Reyes", "Hi", ""); !strings.Contains(out, "Ray Reyes:") {
		t.Errorf("%s", out)
	}
	nameMu.Lock()
	n := len(nameAsks)
	nameMu.Unlock()
	if n != 0 {
		t.Error("a name call was started")
	}
}

func Test_CYRNAME_7_RejectedAnswers(t *testing.T) {
	for _, reply := range []string{"Рэй\nРейес", "Ray Reyes", strings.Repeat("Ж", 40) + "a", "Рэй\x04Рейес"} {
		withNames(t, "ru")
		st := withNameAI(t, reply, 0)
		for i := 0; i < 50; i++ {
			if got := displayName("Ray Reyes"); got != "Ray Reyes" {
				t.Fatalf("%q shown for answer %q", got, reply)
			}
			nameIdle(t, "Ray Reyes")
			if i%10 == 9 {
				nameMu.Lock()
				nameAsks["Ray Reyes"].last = time.Now().Add(-61 * time.Second)
				nameMu.Unlock()
			}
		}
		if st.calls() != 3 {
			t.Errorf("answer %q: meta asked %d times", reply, st.calls())
		}
		if _, ok := cachedForm("Ray Reyes"); ok {
			t.Errorf("answer %q was cached", reply)
		}
	}
}

func Test_CYRNAME_8_NameEqualsDictionaryKey(t *testing.T) {
	withNames(t, "ru")
	withForm(t, "Bartender", "Бармен Боб")
	if out := bottomSub(t, "Bartender", "Hi", ""); !strings.Contains(out, "Бармен Боб:") {
		t.Errorf("subtitle %s", out)
	}
	if got := hudText("Bartender"); got != forkRu["Bartender"] {
		t.Errorf("fixed string %q", got)
	}
}

func Test_CYRNAME_9_Restart(t *testing.T) {
	withNames(t, "ru")
	st := withNameAI(t, "Рэй Рейес", 0)
	displayName("Ray Reyes")
	nameIdle(t, "Ray Reyes")
	i18nMu.Lock()
	i18nDict["ru"], i18nLoaded["ru"] = nil, false
	i18nMu.Unlock()
	resetNameAsks()
	if got := displayName("Ray Reyes"); got != "Рэй Рейес" {
		t.Errorf("after the restart %q", got)
	}
	time.Sleep(100 * time.Millisecond)
	if st.calls() != 1 {
		t.Errorf("meta asked %d times", st.calls())
	}
}

func Test_CYRNAME_11_OneCallAtATime(t *testing.T) {
	withNames(t, "ru")
	st := withNameAI(t, "Рэй Рейес", 300*time.Millisecond)
	for i := 0; i < 3; i++ {
		displayName("Ray Reyes")
		time.Sleep(50 * time.Millisecond)
	}
	nameIdle(t, "Ray Reyes")
	if st.calls() != 1 {
		t.Errorf("meta asked %d times", st.calls())
	}
}

func Test_CYRNAME_12_NoFormNeeded(t *testing.T) {
	withNames(t, "ru")
	st := withNameAI(t, "Рэй Рейес", 0)
	if out := bottomSub(t, "Михаил", "Hi", ""); !strings.Contains(out, "Михаил:") {
		t.Errorf("%s", out)
	}
	if out := bottomSub(t, "You", "Hi", ""); !strings.Contains(out, "\x03F2C14EFF"+forkRu["You"]+":\x04") {
		t.Errorf("%s", out)
	}
	for _, n := range []string{"someone", "stranger"} {
		if got := displayName(n); got != forkRu[n] {
			t.Errorf("%q shows as %q", n, got)
		}
	}
	time.Sleep(100 * time.Millisecond)
	if st.calls() != 0 {
		t.Errorf("meta asked %d times", st.calls())
	}
}

func Test_CYRNAME_7_AIOffKeepsTries(t *testing.T) {
	withNames(t, "ru")
	st := withNameAI(t, "Рэй Рейес", 0)
	updateConfig(func(c *Config) { c.AIOn = false })
	manualAI.Add(-1)
	t.Cleanup(func() { manualAI.Add(1) })
	displayName("Ray Reyes")
	nameIdle(t, "Ray Reyes")
	nameMu.Lock()
	tries := nameAsks["Ray Reyes"].tries
	nameMu.Unlock()
	if tries != 0 || st.calls() != 0 {
		t.Errorf("tries %d, calls %d while AI is off", tries, st.calls())
	}
}

func Test_CYRNAME_13_CutAnswer(t *testing.T) {
	meta, _ := roleDef("meta")
	for limit, want := range map[int]string{meta.Default.MaxTokens: `"max_tokens":1024`, 200: `"max_tokens":200`} {
		withNames(t, "ru")
		ask := func(answer, finish, shown string) {
			t.Helper()
			st := withNameAI(t, answer, 0)
			st.finish = finish
			updateConfig(func(c *Config) {
				r := c.Roles["meta"]
				r.MaxTokens = limit
				c.Roles["meta"] = r
			})
			resetNameAsks()
			displayName("Ray Reyes")
			nameIdle(t, "Ray Reyes")
			if st.calls() != 1 || !strings.Contains(st.prompts[0], want) {
				t.Errorf("limit %d: %d calls %q, want one with %s", limit, st.calls(), st.prompts, want)
			}
			if got := displayName("Ray Reyes"); got != shown {
				t.Errorf("limit %d: %q shown after %q, want %q", limit, got, answer, shown)
			}
		}
		ask("Рэй Ре", "length", "Ray Reyes")
		if f, ok := cachedForm("Ray Reyes"); ok {
			t.Errorf("limit %d: the cut answer is cached as %q", limit, f)
		}
		ask("Рэй Рейес", "stop", "Рэй Рейес")
	}
}

func Test_CYRNAME_14_ShortFormInTheCache(t *testing.T) {
	for _, c := range []struct {
		name, cached, answer, finish, want string
		calls                              int
	}{
		{"Ray Reyes", "Рэй", "Рэй Рейес", "stop", "Рэй Рейес", 1},
		{"Ray Reyes", "Рэй Ре", "Рэй Рейес", "stop", "Рэй Рейес", 1},
		{"Ray Reyes", "Рэй Ре", "Рэй", "stop", "Рэй Ре", 1},
		{"Ray Reyes", "Рэй Ре", "Рэй Рейе", "length", "Рэй Ре", 1},
		{"Leigh", "Ли", "Ли", "stop", "Ли", 1},
		{"Leigh", "", "Ли", "stop", "Ли", 1},
		{"Joe", "Джо", "Джозеф", "stop", "Джо", 0},
		{"Hugh", "Хью", "Хьюго", "stop", "Хью", 0},
		{"Shaughnessy", "Шонесси", "Шонесси-старший", "stop", "Шонесси", 0},
	} {
		withNames(t, "ru")
		st := withNameAI(t, c.answer, 0)
		st.finish = c.finish
		notice := func(form string) {
			t.Helper()
			if got := tr(c.name + " is dead"); got != strings.Replace(forkRu["{1} is dead"], "{1}", form, 1) {
				t.Errorf("%q cached for %s, %q answered: notice %q, want %q in it", c.cached, c.name, c.answer, got, form)
			}
		}
		before := c.name
		if c.cached != "" {
			before = c.cached
			withForm(t, c.name, c.cached)
			notice(before)
		}
		if got := displayName(c.name); got != before {
			t.Errorf("%q shown before the answer, want %q", got, before)
		}
		nameIdle(t, c.name)
		for run := 0; run < 2; run++ {
			resetNameAsks()
			if got := displayName(c.name); got != c.want {
				t.Errorf("%q cached for %s, %q answered: %q shown, want %q", c.cached, c.name, c.answer, got, c.want)
			}
			nameIdle(t, c.name)
			notice(c.want)
			if run == 0 && st.calls() > 0 {
				i18nMu.Lock()
				i18nDict["ru"], i18nLoaded["ru"] = nil, false
				i18nMu.Unlock()
			}
		}
		if got := st.calls(); got != c.calls {
			t.Errorf("%q cached for %s, %q answered: meta asked %d times, want %d", c.cached, c.name, c.answer, got, c.calls)
		}
	}
}

func Test_CYRNAME_14_FailedCallMarksNothing(t *testing.T) {
	withNames(t, "ru")
	withForm(t, "Ray Reyes", "Рэй Ре")
	withNameAI(t, "", 0)
	updateConfig(func(c *Config) {
		for i := range c.Providers {
			if c.Providers[i].ID == "lmstudio" {
				c.Providers[i].BaseURL = "http://127.0.0.1:1/v1"
			}
		}
	})
	displayName("Ray Reyes")
	nameIdle(t, "Ray Reyes")
	resetNameAsks()
	st := withNameAI(t, "Рэй Рейес", 0)
	displayName("Ray Reyes")
	nameIdle(t, "Ray Reyes")
	if got := displayName("Ray Reyes"); got != "Рэй Рейес" || st.calls() != 1 {
		t.Errorf("after a failed call: %q shown, meta asked %d times, want a second call", got, st.calls())
	}
}
