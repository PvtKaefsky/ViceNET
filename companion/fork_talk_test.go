package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func init() {
	hudNotUI["pockettts"], hudNotUI["qwen3tts"] = "a config value", "a config value"
}

func talkPeople(t *testing.T, forms map[string]string, names ...string) []string {
	t.Helper()
	cache := map[string]string{}
	for n, f := range forms {
		cache[nameFormKey+n] = f
	}
	withLanguage(t, "ru", cache)
	var peds []Ped
	var ids []string
	for i := range names {
		id := fmt.Sprintf("%032x", 0x7a1000+int(talkSeq.Add(1)))
		peds = append(peds, Ped{ID: id, Human: true, HP: 200, X: float64(2 + i)})
		ids = append(ids, id)
	}
	old := currentWorld()
	s := snap(peds...)
	setWorld(s)
	t.Cleanup(func() { setWorld(old) })
	observeNPCs(s)
	for i, id := range ids {
		getNPC(id)
		withNPC(id, func(n *NPC) { n.Name, n.History = names[i], nil })
	}
	talkClear(t)
	t.Cleanup(func() { talkClear(t) })
	return ids
}

var talkSeq atomic.Int64

func talkClear(t *testing.T) {
	t.Helper()
	dlgMu.Lock()
	dlg, lastEx.speaker, lastEx.target = nil, "", ""
	dlgMu.Unlock()
}

func talkAI(t *testing.T, answer func(body string) string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Write([]byte(`{"choices":[{"message":{"content":` + jsonQuote(answer(string(b))) + `}}]}`))
	}))
	t.Cleanup(srv.Close)
	updateConfig(func(c *Config) {
		role := Role{Provider: "lmstudio", Models: []ModelParam{{"local-model", 0}}}
		c.Roles["meta"], c.Roles["default"] = role, role
		c.UseDecisions, c.QuickBios, c.ActionsEnabled, c.DialectPass, c.SpeakerFollowUps = false, false, false, false, 0
		c.TTSEngine = "off"
		for i := range c.Providers {
			if c.Providers[i].ID == "lmstudio" {
				c.Providers[i].BaseURL = srv.URL + "/v1"
			}
		}
	})
}

func talkTurns(t *testing.T) {
	t.Helper()
	turns := time.NewTicker(10 * time.Millisecond)
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			case <-turns.C:
				if r := nextTurn(); r != nil {
					r.run(&SpeechTurn{})
				}
			}
		}
	}()
	t.Cleanup(func() { turns.Stop(); close(stop); <-stopped })
}

func Test_TALK_1_NameSaidInCyrillic(t *testing.T) {
	forms := map[string]string{"Bob Stone": "Боб Стоун", "Lucia Caminos": "Лусия Каминос", "Marcus Hill": "Маркус Хилл", "Marco Diaz": "Марко Диас", "Rachel Fox": "Рэйчел Фокс"}
	ids := talkPeople(t, forms, "Bob Stone", "Lucia Caminos", "Marcus Hill", "Marco Diaz", "Rachel Fox")
	for line, want := range map[string]int{"Лусия, иди сюда": 1, "лусия, иди сюда": 1, "Привет, Рэйчел!": 4, "Марко, как дела?": 3, "Эй, маркус, стой": 2} {
		if got, why := selectTarget(line); got != ids[want] {
			t.Errorf("%q goes to %q (%s), want %q", line, npcName(got), why, npcName(ids[want]))
		}
	}
	if got := extraAddressees("Боб и Лусия, поехали", ids[0]); !slices.Equal(got, ids[1:2]) {
		t.Errorf("also addressed: %v, want Lucia", got)
	}
	for in, want := range map[string]string{
		"Скажи Лусии, что я жду":  "Скажи Lucia, что я жду",
		"Ты видел Маркуса Хилла?": "Ты видел Marcus Hill?",
		"Лусию не видел?":         "Lucia не видел?",
		"ЛУСИЯ, БЕГИ":             "Lucia, БЕГИ",
		"Поговори с Марко":        "Поговори с Marco",
		"Lucia, come here":        "Lucia, come here",
		"Рэйчел иди сюда":         "Rachel иди сюда",
		"«Рэйчел», — сказал Боб…": "«Rachel», — сказал Bob…",
	} {
		if got := latinNames(in); got != want {
			t.Errorf("latinNames(%q) = %q, want %q", in, got, want)
		}
	}
}

func Test_TALK_1_LineShownAsGiven(t *testing.T) {
	ids := talkPeople(t, map[string]string{"Bob Stone": "Боб Стоун", "Lucia Caminos": "Лусия Каминос"}, "Bob Stone", "Lucia Caminos")
	talkAI(t, func(string) string { return "[QUIET]" })
	playerSays("", "Лусия, иди сюда", "typed")
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if l := lastDLines(1); len(l) == 1 {
			if l[0].TargetID != ids[1] || l[0].Text != "Лусия, иди сюда" {
				t.Errorf("logged %q to %q", l[0].Text, npcName(l[0].TargetID))
			}
			for time.Sleep(50 * time.Millisecond); p0Active.Load() > 0 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			}
			uiMu.Lock()
			shown := subs
			subs = nil
			uiMu.Unlock()
			if len(shown) == 0 || shown[0].text != "Лусия, иди сюда" {
				t.Errorf("shown: %+v", shown)
			}
			return
		}
	}
	t.Fatal("the line never reached anyone")
}

func Test_TALK_1_NamesHeardInCyrillic(t *testing.T) {
	ids := talkPeople(t, map[string]string{"Bob Stone": "Боб Стоун", "Lucia Caminos": "Лусия Каминос", "Jason": "Джейсон"}, "Bob Stone", "Lucia Caminos")
	updateConfig(func(c *Config) { c.PlayerName = "Jason" })
	noteNPCNamesHeard("player", "Смотри, это Лусия")
	if !knowsNameOf(ids[0], ids[1]) {
		t.Error("Bob did not learn Lucia's name")
	}
	for _, line := range []string{"Джейсон тут ни при чём, правда", "Это Лусия, а Джейсон тут ни при чём", "Я Джейсона жду"} {
		noteNameHeard("player", line)
		if knowsPlayerName(ids[0]) {
			t.Errorf("%q gave the player's name", line)
		}
	}
	for line, want := range map[string]bool{"Я Джейсон Дюваль, рад знакомству": true, "Я Джейсон из Либерти": true, "Меня зовут Джейсон": true, "Я Джейсона жду": false} {
		if got := ruNamesSelf(latinNames(line), "Jason"); got != want {
			t.Errorf("ruNamesSelf(%q) = %v", line, got)
		}
	}
	noteNameHeard("player", "Привет, я Джейсон, а ты кто?")
	if !knowsPlayerName(ids[0]) {
		t.Error("Bob did not learn the player's name")
	}
}

func Test_TALK_1_GroupLineChoosesWhoIsNamed(t *testing.T) {
	ids := talkPeople(t, map[string]string{"Bob Stone": "Боб Стоун", "Lucia Caminos": "Лусия Каминос"}, "Bob Stone", "Lucia Caminos")
	s := *currentWorld()
	s.Peds = slices.Clone(s.Peds)
	for i := range s.Peds {
		s.Peds[i].Follower = true
	}
	setWorld(&s)
	asked := make(chan string, 8)
	talkAI(t, func(body string) string {
		for _, n := range []string{"Bob Stone", "Lucia Caminos"} {
			if strings.Contains(body, "You are "+n) {
				asked <- n
			}
		}
		return "[QUIET]"
	})
	t.Cleanup(func() {
		uiMu.Lock()
		subs = nil
		uiMu.Unlock()
	})
	talkTurns(t)
	if !sayToGroup("Лусия, иди сюда", "typed") {
		t.Fatal("no companion heard the line")
	}
	if l := lastDLines(1); len(l) != 1 || l[0].TargetID != ids[1] || l[0].Text != "Лусия, иди сюда" {
		t.Errorf("logged %+v, want the line as given, to Lucia", l)
	}
	for _, want := range []string{"Lucia Caminos", "Bob Stone"} {
		select {
		case got := <-asked:
			if got != want {
				t.Errorf("%s was asked, want %s", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s was never asked", want)
		}
	}
}

func Test_TALK_2_CommonWordIsNoName(t *testing.T) {
	forms := map[string]string{"Bob Stone": "Боб Стоун", "Ana Ruiz": "Ана Руис", "Mark Bell": "Марк Белл", "Tom Reed": "Том Рид", "Paul Wood": "Пол Вуд", "Roy Lane": "Рой Лейн"}
	ids := talkPeople(t, forms, "Bob Stone", "Ana Ruiz", "Mark Bell", "Tom Reed", "Paul Wood", "Roy Lane")
	for _, line := range []string{"Где тут банан?", "Какая марка у твоей машины?", "Марка машины какая?", "Я о том, что пора ехать", "Том второй не нашёл?",
		"Ложись на пол", "НА ПОЛ!", "Пол грязный", "Там целый рой пчёл", "Рой яму"} {
		if got := latinNames(line); got != line {
			t.Errorf("latinNames(%q) = %q", line, got)
		}
		if got, _ := selectTarget(line); got != ids[0] {
			t.Errorf("%q goes to %q, want the nearest", line, npcName(got))
		}
	}
}

func Test_TALK_3_RepeatedGreetingIsAnswered(t *testing.T) {
	ids := talkPeople(t, nil, "Bob Stone", "Lucia Caminos")
	name := playerName()
	for _, l := range [][2]string{{"Привет!", "Привет! Как дела?"}, {"Hello there, friend!", "Hello there, friend! How are you?"}} {
		withNPC(ids[0], func(n *NPC) { n.History = []Line{{Time: time.Now(), Speaker: n.Name, Text: l[0]}} })
		for _, trig := range []string{
			fmt.Sprintf("%s says to you: \"%s\"", name, l[1]),
			fmt.Sprintf("%s whispers to you: \"%s\". Answer quietly.", name, l[1]),
			fmt.Sprintf("%s, hidden, says to you: \"%s\"", name, l[1]),
			fmt.Sprintf("A voice from somewhere out of sight says: \"%s\". You can't see who it is.", l[1]),
			fmt.Sprintf("(%s says to Lucia Caminos, Bob Stone (you among them): \"%s\".)", name, l[1]),
		} {
			if answersOwnLine(ids[0], trig) {
				t.Errorf("no answer to %s", trig)
			}
		}
	}
}

func Test_TALK_4_EchoInAChainStaysSilent(t *testing.T) {
	ids := talkPeople(t, nil, "Bob Stone", "Lucia Caminos")
	for line, want := range map[string]bool{"Hello there, friend!": true, "Поехали домой": true, "Ну привет": false} {
		withNPC(ids[0], func(n *NPC) { n.History = []Line{{Time: time.Now(), Speaker: n.Name, Text: line}} })
		if got := answersOwnLine(ids[0], fmt.Sprintf("Lucia Caminos just said to you: \"%s\"", line)); got != want {
			t.Errorf("%q echoed: own line %v, want %v", line, got, want)
		}
	}
}

func Test_TALK_5_RussianBeatIsNotSpoken(t *testing.T) {
	for in, want := range map[string]string{
		"*вздыхает* Ладно.": "Ладно.", "*улыбаясь* Привет.": "Привет.", "*Кивает головой* Да.": "Да.", "*пожимая плечами* Не знаю.": "Не знаю.",
		"*смотрит на тебя* Ну?": "Ну?", "*её глаза сужаются* Уходи.": "Уходи.", "*долгая пауза* Нет.": "Нет.", "*шёпотом* Эй.": "Эй.",
		"*вздохнув, отворачивается* Иди.": "Иди.", "*усмехнулась* Ага.": "Ага.", "*с улыбкой* Конечно.": "Конечно.", "*подмигивая* Идём.": "Идём.",
		"*не отрывает взгляда* Да.": "Да.", "*закатив глаза* Ой.": "Ой.", "*поёт* Ля-ля.": "Ля-ля.", "*отвела взгляд* Ну.": "Ну.", "Ну *вздыхает* ладно": "Ну ладно", "Да ладно *качает головой*": "Да ладно", "Мне пора *отворачивается*": "Мне пора",
		"Ну пока *машет рукой*": "Ну пока", "Ладно *достаёт пистолет* стой": "Ладно стой", "Ну привет *садится рядом*": "Ну привет", "Ладно, *смотрит в сторону* иди.": "Ладно, иди.", "*sighs* Fine.": "Fine.",
	} {
		if got := spokenPart(in); got != want {
			t.Errorf("spokenPart(%q) = %q, want %q", in, got, want)
		}
	}
}

func Test_TALK_6_StressedWordsAreSpoken(t *testing.T) {
	for _, in := range []string{"Это *правда* так", "Смотрел *Крокодил Данди*?", "Он *не знает* этого", "Мне *нравится* тут", "Она *может* всё", "Дай *ответ*",
		"Это *самая* лучшая", "Нет, *счёт* сюда", "Это *Форрест Гамп*", "*Назад в будущее* видел?", "*я знаю это место*", "*Кто знает*", "Ей *красивая* нужна", "Он *живёт* тут",
		"Ты *вернулась*!", "Он меня *обманул*", "Это *стоит дорого*", "Он *никогда не платит*", "Болею за *Зенит*", "Я живу на *Уолл-стрит*", "Это *Король говорит*"} {
		if got, want := spokenPart(in), strings.ReplaceAll(in, "*", ""); got != want {
			t.Errorf("spokenPart(%q) = %q, want %q", in, got, want)
		}
	}
}

func Test_TALK_33_LongAndFirstPersonBeatsAreNotSpoken(t *testing.T) {
	for _, beat := range []string{
		"*вздыхаю*", "*закрываю лицо руками и отползаю назад*", "*лезет в карман за телефоном*",
		"*вздыхаю…*", "*морщусь от боли*", "*закуриваю сигарету*", "*скрещиваю руки*", "*целую в щёку*", "*покиваю*", "*Молча киваю.*", "*рука на рукояти ножа*",
	} {
		line := beat + " Ладно, пошли."
		if shown, spoken := normalizeRP(line), spokenPart(line); shown != line || spoken != "Ладно, пошли." {
			t.Errorf("%q: shown %q, spoken %q", line, shown, spoken)
		}
	}
	for _, words := range []string{
		"Голову оторву", "Хочу домой", "Назад в будущее", "Не смотрю",
		"Я ненавижу этот грёбаный город", "Ненавижу этот грёбаный город!", "Что за чёртов город", "Я… не знаю, честно",
		"Большой Куш По Русски", "Никогда — слышишь — никогда", "never in a million",
	} {
		line := "*" + words + "* Ладно, пошли."
		if want, got := words+" Ладно, пошли.", spokenPart(line); got != want {
			t.Errorf("%q: spoken %q, want %q", line, got, want)
		}
	}
}

func Test_TALK_7_RepeatedRussianTopic(t *testing.T) {
	note := func(lines ...string) string {
		n := NPC{Name: "Bob Stone", Key: "talk7"}
		for _, l := range lines {
			n.History = append(n.History, Line{Time: time.Now(), Speaker: n.Name, Text: l})
		}
		return strings.Join(repeatedTopicNote(n), "")
	}
	if got := note("Скоро ураган.", "Говорят, ураган сильный.", "Этот ураган меня пугает!"); !strings.Contains(got, "(ураган)") {
		t.Errorf("note %q does not name ураган", got)
	}
	if got := note("Ну что там?", "Знаю, что пора.", "А что?"); got != "" {
		t.Errorf("note on что: %q", got)
	}
	if got := note("Сейчас еду.", "Я сейчас занят.", "Не сейчас!"); got != "" {
		t.Errorf("note on a common word: %q", got)
	}
}

func Test_TALK_8_LimitsCountLetters(t *testing.T) {
	ids := talkPeople(t, nil, "Bob Stone", "Lucia Caminos")
	dlgMu.Lock()
	dlg = []DLine{{Text: "Да ты что, не на работе?", Time: time.Now()}}
	dlgMu.Unlock()
	if repeatsRecent("Ты не на пляже, да?") {
		t.Error("a different short line counts as a repeat")
	}
	if got := giveNickname(npcSnapshot(ids[0]), "Lucia", "Солнышко моё ясное", ""); got == "" {
		t.Error("the nickname of 18 letters is refused")
	}
	if got := giveNickname(npcSnapshot(ids[0]), "Lucia", strings.Repeat("я", 31), ""); got != "" {
		t.Error("a nickname of 31 letters is accepted")
	}
	c := SchemaCondition{FieldPath: "text", Operator: "length_greater", Value: 10}
	if condMatch(c, map[string]any{"text": "Привет"}) || !condMatch(c, map[string]any{"text": "Приветствую"}) {
		t.Error("length_greater: 10 does not count letters")
	}
	if got := contentWords("что где ураган"); !slices.Equal(got, []string{"ураган"}) {
		t.Errorf("content words %v", got)
	}
	if got := emoteTime(strings.Repeat("я", 100)); got != 9500*time.Millisecond {
		t.Errorf("emote of %v", got)
	}
}

func Test_TALK_9_HistoryBlockStaysPut(t *testing.T) {
	n := NPC{Name: "Bob Stone", Key: "talk9"}
	at := time.Now().Add(-time.Hour)
	add := func(i int) {
		n.History = append(n.History, Line{Time: at.Add(time.Duration(i) * time.Second), Speaker: "x", Text: fmt.Sprintf("line-%03d.", i)})
		n.History = n.History[max(0, len(n.History)-60):]
	}
	block := func() (first, size int) {
		m := dialogueMessages(n, map[string]any{"NpcID": "talk9", "Name": n.Name})
		text := fmt.Sprint(m[1].Content)
		fmt.Sscanf(text[strings.Index(text, "line-"):], "line-%d.", &first)
		return first, strings.Count(text, "line-")
	}
	for i := range 60 {
		add(i)
	}
	first, size := block()
	moves := 0
	for i := 60; i < 140; i++ {
		add(i)
		f, s := block()
		if s > 40 {
			t.Fatalf("block of %d lines", s)
		}
		if f != first {
			moves++
			if size < 40 {
				t.Errorf("line %d: the block moved from %d to %d at %d lines", i, first, f, size)
			}
		}
		first, size = f, s
	}
	if moves == 0 || moves > 4 {
		t.Errorf("the block moved %d times in 80 lines", moves)
	}
}

func Test_TALK_10_HeldEchoLeavesNoTrace(t *testing.T) {
	ids := talkPeople(t, nil, "Bob Stone", "Lucia Caminos")
	talkAI(t, func(string) string { return "Yeah, he's right." })
	said := func() bool {
		for _, d := range lastDLines(10) {
			if d.SpeakerID == ids[1] {
				return true
			}
		}
		return false
	}
	addDialogue(ids[0], "", "He's right.", "ai", false, "")
	hubMu.Lock()
	before := len(feed)
	hubMu.Unlock()
	npcRespondT(ids[1], ids[0], "Bob Stone just said: \"He's right.\"", 1, nil)
	if said() {
		t.Error("the echo is in the log of spoken lines")
	}
	for _, id := range ids {
		if h := npcSnapshot(id).History; len(h) != 0 {
			t.Errorf("the echo is in the history of %s: %+v", npcName(id), h)
		}
	}
	hubMu.Lock()
	for _, f := range feed[min(before, len(feed)):] {
		if f.Kind == "speech" {
			t.Errorf("the echo was published: %+v", f)
		}
	}
	hubMu.Unlock()
	npcRespondT(ids[1], "player", playerName()+" says to you: \"You in?\"", 0, nil)
	if !said() {
		t.Error("an answer to the player was held back as an echo")
	}
}

func Test_TALK_11_CompanionChance(t *testing.T) {
	for _, c := range []struct {
		chain  int
		target string
		r      float64
		want   bool
	}{{1, "player", 0.24, true}, {1, "player", 0.26, false}, {1, "x", 0.49, true}, {1, "x", 0.51, false}, {2, "player", 0, false}, {2, "x", 0, false}} {
		if got := companionChimes(c.chain, c.target, c.r); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

func Test_TALK_11_CompanionJoinsInFirstRoundOnly(t *testing.T) {
	ids := talkPeople(t, nil, "Bob Stone", "Lucia Caminos")
	s := currentWorld()
	for i := range s.Peds {
		s.Peds[i].Follower = true
	}
	var asked atomic.Int64
	talkAI(t, func(body string) string {
		if strings.Contains(body, "Decide who speaks next") {
			asked.Add(1)
		}
		return "none"
	})
	for range 60 {
		nextSpeakerT(ids[0], "player", "Nice car.", 2, nil)
	}
	if n := asked.Load(); n != 0 {
		t.Errorf("a later round asked for a speaker %d times", n)
	}
	for range 60 {
		nextSpeakerT(ids[0], "player", "Nice car.", 1, nil)
	}
	if n := asked.Load(); n == 0 || n > 40 {
		t.Errorf("the first round asked for a speaker %d times of 60", n)
	}
}

func Test_TALK_12_QuietPersonDelaysNobody(t *testing.T) {
	ids := talkPeople(t, nil, "Bob Stone", "Lucia Caminos", "Marcus Hill")
	quiet, third := make(chan time.Time, 1), make(chan time.Time, 1)
	talkAI(t, func(body string) string {
		if strings.Contains(body, "You are Marcus Hill") {
			third <- time.Now()
			return "I got something else to do."
		}
		quiet <- time.Now()
		return "[QUIET]"
	})
	since := time.Now()
	addDialogue(ids[0], "player", "Sounds good to me.", "ai", false, "")
	talkTurns(t)
	answerInTurn(ids[0], ids[1:], playerName()+" says to all three", "You coming?", since)
	var at time.Time
	select {
	case at = <-quiet:
	case <-time.After(10 * time.Second):
		t.Fatal("the second person was never asked")
	}
	select {
	case b := <-third:
		if d := b.Sub(at); d > time.Second {
			t.Errorf("the third waited %v", d)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the third still waits after 5 s")
	}
}

func Test_TALK_12_WaitsForTheFirstWhileWritten(t *testing.T) {
	ids := talkPeople(t, nil, "Bob Stone")
	since := time.Now()
	if got := replyAfter(ids[0], since, 30*time.Second); got != "" || time.Since(since) > time.Second {
		t.Errorf("%q after %v for a person who stayed quiet", got, time.Since(since))
	}
	p0Active.Add(1)
	go func() {
		time.Sleep(400 * time.Millisecond)
		addDialogue(ids[0], "player", "Sounds good.", "ai", false, "")
		p0Active.Add(-1)
	}()
	if got := replyAfter(ids[0], since, 5*time.Second); got != "Sounds good." {
		t.Errorf("the answer still being written is lost: %q", got)
	}
	updateConfig(func(c *Config) { c.CombatState = true })
	combatMu.Lock()
	combats[ids[0]] = &combatState{Active: true}
	combatMu.Unlock()
	t.Cleanup(func() {
		combatMu.Lock()
		delete(combats, ids[0])
		combatMu.Unlock()
	})
	since = time.Now()
	go func() {
		time.Sleep(400 * time.Millisecond)
		addDialogue(ids[0], "player", "Not now!", "ai", false, "")
	}()
	if got := replyAfter(ids[0], since, 5*time.Second); got != "Not now!" {
		t.Errorf("the shout of a person in a fight is lost: %q", got)
	}
	since = time.Now().Add(-11 * time.Second)
	talkClear(t)
	if t0 := time.Now(); replyAfter(ids[0], since, 30*time.Second) != "" || time.Since(t0) > time.Second {
		t.Errorf("waited %v for a person in a fight who says nothing", time.Since(t0))
	}
}

func Test_TALK_13_VoiceRowListsEveryEngine(t *testing.T) {
	i := slices.IndexFunc(settingRows, func(r setting) bool { return r.label == "NPC voices" })
	row := settingRows[i]
	for engine, name := range map[string]string{"qwen3tts": "Qwen3-TTS", "pockettts": "Pocket-TTS"} {
		c := Config{TTSEngine: engine}
		if got := row.get(&c); !strings.HasPrefix(got, name) {
			t.Errorf("%s is shown as %q", engine, got)
		}
		seen := map[string]bool{}
		for c.TTSEngine = "windows"; !seen[c.TTSEngine]; row.step(&c, 1) {
			seen[c.TTSEngine] = true
		}
		if !seen[engine] {
			t.Errorf("%s is not among the choices", engine)
		}
	}
	withLanguage(t, "ru", map[string]string{})
	if got := hudText(ttsLabel("qwen3tts")); got != "Qwen3-TTS (локально)" {
		t.Errorf("Russian label %q", got)
	}
}

func Test_TALK_14_CallAndMutterAreNoEcho(t *testing.T) {
	ids := talkPeople(t, nil, "Bob Stone", "Lucia Caminos")
	var line atomic.Value
	line.Store("")
	talkAI(t, func(string) string { return line.Load().(string) })
	t.Cleanup(func() {
		answerMu.Lock()
		delete(followPrior, ids[1])
		answerMu.Unlock()
	})
	for _, c := range []struct{ target, line, prior string }{
		{"phone", "Yeah, see you on Tuesday.", ""},
		{"self", "Yeah, smells like trouble.", ""},
		{"phone", "I'm good, man, call me tomorrow.", "I'm good, man, thanks."},
		{"self", "Need a coffee real bad.", "Need a coffee too."},
	} {
		talkClear(t)
		withNPC(ids[1], func(n *NPC) { n.History = nil })
		answerMu.Lock()
		followPrior[ids[1]] = []string{c.prior}
		answerMu.Unlock()
		addDialogue(ids[0], "", "Smells like rain again.", "ai", false, "")
		line.Store(c.line)
		npcRespondT(ids[1], c.target, "(Say something.)", 1, nil)
		if l := lastDLines(1); len(l) != 1 || l[0].SpeakerID != ids[1] || l[0].Text != c.line {
			t.Errorf("%s: %q was held back: %+v", c.target, c.line, l)
		}
	}
}
