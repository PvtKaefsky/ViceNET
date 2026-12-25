package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type suggestStub struct {
	mu    sync.Mutex
	calls int
	body  string
}

func (s *suggestStub) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func withSuggestAI(t *testing.T, reply string) *suggestStub {
	t.Helper()
	st := &suggestStub{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		content := reply
		if strings.Contains(string(b), "short replies") {
			st.mu.Lock()
			st.calls++
			st.body = string(b)
			st.mu.Unlock()
		} else {
			content = "ok"
		}
		w.Write([]byte(`{"choices":[{"message":{"content":` + jsonQuote(content) + `}}]}`))
	}))
	t.Cleanup(srv.Close)
	var oldRole Role
	var oldBase string
	updateConfig(func(c *Config) {
		oldRole = c.Roles["meta"]
		c.Roles["meta"] = Role{Provider: "lmstudio", Models: []ModelParam{{"local-model", 0}}}
		for i := range c.Providers {
			if c.Providers[i].ID == "lmstudio" {
				oldBase = c.Providers[i].BaseURL
				c.Providers[i].BaseURL = srv.URL + "/v1"
			}
		}
	})
	t.Cleanup(func() {
		updateConfig(func(c *Config) {
			c.Roles["meta"] = oldRole
			for i := range c.Providers {
				if c.Providers[i].ID == "lmstudio" {
					c.Providers[i].BaseURL = oldBase
				}
			}
		})
		suggestMu.Lock()
		suggests = map[string]*suggestSet{}
		suggestMu.Unlock()
	})
	return st
}

func jsonQuote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	return `"` + r.Replace(s) + `"`
}

func waitSuggest(t *testing.T, key string) []string {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if l, _ := suggestFor(key); l != nil {
			return l
		}
	}
	t.Fatal("no suggestions arrived")
	return nil
}

func threadPlayerText(key string) string {
	th := thread(key)
	for i := len(th) - 1; i >= 0; i-- {
		if th[i].From == "player" {
			return th[i].Text
		}
	}
	return ""
}

func waitPlayerText(t *testing.T, key, want string) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if threadPlayerText(key) == want {
			return
		}
	}
	t.Fatalf("the conversation's last player text is %q, want %q", threadPlayerText(key), want)
}

const threeReplies = "1. On my way\n2. \"Give me ten minutes\"\n3. Not tonight"

func Test_PHONE_5_SuggestionsOnOpen(t *testing.T) {
	withLanguage(t, "ru", nil)
	st := withSuggestAI(t, threeReplies)
	keys := phoneContacts(t, 2)
	eachVersion(t, func(t *testing.T, native bool) {
		key := keys[map[bool]int{true: 0, false: 1}[native]]
		openThread(key)
		before := st.count()
		phoneScreen(native)
		got := waitSuggest(t, key)
		if want := []string{"On my way", "Give me ten minutes", "Not tonight"}; strings.Join(got, "|") != strings.Join(want, "|") {
			t.Fatalf("PHONE-5: suggestions %q after a text that names no place", got)
		}
		if st.count() != before+1 {
			t.Fatalf("meta asked %d times, want once", st.count()-before)
		}
		st.mu.Lock()
		body := st.body
		st.mu.Unlock()
		if !strings.Contains(body, "(LANGUAGE:") {
			t.Fatal("the prompt has no langNote")
		}
		screen := phoneScreen(native)
		for _, s := range got {
			if !strings.Contains(screen, s) {
				t.Fatalf("the phone does not show %q", s)
			}
		}
		if native && !strings.Contains(screen, "\x1DS\x1FOn my way") {
			t.Fatal("the picked suggestion is not an S item")
		}
	})
}

func Test_PHONE_6_SuggestionSentAsTypedText(t *testing.T) {
	withSuggestAI(t, threeReplies)
	keys := phoneContacts(t, 2)
	g, err := createGroup("crew", keys)
	if err != nil {
		t.Fatal(err)
	}
	old := currentWorld()
	t.Cleanup(func() { setWorld(old) })
	hurt := slices.Clone(old.Peds)
	for i := range hurt {
		hurt[i].HP = 100
	}
	setWorld(snap(hurt...))
	withPhone(t, false)
	for _, key := range []string{keys[0], groupPrefix + g.ID} {
		openThread(key)
		phoneScreen(false)
		waitSuggest(t, key)
		press(vkDDown)
		press(vkCross)
		waitPlayerText(t, key, "Give me ten minutes")
	}
}

func Test_PHONE_7_NewMessageAsksAgain(t *testing.T) {
	st := withSuggestAI(t, threeReplies)
	keys := phoneContacts(t, 1)
	withPhone(t, false)
	openThread(keys[0])
	phoneScreen(false)
	waitSuggest(t, keys[0])
	n := st.count()
	appendMsg(keys[0], PhoneMsg{From: "npc", Text: "where are you?", Time: time.Now().Add(time.Second), Read: true})
	if l, _ := suggestFor(keys[0]); l != nil {
		t.Fatalf("old suggestions shown after a new message: %q", l)
	}
	if got := waitSuggest(t, keys[0]); strings.Join(got, "|") != "On my way|Give me ten minutes|Not tonight" {
		t.Fatalf("PHONE-7: suggestions %q after a text that names no place", got)
	}
	if st.count() != n+1 {
		t.Fatalf("meta asked %d more times, want 1", st.count()-n)
	}
	withLanguage(t, "ru", nil)
	appendMsg(keys[0], PhoneMsg{From: "npc", Text: "Я у Bowling Kingpin.", Time: time.Now().Add(2 * time.Second), Read: true})
	if l, _ := suggestFor(keys[0]); l != nil {
		t.Fatalf("PHONE-7: old suggestions shown after a text that names a place: %q", l)
	}
	if got := waitSuggest(t, keys[0]); strings.Join(got, "|") != "On my way|Это где?|Дай метку на карте" {
		t.Fatalf("PHONE-7: suggestions %q after a text that names a place", got)
	}
	if st.count() != n+2 {
		t.Fatalf("PHONE-7: meta asked %d more times, want 2", st.count()-n)
	}
}

func placeSuggestions(t *testing.T, key, text string) string {
	t.Helper()
	appendMsg(key, PhoneMsg{From: "npc", Text: text, Time: time.Now(), Read: true})
	return strings.Join(waitSuggest(t, key), "|")
}

func Test_PHONE_36_QuestionsWhereATextNamesAPlace(t *testing.T) {
	st := withSuggestAI(t, threeReplies)
	placesAsMain(t)
	keys := phoneContacts(t, 2)
	const three, questions = "On my way|Give me ten minutes|Not tonight", "On my way|Это где?|Дай метку на карте"
	withLanguage(t, "ru", nil)
	for _, c := range []struct{ text, want string }{
		{"Жду в боулинг-клубе «Воротила».", questions},
		{"Я у Bowling Kingpin.", questions},
		{"Я у Juice Fruit, подходи.", questions},
		{"Сижу в баре.", questions},
		{"Приходи, тут «Магия».", questions},
		{"Заходи, здесь магия.", three},
		{"Как дела?", three},
	} {
		before := st.count()
		if got := placeSuggestions(t, keys[0], c.text); got != c.want {
			t.Errorf("PHONE-36: after %q the phone suggests %q, want %q", c.text, got, c.want)
		}
		if got := st.count() - before; got != 1 {
			t.Errorf("PHONE-36: after %q meta was asked %d times, want once", c.text, got)
		}
	}
	appendMsg(keys[0], PhoneMsg{From: "npc", Text: "Сижу в баре.", Time: time.Now(), Read: true})
	appendMsg(keys[0], PhoneMsg{From: "event", Text: "They met.", Time: time.Now(), Read: true})
	if got := strings.Join(waitSuggest(t, keys[0]), "|"); got != questions {
		t.Errorf("PHONE-36: with a note after the text the phone suggests %q", got)
	}
	g, err := createGroup("crew", keys)
	if err != nil {
		t.Fatalf("PHONE-36: %v", err)
	}
	if got := placeSuggestions(t, groupPrefix+g.ID, "Жду у Bowling Kingpin."); got != three {
		t.Errorf("PHONE-36: in a group the phone suggests %q", got)
	}
	updateConfig(func(c *Config) { c.Language = "en" })
	if got := placeSuggestions(t, keys[0], "Meet me at Bowling Kingpin."); got != three {
		t.Errorf("PHONE-36: in English the phone suggests %q", got)
	}
}

func Test_PHONE_36_PlannedMeeting(t *testing.T) {
	withSuggestAI(t, threeReplies)
	placesAsMain(t)
	kinds := []string{"meet", "", "visit", "ride"}
	keys := phoneContacts(t, len(kinds)+1)
	withLanguage(t, "ru", nil)
	phoneMu.Lock()
	old := phoneData.Meetings
	phoneData.Meetings = nil
	for i, kind := range kinds {
		phoneData.Meetings = append(phoneData.Meetings, &Meeting{Key: keys[i], Place: "Bowling Kingpin", State: "scheduled", Kind: kind})
	}
	phoneMu.Unlock()
	t.Cleanup(func() { phoneMu.Lock(); phoneData.Meetings = old; phoneMu.Unlock() })
	for i, ask := range []string{"Куда ехать?", "Куда ехать?", "Это где?", "Это где?", "Это где?"} {
		if got, want := placeSuggestions(t, keys[i], "Жду у Bowling Kingpin."), "On my way|"+ask+"|Дай метку на карте"; got != want {
			t.Errorf("PHONE-36: contact %d of the plans %q and none, the phone suggests %q, want %q", i, kinds, got, want)
		}
	}
}

func Test_PHONE_36_FewerSuggestions(t *testing.T) {
	placesAsMain(t)
	keys := phoneContacts(t, 1)
	withLanguage(t, "ru", nil)
	withSuggestAI(t, "On my way")
	if got := placeSuggestions(t, keys[0], "Жду у Bowling Kingpin."); got != "On my way|Это где?|Дай метку на карте" {
		t.Errorf("PHONE-36: with one suggestion the phone shows %q", got)
	}
	st := withSuggestAI(t, "")
	appendMsg(keys[0], PhoneMsg{From: "npc", Text: "Я уже у Bowling Kingpin.", Time: time.Now(), Read: true})
	suggestFor(keys[0])
	eventually(t, "an empty answer", 3*time.Second, func() bool {
		suggestMu.Lock()
		defer suggestMu.Unlock()
		return !suggests[keys[0]].busy
	})
	if l, _ := suggestFor(keys[0]); st.count() == 0 || len(l) > 0 {
		t.Errorf("PHONE-36: after %d requests with an empty answer the phone suggests %q", st.count(), l)
	}
}

func Test_PHONE_8_SquareAsksAgain(t *testing.T) {
	st := withSuggestAI(t, threeReplies)
	keys := phoneContacts(t, 1)
	withPhone(t, false)
	openThread(keys[0])
	phoneScreen(false)
	waitSuggest(t, keys[0])
	n := st.count()
	press(vkSquare)
	waitSuggest(t, keys[0])
	if st.count() != n+1 {
		t.Fatalf("meta asked %d more times, want 1", st.count()-n)
	}
}

func Test_PHONE_9_NoProviderNoSuggestions(t *testing.T) {
	st := withSuggestAI(t, threeReplies)
	updateConfig(func(c *Config) { c.Roles["meta"] = Role{Provider: "nosuchprovider", Models: []ModelParam{{"m", 0}}} })
	keys := phoneContacts(t, 1)
	eachVersion(t, func(t *testing.T, native bool) {
		openThread(keys[0])
		phoneScreen(native)
		press(vkSquare)
		time.Sleep(50 * time.Millisecond)
		if l, _ := suggestFor(keys[0]); l != nil {
			t.Fatalf("suggestions shown: %q", l)
		}
		if strings.Contains(phoneScreen(native), "\x1Ds\x1F") {
			t.Fatal("a suggestion item was sent")
		}
	})
	if st.count() != 0 {
		t.Fatalf("%d AI calls made", st.count())
	}
}

func TestSuggestParse(t *testing.T) {
	got := suggestParse("<think>x</think>\n1) «Sure»\n- Later\n\n* No way\n4. extra")
	if strings.Join(got, "|") != "Sure|Later|No way" {
		t.Fatalf("%q", got)
	}
}

func TestSuggestParseDropsCommandsAndLongLines(t *testing.T) {
	long := strings.Repeat("ok ", 41)
	got := suggestParse("sure, see you /l\n/name Crew\n" + long + "\nOn my way\nLater")
	if strings.Join(got, "|") != "On my way|Later" {
		t.Fatalf("%q", got)
	}
}

func TestLongSuggestionWrapsOnPanel(t *testing.T) {
	withSuggestAI(t, "Give me ten more minutes, I am almost there\nOk\nNo")
	keys := phoneContacts(t, 1)
	withPhone(t, false)
	openThread(keys[0])
	phoneScreen(false)
	waitSuggest(t, keys[0])
	screen := phoneScreen(false)
	for _, s := range []string{"\tGive me ten more\n", "\tminutes, I am almost\n", "\tthere\n"} {
		if !strings.Contains(screen, s) {
			t.Fatalf("the panel does not show %q", s)
		}
	}
}

func Test_PHONE_21_CutSuggestions(t *testing.T) {
	meta, _ := roleDef("meta")
	for _, c := range []struct {
		limit int
		want  any
	}{{meta.Default.MaxTokens, 1024.0}, {400, 400.0}} {
		withSuggestAI(t, "")
		asked := rewriteServer(t, &rewriteReply{text: "On my way\nGive me ten minutes\nNot", finish: "length"}, 0)
		updateConfig(func(cfg *Config) {
			cfg.Roles["meta"] = Role{Provider: "lmstudio", Models: []ModelParam{{"local-model", 0}}, MaxTokens: c.limit}
		})
		key := phoneContacts(t, 1)[0]
		suggestFor(key)
		for end := time.Now().Add(3 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			suggestMu.Lock()
			busy := suggests[key].busy
			suggestMu.Unlock()
			if !busy {
				break
			}
			if time.Now().After(end) {
				t.Fatal("no answer arrived")
			}
		}
		if got := (*asked)["max_tokens"]; got != c.want {
			t.Errorf("limit %d: asked for %v, want %v", c.limit, got, c.want)
		}
		*asked = nil
		if l, _ := suggestFor(key); l != nil {
			t.Errorf("limit %d: a cut answer gives %q", c.limit, l)
		}
		time.Sleep(100 * time.Millisecond)
		if *asked != nil {
			t.Errorf("limit %d: asked again with nothing new", c.limit)
		}
	}
}

func Test_PHONE_22_NoSuggestionsBeforeAnAnswer(t *testing.T) {
	st := withSuggestAI(t, threeReplies)
	keys := phoneContacts(t, 1)
	withPhone(t, false)
	openThread(keys[0])
	phoneScreen(false)
	waitSuggest(t, keys[0])
	n, at := st.count(), time.Now().Add(time.Second)
	appendMsg(keys[0], PhoneMsg{From: "player", Text: "I am at the pier", Time: at, Read: true})
	appendMsg(keys[0], PhoneMsg{From: "event", Text: "They met.", Time: at.Add(time.Second), Read: true})
	press(vkDDown)
	if s := suggestPicked(keys[0]); s != "" {
		t.Fatalf("Cross would send %q, which the phone does not show", s)
	}
	for range 10 {
		if l, _ := suggestFor(keys[0]); l != nil {
			t.Fatalf("suggestions shown before an answer: %q", l)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if st.count() != n {
		t.Fatalf("meta asked %d times before an answer", st.count()-n)
	}
	press(vkSquare)
	waitSuggest(t, keys[0])
	if st.count() != n+1 {
		t.Fatalf("Square asked meta %d times, want once", st.count()-n)
	}
	if s := suggestPicked(keys[0]); s != "On my way" {
		t.Fatalf("the pick after Square is %q", s)
	}
	appendMsg(keys[0], PhoneMsg{From: "npc", Text: "coming", Time: at.Add(2 * time.Second), Read: true})
	waitSuggest(t, keys[0])
	if st.count() != n+2 {
		t.Fatalf("the answer asked meta %d times, want once", st.count()-n-1)
	}
	updateConfig(func(c *Config) { c.Roles["meta"] = Role{Provider: "nosuchprovider", Models: []ModelParam{{"m", 0}}} })
	if s := suggestPicked(keys[0]); s != "" {
		t.Fatalf("with no provider, Cross would send %q, which the phone does not show", s)
	}
}

func Test_PHONE_22_SquareDuringAnOlderAsk(t *testing.T) {
	st := withSuggestAI(t, threeReplies)
	keys := phoneContacts(t, 1)
	withPhone(t, false)
	openThread(keys[0])
	suggestMu.Lock()
	suggests[keys[0]] = &suggestSet{sig: "older", busy: true, gen: 1}
	suggestMu.Unlock()
	appendMsg(keys[0], PhoneMsg{From: "player", Text: "I am at the pier", Time: time.Now(), Read: true})
	press(vkSquare)
	waitSuggest(t, keys[0])
	if s := suggestPicked(keys[0]); st.count() != 1 || s == "" {
		t.Fatalf("Square asked meta %d times and gave %q", st.count(), s)
	}
}

type phoneBox struct {
	x, y, w, h float64
	color      string
	border     bool
	letters    []string
	lines      []string
}

func phoneBoxes(screen string) (l []phoneBox, field, borders int) {
	const player, contact, input, white = "2B7BF0FF", "2C2F37FF", "262A34FF", "FFFFFFFF"
	var last phoneBox
	for _, row := range strings.Split(screen, "\n") {
		var b phoneBox
		if n, _ := fmt.Sscanf(row, "R\t%f\t%f\t%f\t%f\t%s", &b.x, &b.y, &b.w, &b.h, &b.color); n == 5 {
			if b.color == white {
				borders++
			}
			if b.color == input {
				field = int(b.y*10000 + 0.5)
			}
			if b.color == player || b.color == contact {
				b.border = last.color == white && last.x < b.x && last.y < b.y && last.x+last.w > b.x+b.w && last.y+last.h > b.y+b.h
				l = append(l, b)
			}
			last = b
			continue
		}
		var x, y, size float64
		var color string
		var align int
		if n, _ := fmt.Sscanf(row, "T\t%f\t%f\t%f\t%s\t%d", &x, &y, &size, &color, &align); n != 5 {
			continue
		}
		for i := range l {
			if b := &l[i]; x >= b.x && x < b.x+b.w && y >= b.y && y < b.y+b.h {
				b.letters = append(b.letters, fmt.Sprintf("%.4f %.4f %.4f %s", x-b.x, y-b.y, size, color))
				b.lines = append(b.lines, row[strings.LastIndex(row, "\t")+1:])
			}
		}
	}
	slices.SortFunc(l, func(a, b phoneBox) int { return int((a.y - b.y) * 10000) })
	return l, field, borders
}

func suggestionBoxes(t *testing.T, want ...string) []phoneBox {
	t.Helper()
	l, field, borders := phoneBoxes(phoneScreen(false))
	if len(l) < 4 || borders != 1 {
		t.Fatalf("%d bubbles and %d borders on the panel", len(l), borders)
	}
	for i, b := range l {
		end := field
		if i+1 < len(l) {
			end = int(l[i+1].y*10000 + 0.5)
		}
		if int((b.y+b.h)*10000+0.5) > end {
			t.Errorf("PHONE-43: the bubble %q covers what stands below it", b.lines)
		}
	}
	for i, b := range l[len(l)-3:] {
		if got := strings.Join(b.lines, "|"); got != want[i] {
			t.Errorf("suggestion %d is %q, want %q", i+1, got, want[i])
		}
		if b.border != (i == 1) {
			t.Errorf("PHONE-42: border around suggestion %d: %v", i+1, b.border)
		}
	}
	return l
}

func Test_PHONE_42_SuggestionsLookLikeOwnMessages(t *testing.T) {
	const own = "Give me ten more minutes, I am almost here"
	check := func(t *testing.T, key string, want ...string) {
		press(vkDDown)
		l := suggestionBoxes(t, want...)
		i := slices.IndexFunc(l, func(b phoneBox) bool { return strings.Join(b.lines, " ") == own })
		if i < 0 {
			t.Fatal("the player's message does not show")
		}
		mine := l[i]
		for _, b := range l[len(l)-3:] {
			if b.color != mine.color || fmt.Sprintf("%.3f", b.x+b.w) != fmt.Sprintf("%.3f", mine.x+mine.w) || !slices.Equal(b.letters, mine.letters[:min(len(b.letters), 3)]) {
				t.Errorf("PHONE-42: the suggestion %+v does not look like the message %+v", b, mine)
			}
			if len(b.lines) == len(mine.lines) && (b.w != mine.w || b.h != mine.h) {
				t.Errorf("PHONE-42: the suggestion %+v has not the size of the message %+v", b, mine)
			}
		}
	}
	t.Run("suggestions", func(t *testing.T) {
		withSuggestAI(t, "Ok\nNot tonight\nGive me ten more minutes, I am almost there")
		key := phoneContacts(t, 1)[0]
		withPhone(t, false)
		openThread(key)
		appendMsg(key, PhoneMsg{From: "player", Text: own, Time: time.Now(), Read: true})
		appendMsg(key, PhoneMsg{From: "npc", Text: "Hurry up", Time: time.Now(), Read: true})
		phoneScreen(false)
		waitSuggest(t, key)
		check(t, key, "Ok", "Not tonight", "Give me ten more|minutes, I am almost|there")
	})
	t.Run("answers", func(t *testing.T) {
		n := questTextCast(t, "ru")
		withSuggestAI(t, threeReplies)
		withPhone(t, false)
		questTextJob(t, n, "Pier")
		openThread(n.Key)
		appendMsg(n.Key, PhoneMsg{From: "player", Text: own, Time: time.Now(), Read: true})
		phoneScreen(false)
		check(t, n.Key, "Принять", "Отклонить", "Отклонить (молча)")
	})
}

func Test_PHONE_43_SuggestionsBelowTheMessages(t *testing.T) {
	withSuggestAI(t, "I will be there in ten minutes\nWait for me at the old pier\nTonight I have no time at all")
	key := phoneContacts(t, 1)[0]
	withPhone(t, false)
	openThread(key)
	for i := range 20 {
		appendMsg(key, PhoneMsg{From: []string{"player", "npc"}[i%2], Text: fmt.Sprint("text ", i), Time: time.Now(), Read: true})
	}
	phoneScreen(false)
	waitSuggest(t, key)
	press(vkDDown)
	with := suggestionBoxes(t, "I will be there in ten|minutes", "Wait for me at the old|pier", "Tonight I have no time|at all")
	if got := with[len(with)-4].lines; !slices.Equal(got, []string{"text 19"}) {
		t.Errorf("PHONE-43: %q stands above the suggestions, want the last message", got)
	}
	top, now := with[len(with)-3].y, "\t"+hudText("just now")+"\n"
	screen := phoneScreen(false)
	if !strings.Contains(screen, now) {
		t.Fatal("no message shows its time")
	}
	for _, row := range strings.SplitAfter(screen, "\n") {
		var x, y float64
		if n, _ := fmt.Sscanf(row, "T\t%f\t%f", &x, &y); n == 2 && strings.HasSuffix(row, now) && y > top {
			t.Errorf("PHONE-43: a suggestion shows a time: %q", row)
		}
	}
	updateConfig(func(c *Config) { c.Roles["meta"] = Role{Provider: "nosuchprovider", Models: []ModelParam{{"m", 0}}} })
	without, _, _ := phoneBoxes(phoneScreen(false))
	if len(with)-3 >= len(without) {
		t.Errorf("PHONE-43: %d messages show with suggestions, %d without", len(with)-3, len(without))
	}
}
