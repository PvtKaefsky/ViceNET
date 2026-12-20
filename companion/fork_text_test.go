package main

import (
	"encoding/json"
	"hash/fnv"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func oldUpFirst(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

func wantUTF8(t *testing.T, got, want string) {
	t.Helper()
	if !utf8.ValidString(got) || got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func Test_TEXT_1_TameFillersCyrillicFirstLetter(t *testing.T) {
	wantUTF8(t, tameFillers(NPC{Name: "Maria"}, "привет, как дела?"), "Привет, как дела?")
}

func Test_TEXT_2_PlainThoughtCyrillicFirstLetter(t *testing.T) {
	wantUTF8(t, plainThought("он опять опоздал"), "Он опять опоздал")
}

func openerNPC() NPC {
	return NPC{Name: "Maria", History: []Line{{Speaker: "Maria", Text: "Look, I told you already."}}}
}

func fightWith(foe string) *fsBattle {
	b := &fsBattle{ID: 1, Start: time.Now().Add(-40 * time.Second), End: time.Now().Add(-5 * time.Second), Where: "Little Havana", Parts: map[string]*fsPart{}}
	b.Parts["player"] = &fsPart{ID: "player", Side: "you", HP0: 200, HPMin: 150, Hurt: 2, HurtBy: map[string]int{"t": 2}, Dealt: map[string]int{}}
	b.Parts["d"] = &fsPart{ID: "d", Name: "Dex Moore", Side: "you", HP0: 200, HPMin: 200, HurtBy: map[string]int{}, Dealt: map[string]int{"t": 3}}
	b.Parts["t"] = &fsPart{ID: "t", Name: foe, Side: "them", HP0: 200, HPMin: 20, Hurt: 3, HurtBy: map[string]int{"d": 3}, Dealt: map[string]int{}, Down: true, DownBy: "d"}
	return b
}

func withPlayerName(t *testing.T, name string) {
	prev := C().PlayerName
	updateConfig(func(c *Config) { c.PlayerName = name })
	t.Cleanup(func() { updateConfig(func(c *Config) { c.PlayerName = prev }) })
}

func Test_TEXT_3_OtherSitesCyrillicFirstLetter(t *testing.T) {
	wantUTF8(t, varyOpener(openerNPC(), "Look, приходи завтра к восьми."), "Приходи завтра к восьми.")
	first, last, ok := gameNameFor("u_m_y_мигель_санчес")
	if !ok {
		t.Fatal("gameNameFor rejected a Cyrillic model name")
	}
	wantUTF8(t, first, "Мигель")
	wantUTF8(t, last, "Санчес")
	wantUTF8(t, jobLabel("", "перевод"), "Перевод")
	withPlayerName(t, "джейсон")
	a := fsAccount(fightWith("тодд"), "d", false)
	if !utf8.ValidString(a) || !strings.Contains(a, "Джейсон's side:") || !strings.Contains(a, "Тодд was knocked out by you.") {
		t.Fatalf("fsAccount: %q", a)
	}
}

func Test_TEXT_4_ASCIIUnchanged(t *testing.T) {
	line := "hey, what's up?"
	if got := tameFillers(NPC{Name: "Maria"}, line); got != oldUpFirst(line) {
		t.Fatalf("tameFillers: %q", got)
	}
	if got := plainThought("he was late again"); got != oldUpFirst("he was late again") {
		t.Fatalf("plainThought: %q", got)
	}
	if got := varyOpener(openerNPC(), "Look, come by tomorrow at eight."); got != oldUpFirst("come by tomorrow at eight.") {
		t.Fatalf("varyOpener: %q", got)
	}
	if first, last, _ := gameNameFor("u_m_y_miguel_sanchez"); first != "Miguel" || last != "Sanchez" {
		t.Fatalf("gameNameFor: %q %q", first, last)
	}
	if got := jobLabel("", "transcript"); got != oldUpFirst("transcript") {
		t.Fatalf("jobLabel: %q", got)
	}
	withPlayerName(t, "jason")
	a := fsAccount(fightWith("todd price"), "d", false)
	for _, want := range []string{oldUpFirst("jason") + "'s side:", oldUpFirst("todd price was knocked out by you") + "."} {
		if !strings.Contains(a, want) {
			t.Fatalf("missing %q in %q", want, a)
		}
	}
}

func Test_TEXT_5_ByteCutsKeepWholeLetters(t *testing.T) {
	name := "M" + strings.Repeat("Мария", 6)
	if got := cleanNamePart(name); len(got) > 40 || len(got) < 39 || !utf8.ValidString(got) || !strings.HasPrefix(name, got) {
		t.Fatalf("cleanNamePart: %q (%d bytes)", got, len(got))
	}
	phoneMu.Lock()
	prev := phoneData.Meetings
	phoneData.Meetings = []*Meeting{{Name: "Мария", Place: strings.Repeat("пляж ", 30), State: "scheduled", Kind: "meet", X: 10, Y: 10}}
	phoneMu.Unlock()
	t.Cleanup(func() { phoneMu.Lock(); phoneData.Meetings = prev; phoneMu.Unlock() })
	icons := meetupIcons()
	if len(icons) != 1 {
		t.Fatalf("icons: %v", icons)
	}
	lbl := icons[0].Label
	cut := strings.TrimSuffix(lbl, "...")
	if len(lbl) > 118 || !utf8.ValidString(lbl) || cut == lbl || !strings.HasPrefix("Meetup: Мария · now · "+strings.TrimSpace(strings.Repeat("пляж ", 30)), cut) {
		t.Fatalf("label: %q (%d bytes)", lbl, len(lbl))
	}
}

func Test_TEXT_6_TranslatedNoticeFitsEntry(t *testing.T) {
	title, body := "Maria sent you a message", "Maria wants to meet you at the diner tonight"
	long := strings.Repeat("Мария хочет встретиться ", 12)
	i18nMu.Lock()
	prevD, prevL := i18nDict["ru"], i18nLoaded["ru"]
	i18nDict["ru"], i18nLoaded["ru"] = map[string]string{title: "Т " + long, body: "Б " + long}, true
	i18nMu.Unlock()
	prevLang := C().Language
	updateConfig(func(c *Config) { c.Language = "ru" })
	worldMu.Lock()
	prevConn, prevSnap := connected, lastSnapAt
	connected, lastSnapAt = true, time.Now()
	worldMu.Unlock()
	guiMu.Lock()
	prevBridge := guiBridge
	guiBridge = true
	guiMu.Unlock()
	t.Cleanup(func() {
		i18nMu.Lock()
		i18nDict["ru"], i18nLoaded["ru"] = prevD, prevL
		i18nMu.Unlock()
		updateConfig(func(c *Config) { c.Language = prevLang })
		worldMu.Lock()
		connected, lastSnapAt = prevConn, prevSnap
		worldMu.Unlock()
		guiMu.Lock()
		guiBridge = prevBridge
		guiMu.Unlock()
	})
	for len(cmdCh) > 0 {
		<-cmdCh
	}
	gameUIx(UIChoice, title, body, 15, []string{"Yes", "No", "Later", "Never"}, "", func(int) {}, true)
	var got string
	select {
	case got = <-cmdCh:
	case <-time.After(2 * time.Second):
		t.Fatal("no UI command")
	}
	f := strings.Split(got, "\t")
	if len(f) != 8 || f[0] != "UI" {
		t.Fatalf("command: %q", got)
	}
	for i, p := range map[int]string{2: "Т ", 3: "Б "} {
		if len(f[i]) > 250 || !utf8.ValidString(f[i]) || !strings.HasPrefix(f[i], p) {
			t.Fatalf("field %d: %q (%d bytes)", i, f[i], len(f[i]))
		}
	}
	entry := "4294967295\x1F" + strings.Join(f[1:], "\x1F") + "\n"
	if len(entry) >= 700 {
		t.Fatalf("UiEntry needs %d bytes", len(entry))
	}
}

var oldTokenRe = regexp.MustCompile(`[a-z0-9']+`)

func oldTokens(s string) []string {
	var out []string
	for _, t := range oldTokenRe.FindAllString(strings.ToLower(s), -1) {
		if !stopWords[t] && len(t) > 1 {
			out = append(out, strings.TrimSuffix(strings.TrimSuffix(t, "'s"), "s"))
		}
	}
	return out
}

const ruMemory = "Мария рассказала о кафе на пляже"

func Test_MEM_1_TokensFindCyrillicWords(t *testing.T) {
	if got := strings.Join(tokens("я и Мария в кафе"), "|"); got != "мария|кафе" {
		t.Fatalf("tokens: %q", got)
	}
}

func Test_MEM_2_TokensASCIIUnchanged(t *testing.T) {
	for _, l := range []string{
		"Dex said he'd meet Jason at the Ocean Drive diner at 9.",
		"I don't trust Todd's crew; they've got 3 cars and 400 bucks.",
		"Lucia's friends were laughing at the bar, it's Maria's birthday!",
		"OK so the cops came at 2am -- nobody's talking.",
	} {
		if got, want := strings.Join(tokens(l), "|"), strings.Join(oldTokens(l), "|"); got != want {
			t.Fatalf("tokens %q: got %q, want %q", l, got, want)
		}
		if got, want := strings.Join(grWords(l), "|"), strings.Join(oldTokenRe.FindAllString(strings.ToLower(l), -1), "|"); got != want {
			t.Fatalf("grWords %q: got %q, want %q", l, got, want)
		}
	}
}

func Test_MEM_3_LocalEmbedCyrillicNotZero(t *testing.T) {
	for _, x := range localEmbed(ruMemory) {
		if x != 0 {
			return
		}
	}
	t.Fatal("all-zero vector")
}

func Test_MEM_4_ZeroVectorMemoryRecalled(t *testing.T) {
	const npc = "mem4_test_npc"
	prevFile, fileErr := os.ReadFile(memFile())
	memMu.Lock()
	prevMem, prevDirty := memories, memDirty
	memMu.Unlock()
	prevP, prevTh := C().EmbeddingProvider, C().MemSimilarityThreshold
	t.Cleanup(func() {
		if fileErr == nil {
			os.WriteFile(memFile(), prevFile, 0o644)
		} else {
			os.Remove(memFile())
		}
		memMu.Lock()
		memories, memDirty = prevMem, prevDirty
		memMu.Unlock()
		updateConfig(func(c *Config) { c.EmbeddingProvider, c.MemSimilarityThreshold = prevP, prevTh })
	})
	stored := map[string][]*Memory{npc: {{ID: 1, Content: ruMemory, Importance: 0.6, Time: time.Now().Add(-time.Hour), Source: "segment", Embedding: make([]float32, localEmbedDim), EmbedModel: "local-hash-384"}}}
	b, _ := json.Marshal(stored)
	if err := os.WriteFile(memFile(), b, 0o644); err != nil {
		t.Fatal(err)
	}
	updateConfig(func(c *Config) { c.EmbeddingProvider = "" })
	loadMemories()
	for _, th := range []float64{0, 0.3} {
		updateConfig(func(c *Config) { c.MemSimilarityThreshold = th })
		if got := recallMemories(npc, "кафе на пляже", 5); len(got) != 1 || got[0].Content != ruMemory {
			t.Fatalf("threshold %v: recalled %v", th, got)
		}
	}
}

func Test_MEM_5_RussianRepeatCaught(t *testing.T) {
	if s := grSimilar("слушай, я тебе уже говорил, не лезь туда", "слушай, я же тебе говорил, не лезь туда"); s < 0.62 {
		t.Fatalf("grSimilar %.2f", s)
	}
}

func Test_HEUR_1_RussianSpeechLabel(t *testing.T) {
	wantUTF8(t, stripSpeechLabel("Шёпотом: никому не говори."), "никому не говори.")
	wantUTF8(t, stripSpeechLabel("Whispering: don't tell anyone."), "don't tell anyone.")
	wantUTF8(t, stripSpeechLabel("Мария: никому не говори."), "Мария: никому не говори.")
	wantUTF8(t, stripSpeechLabel("Шепотом: никому не говори."), "никому не говори.")
	wantUTF8(t, stripSpeechLabel("Прошептала: никому не говори."), "никому не говори.")
	wantUTF8(t, stripSpeechLabel("Лично: приходи завтра."), "приходи завтра.")
}

func Test_HEUR_2_RussianPayWord(t *testing.T) {
	for _, l := range []string{"Держи 500, это за помощь", "Вот 500, это за помощь", "Отправил 500 на карту"} {
		if got := amountSaid(l); got != 500 {
			t.Fatalf("amountSaid(%q): %d", l, got)
		}
	}
}

func Test_HEUR_3_RussianAddressNotPaid(t *testing.T) {
	for _, l := range []string{"Встретимся у дома 400 на Оушен-драйв", "Ну вот, это было 30 лет назад", "Вот в 2020 году всё и началось"} {
		if got := amountSaid(l); got != 0 {
			t.Fatalf("amountSaid(%q): %d", l, got)
		}
	}
}

func Test_HEUR_4_RussianSelfIntroduction(t *testing.T) {
	n := NPC{Name: "Maria", Key: "heur4_test"}
	pk, x, y := pairKey(relKey(n.Key), relKey("player"))
	relMu.Lock()
	prev := rels[pk]
	rels[pk] = &Relation{A: x, B: y, Familiarity: 5}
	relMu.Unlock()
	t.Cleanup(func() {
		relMu.Lock()
		if prev == nil {
			delete(rels, pk)
		} else {
			rels[pk] = prev
		}
		relMu.Unlock()
	})
	justMet := func(trigger string) bool {
		for _, l := range rapportNote(n, n.Key, "player", trigger) {
			if strings.HasPrefix(l, "You've only just met") {
				return true
			}
		}
		return false
	}
	for _, l := range []string{"Привет, меня зовут Алекс", "Меня звать Алекс"} {
		if !justMet(l) {
			t.Fatalf("self-introduction not noticed: %q", l)
		}
	}
	if justMet("Привет, как дела?") {
		t.Fatal("noticed without an introduction")
	}
}

func oldLocalEmbed(s string) []float32 {
	v := make([]float32, localEmbedDim)
	add := func(f string, w float32) {
		h := fnv.New32a()
		h.Write([]byte(f))
		x := h.Sum32()
		sign := float32(1)
		if x&1 == 1 {
			sign = -1
		}
		v[(x>>1)%localEmbedDim] += sign * w
	}
	tk := oldTokens(s)
	for i, t := range tk {
		add("w:"+t, 1)
		if i > 0 {
			add("b:"+tk[i-1]+" "+t, 0.5)
		}
		r := []rune(" " + t + " ")
		for j := 0; j+3 <= len(r); j++ {
			add("c:"+string(r[j:j+3]), 0.25)
		}
	}
	normalize(v)
	return v
}

func Test_MEM_4_AccentedMemoryReembedded(t *testing.T) {
	const npc = "mem4_accent_test_npc"
	const content = "Mädchen am Strand"
	prevFile, fileErr := os.ReadFile(memFile())
	memMu.Lock()
	prevMem, prevDirty := memories, memDirty
	memMu.Unlock()
	prevP, prevTh := C().EmbeddingProvider, C().MemSimilarityThreshold
	t.Cleanup(func() {
		if fileErr == nil {
			os.WriteFile(memFile(), prevFile, 0o644)
		} else {
			os.Remove(memFile())
		}
		memMu.Lock()
		memories, memDirty = prevMem, prevDirty
		memMu.Unlock()
		updateConfig(func(c *Config) { c.EmbeddingProvider, c.MemSimilarityThreshold = prevP, prevTh })
	})
	stored := map[string][]*Memory{npc: {{ID: 1, Content: content, Importance: 0.6, Time: time.Now().Add(-time.Hour), Source: "segment", Embedding: oldLocalEmbed(content), EmbedModel: "local-hash-384"}}}
	b, _ := json.Marshal(stored)
	if err := os.WriteFile(memFile(), b, 0o644); err != nil {
		t.Fatal(err)
	}
	updateConfig(func(c *Config) { c.EmbeddingProvider, c.MemSimilarityThreshold = "", 0.6 })
	loadMemories()
	if got := recallMemories(npc, "Mädchen", 5); len(got) != 1 || got[0].Content != content {
		t.Fatalf("recalled %v", got)
	}
}

func Test_MEM_4_RemoteVectorWithoutModelKept(t *testing.T) {
	const npc = "mem4_remote_test_npc"
	prevFile, fileErr := os.ReadFile(memFile())
	memMu.Lock()
	prevMem, prevDirty := memories, memDirty
	memMu.Unlock()
	setEmbed := func(p, m string) {
		cfgMu.Lock()
		cfg.EmbeddingProvider, cfg.EmbeddingModel = p, m
		cfgMu.Unlock()
	}
	c := C()
	prevP, prevM := c.EmbeddingProvider, c.EmbeddingModel
	t.Cleanup(func() {
		if fileErr == nil {
			os.WriteFile(memFile(), prevFile, 0o644)
		} else {
			os.Remove(memFile())
		}
		memMu.Lock()
		memories, memDirty = prevMem, prevDirty
		memMu.Unlock()
		setEmbed(prevP, prevM)
	})
	remote := make([]float32, localEmbedDim)
	for i := range remote {
		remote[i] = float32(i%7+1) / 100
	}
	stored := map[string][]*Memory{npc: {{ID: 1, Content: ruMemory, Importance: 0.6, Time: time.Now().Add(-time.Hour), Source: "segment", Embedding: slices.Clone(remote)}}}
	b, _ := json.Marshal(stored)
	if err := os.WriteFile(memFile(), b, 0o644); err != nil {
		t.Fatal(err)
	}
	setEmbed("ollama", "")
	loadMemories()
	memMu.Lock()
	got := memories[npc][0]
	memMu.Unlock()
	if !slices.Equal(got.Embedding, remote) || got.EmbedModel != "" {
		t.Fatalf("remote vector replaced: model %q", got.EmbedModel)
	}
}
