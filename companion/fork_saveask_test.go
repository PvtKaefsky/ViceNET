package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func saveAskPending(t *testing.T) rollbackAsk {
	t.Helper()
	uiConnected(t)
	forgetNotices()
	cut := time.Now().Add(-time.Minute)
	a := rollbackAsk{GameNow: 1_000_150, GameMax: 1_000_400, Cutoff: cut, NowText: gameMinText(1_000_150), MaxText: gameMinText(1_000_400), Memories: 12, Diaries: 3, Quests: 4, Visits: 2}
	memMu.Lock()
	memories["saveask"] = []*Memory{{ID: 1, Actor: "saveask", Content: "old", Time: cut.Add(-time.Second)}, {ID: 2, Actor: "saveask", Content: "future", Time: cut.Add(time.Second)}}
	memMu.Unlock()
	tlMu.Lock()
	tlLoaded, tlSamples, tlPending, tlKeptMax = C().SaveChain, nil, &a, 0
	tlMu.Unlock()
	t.Cleanup(func() {
		tlMu.Lock()
		tlSamples, tlPending, tlKeptMax = nil, nil, 0
		tlMu.Unlock()
		memMu.Lock()
		delete(memories, "saveask")
		memMu.Unlock()
	})
	return a
}

func saveAskLeft() int {
	memMu.Lock()
	defer memMu.Unlock()
	return len(memories["saveask"])
}

func saveAskAPI(t *testing.T, method, body string) string {
	t.Helper()
	mux := http.NewServeMux()
	apiRollback(mux.HandleFunc)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(method, "/api/v1/rollback", strings.NewReader(body)))
	return w.Body.String()
}

func saveAskDashboardAsks(t *testing.T, want bool) {
	t.Helper()
	if got := saveAskAPI(t, "GET", ""); strings.Contains(got, `"pending":null`) == want {
		t.Errorf("the dashboard asks: %s, want %v", got, want)
	}
}

func saveAskUI(t *testing.T) []string {
	t.Helper()
	late := time.After(4 * time.Second)
	for {
		select {
		case c := <-cmdCh:
			if f := strings.Split(c, "\t"); f[0] == "UI" {
				return f
			}
		case <-late:
			t.Fatal("the game shows nothing")
		}
	}
}

func saveAskReply(f []string, answer string) {
	onUIAnswer([]byte(`{"t":"ui_answer","req":"` + saveAskReq(f) + `","a":` + answer + `}`))
}

func saveAskReq(f []string) string {
	_, req, _ := strings.Cut(f[7], "/")
	return req
}

func saveAskEnds(t *testing.T, done chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the question did not end")
	}
}

func saveAskStart(a rollbackAsk) chan struct{} {
	done := make(chan struct{})
	go func() { rollbackPrompt(a); close(done) }()
	return done
}

func Test_PAD_17_EarlierSaveAnsweredWithController(t *testing.T) {
	for _, c := range []struct {
		lang, notice, question, choices, answer string
		left                                    int
	}{
		{"ru", "ViceNet помнит то, чего ещё не было: воспоминаний 12, записей дневника 3, заданий и встреч 4, визитов 2. Ответьте на экране или на панели.",
			"Стереть всё, чего в этом сохранении ещё не было? Оно на {now}, а ViceNet видел игру до {max}.", "Нет, оставить|Да, стереть", "1", 2},
		{"en", "ViceNet remembers what hasn't happened yet in this save: 12 memories, 3 diary entries, 4 missions and hangouts, 2 business visits. Answer on screen or on the dashboard.",
			"Wipe everything that hasn't happened yet in this save? It is at {now}, but ViceNet has seen up to {max}.", "No, keep it|Yes, wipe it", "2", 1},
		{"ru", "", "", "Нет, оставить|Да, стереть", "2", 1},
		{"en", "", "", "No, keep it|Yes, wipe it", "1", 2},
	} {
		t.Run(c.lang+" "+c.answer, func(t *testing.T) {
			withLanguage(t, c.lang, map[string]string{})
			a := saveAskPending(t)
			done := saveAskStart(a)
			n, q := saveAskUI(t), saveAskUI(t)
			if c.notice != "" && n[3] != c.notice {
				t.Errorf("notice %q", n[3])
			}
			if want := strings.NewReplacer("{now}", a.NowText, "{max}", a.MaxText).Replace(c.question); c.question != "" && q[2] != want {
				t.Errorf("question %q, want %q", q[2], want)
			}
			if q[1] != UIGroup || q[4] != "60" || q[5] != c.choices {
				t.Errorf("shown as %q for %q s with %q", q[1], q[4], q[5])
			}
			saveAskDashboardAsks(t, true)
			saveAskReply(q, c.answer)
			saveAskEnds(t, done)
			if got := saveAskLeft(); got != c.left {
				t.Errorf("%d memories left, want %d", got, c.left)
			}
			saveAskDashboardAsks(t, false)
		})
	}
}

func Test_PAD_18_NoAnswerInTheGame(t *testing.T) {
	withLanguage(t, "ru", map[string]string{})
	for name, end := range map[string]func(f []string){
		"the choices are closed": func(f []string) { saveAskReply(f, "0") },
		"their time ends":        func([]string) {},
	} {
		t.Run(name, func(t *testing.T) {
			wait := saveAskWait
			saveAskWait = 2 * time.Second
			t.Cleanup(func() { saveAskWait = wait })
			done := saveAskStart(saveAskPending(t))
			saveAskUI(t)
			end(saveAskUI(t))
			saveAskEnds(t, done)
			if saveAskLeft() != 2 {
				t.Error("something is wiped without an answer")
			}
			saveAskDashboardAsks(t, true)
		})
	}
	t.Run("the dashboard is answered first", func(t *testing.T) {
		done := saveAskStart(saveAskPending(t))
		saveAskUI(t)
		q := saveAskUI(t)
		if !openForm(&formDef{Title: "Business"}) {
			t.Fatal("no form opens")
		}
		t.Cleanup(func() { finishForm(-1) })
		saveAskAPI(t, "POST", `{"wipe":false}`)
		if !formOpen() {
			t.Error("the dashboard's answer closes another form")
		}
		if f := saveAskUI(t); f[1] != "cancel" || f[7] != "tag:vnsave" || !strings.HasPrefix(q[7], f[7]+"/") {
			t.Errorf("the dashboard's answer does not close the question %q: %q", q[7], f)
		}
		saveAskReply(q, "2")
		saveAskEnds(t, done)
		if saveAskLeft() != 2 {
			t.Error("the late pick wipes")
		}
		saveAskDashboardAsks(t, false)
	})
	t.Run("another save is loaded meanwhile", func(t *testing.T) {
		done := saveAskStart(saveAskPending(t))
		saveAskUI(t)
		q := saveAskUI(t)
		tlMu.Lock()
		next := *tlPending
		next.GameNow -= 60
		tlPending = &next
		tlMu.Unlock()
		saveAskReply(q, "2")
		saveAskEnds(t, done)
		if saveAskLeft() != 2 {
			t.Error("a pick for the old question answers the new one")
		}
		saveAskDashboardAsks(t, true)
	})
}

func Test_PAD_19_GameCannotAskYet(t *testing.T) {
	withLanguage(t, "ru", map[string]string{})
	a := saveAskPending(t)
	bridge := func(on bool) {
		guiMu.Lock()
		guiBridge = on
		guiMu.Unlock()
	}
	bridge(false)
	done := saveAskStart(a)
	time.Sleep(500 * time.Millisecond)
	for len(cmdCh) > 0 {
		if c := <-cmdCh; strings.HasPrefix(c, "UI\t"+UIGroup) {
			t.Errorf("asked without the game's choices: %q", c)
		}
	}
	bridge(true)
	refused := saveAskUI(t)
	at := time.Now()
	saveAskReply(refused, "-1")
	q := saveAskUI(t)
	if d := time.Since(at); d < 1900*time.Millisecond || d > 3*time.Second {
		t.Errorf("asked again after %v, want 2 s", d)
	}
	if saveAskLeft() != 2 {
		t.Error("something is wiped before an answer")
	}
	saveAskDashboardAsks(t, true)
	saveAskReply(q, "2")
	saveAskEnds(t, done)
	if saveAskLeft() != 1 {
		t.Error("the answer after the retry does not wipe")
	}
}

func Test_I18N_36_EarlierSaveInRussian(t *testing.T) {
	withLanguage(t, "ru", map[string]string{})
	a := saveAskPending(t)
	a.Memories, a.Diaries, a.Quests, a.Visits = 12345, 1234, 123, 123
	a.NowText, a.MaxText = "Dec 20, 2006 10:04 PM", "Dec 30, 2006 11:44 PM"
	tlMu.Lock()
	tlPending = &a
	tlMu.Unlock()
	done := saveAskStart(a)
	n, q := saveAskUI(t), saveAskUI(t)
	if n[2] != "ViceNet" || !strings.HasSuffix(n[3], " или на панели.") || !strings.Contains(n[3], " 12345,") {
		t.Errorf("notice %q: %q", n[2], n[3])
	}
	if !strings.Contains(q[2], a.NowText) || !strings.HasSuffix(q[2], a.MaxText+".") {
		t.Errorf("question %q", q[2])
	}
	questTextNoLatin(t, q[2], a.NowText, a.MaxText, "ViceNet")
	saveAskReply(q, "2")
	saveAskEnds(t, done)
	if w := saveAskUI(t); w[2] != "Более раннее сохранение" || w[3] != "Из памяти ViceNet стёрто всё, чего в этом сохранении ещё не было." {
		t.Errorf("notice after the wipe %q: %q", w[2], w[3])
	}
	if l := queued(); len(l) > 0 {
		t.Errorf("queued for the AI translator: %q", l)
	}
}

func Test_I18N_36_NoticesInTheDefaultStyle(t *testing.T) {
	withLanguage(t, "ru", map[string]string{})
	a := saveAskPending(t)
	newTextsHelp(t)
	saveAskNotice(a)
	rollbackAnswer(true)
	var shown []string
	for len(cmdCh) > 0 {
		if f := strings.Split(<-cmdCh, "\t"); f[0] == "NHUD" {
			shown = append(shown, f[3])
		}
	}
	if len(shown) != 2 || !strings.HasSuffix(shown[0], " или на панели.") || shown[1] != "Более раннее сохранение: Из памяти ViceNet стёрто всё, чего в этом сохранении ещё не было." {
		t.Errorf("shown: %q", shown)
	}
	if l := queued(); len(l) > 0 {
		t.Errorf("queued for the AI translator: %q", l)
	}
}
