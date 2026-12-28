package main

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	numLucia = "Ой, номер... Ладно. Триста пять, девять-семь-ноль... нет, девять-пять-ноль, восемь-шесть-два-ноль."
	numHash  = 0xD058819F
	numJason = 0x072B3FF4
)

func Test_RUORD_34_AsksForANumber(t *testing.T) {
	for line, want := range map[string]bool{
		"Люси, дай свой телефон.": true, "Я имел ввиду номер.": true, "Я имела в виду номер телефона": true, "Поделись номером": true, "Поделишься своим номерком?": true, "Как тебе позвонить?": true,
		"Давай свой номер телефона": true, "Дай-ка номер": true, "Дашь номерок?": true, "Диктуй номер": true, "А номер?": true, "Люси, а номер?": true, "Номер телефона?": true, "Какой у тебя телефон?": true,
		"У тебя есть номер?": true, "А у Вас есть номер?": true, "Дай номер твоего телефона": true, "Мне нужен твой номер": true, "Дай номер Люси": true, "Дай мне, Люси, свой номер": true, "Можно твой телефон?": true, "give me your number": true,
		"Сними номер в отеле": false, "Где мой телефон?": false, "Скажи, где мой телефон": false, "Где твой телефон?": false, "Убери телефон": false, "Дай телефон позвонить": false, "Номер в отеле хороший": false, "Какой номер дома?": false, "Дай номер дома": false, "Красивый город": false,
	} {
		orderMu.Lock()
		orderText = ""
		orderMu.Unlock()
		numAskMu.Lock()
		numAskAt = time.Time{}
		numAskMu.Unlock()
		notePlayerOrder(line)
		if got := playerAskedNumber(); got != want {
			t.Errorf("%q asks: %v", line, got)
		}
		if want && !numberTalkRe.MatchString(line) {
			t.Errorf("%q is no talk about a number", line)
		}
	}
	for _, line := range []string{"Дай номер твоего друга", "Дай мне номер его сестры", "Какой у него номер? Дай его номер."} {
		if !numberTalkRe.MatchString(line) {
			t.Errorf("%q is no talk about a number", line)
		}
	}
}

func Test_RUORD_31_NumberInWords(t *testing.T) {
	for line, want := range map[string]bool{
		numLucia: true, "305, девять семь ноль, 86-20": true, "Девятьсот семьдесят, восемьдесят шесть, двадцать": true, "Пиши: триста пять девятьсот семьдесят восемьдесят шесть двадцать. Звони!": true, "305-970-8620": true, "three oh five, nine seven oh": true,
		"Триста пять долларов": false, "В девять тридцать, дом сто двадцать": false, "12.07.2026 в 21:00": false, "Триста пять, девять-семь-ноль": false, "1 500 000 долларов": false, "Это стоит $1,500,000": false, "$1 500 000": false, "305.970.8620": true,
		"1 500 000 евро": false, "За 1 500 000 ₽": false, "1 500 000$": false, "Триста пять, девять-семь-ноль, восемь-шесть-два-ноль. Годится?": true, "Триста пять, девять-семь-ноль, восемь-шесть-два-ноль... Часов в восемь звони.": true,
		"Триста двадцать пять тысяч пятьсот сорок три": false, "Девятьсот семьдесят, восемьдесят шесть, двадцать долларов": false, "Ладно, запомни.": false, "": false,
	} {
		if got := saysPhoneNumber(line); got != want {
			t.Errorf("%q: %v", line, got)
		}
	}
	for line, want := range map[string]string{"305-970-8620": "3059708620", "Два номера? Нет, один: 305-970-8620.": "3059708620", "Триста пять, 970-8620": "", numLucia: "", "970-8620, звони": "9708620", "Один раз говорю: 970-8620.": "9708620"} {
		if got := numSaidDigits(line); got != want {
			t.Errorf("%q: digits %q", line, got)
		}
	}
}

func Test_RUORD_32_OwnNumber(t *testing.T) {
	for _, line := range []string{
		"305-970-8620. Позвони в пятницу, ладно?", "Записывай: 305-970-8620. Звони в обед, не раньше.", "Звони в выходные: 305-970-8620", "Вот номер моего мобильного: 305-970-8620", "Номер моего личного телефона: 305-970-8620.",
		"Теперь у Вас есть номер: 305-970-8620.", "Here's my office number: 305-970-8620", "Here's my number for Saturday: 305-970-8620",
	} {
		if numOfOther(NPC{Name: "Mia Torres"}, line) {
			t.Errorf("%q is someone else's number", line)
		}
	}
	for _, line := range []string{"Звони в полицию: 305-970-8620", "Есть у меня его номер: 305-970-8620."} {
		if !numOfOther(NPC{Name: "Mia Torres"}, line) {
			t.Errorf("%q is her own number", line)
		}
	}
}

func numPeople(t *testing.T, names ...string) []string {
	t.Helper()
	ids := talkPeople(t, map[string]string{"Lucia Caminos": "Люси Каминос"}, names...)
	for i, id := range ids {
		withNPC(id, func(n *NPC) { n.First, n.Last, _ = strings.Cut(names[i], " "); n.Spoken = 2 })
	}
	old := speechQ
	speechQ = make(chan *utterance)
	t.Cleanup(func() { speechQ = old })
	numAskMu.Lock()
	numAskAt = time.Time{}
	numAskMu.Unlock()
	return ids
}

func numTalk(t *testing.T, id, ask, answer string) string {
	t.Helper()
	talkAI(t, func(string) string { return answer })
	updateConfig(func(c *Config) { c.ActionsEnabled, c.EmbeddedActions = true, true })
	notePlayerOrder(ask)
	addHistory(id, playerName(), ask)
	npcRespondT(id, "player", playerName()+` says to you: "`+ask+`"`, 0, &SpeechTurn{})
	if l := lastDLines(1); len(l) == 1 {
		return l[0].Text
	}
	return ""
}

func numSaved(id string) bool {
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end) && !hasContact(id); time.Sleep(10 * time.Millisecond) {
	}
	return hasContact(id)
}

func numListed(name string) int {
	return len(slices.DeleteFunc(contacts(), func(c Contact) bool { return c.Name != name }))
}

func Test_RUORD_32_ContactSaved(t *testing.T) {
	for _, c := range []struct{ lang, ask, answer, number string }{
		{"ru", "Люси, дай свой телефон.", numLucia, ""},
		{"ru", "Я имел ввиду номер.", numLucia, ""},
		{"ru", "Люси, дай свой телефон.", "Ладно, вот: 305-970-8620.", "(305) 970-8620"},
		{"ru", "Дай свой номер", "Записывай: 305, девять семь ноль, 86-20.", ""},
		{"ru", "Дай свой номер", "У меня 2 телефона, вот: 305.771.3344.", "(305) 771-3344"},
		{"ru", "А у Вас есть номер?", "Мой номер Триста пять, девять-семь-ноль, восемь-шесть-два-ноль.", ""},
		{"ru", "Дай номер твоего телефона", "Номер моего телефона: триста пять, девять-семь-ноль, восемь-шесть-два-ноль.", ""},
		{"en", "give me your number", "Sure, it's 305-970-8621.", "(305) 970-8621"},
		{"en", "give me your number", "Sure: three oh five, nine seven oh, eight six two oh.", ""},
	} {
		t.Run(c.ask+" "+c.answer, func(t *testing.T) {
			id := numPeople(t, "Mia Torres")[0]
			updateConfig(func(cf *Config) { cf.Language = c.lang })
			g := withFakeGame(t, currentWorld())
			t.Cleanup(func() { removeContact(npcSnapshot(id).Key); withNPC(id, func(n *NPC) { n.Phone = "" }) })
			want := firstNonEmpty(c.number, phoneOf(id))
			if said := numTalk(t, id, c.ask, c.answer); said != c.answer {
				t.Errorf("said %q", said)
			}
			if !numSaved(id) {
				t.Fatal("no contact")
			}
			if got := phoneOf(id); got != want {
				t.Errorf("number %s, want %s", got, want)
			}
			eventually(t, "Mia on the phone", 2*time.Second, func() bool { return numListed("Mia Torres") == 1 })
			notice := map[string]string{"ru": "Mia Torres: номер " + want + " теперь в вашем телефоне", "en": "Mia Torres gave you their number: " + want + " (saved to your phone)"}[c.lang]
			eventually(t, notice, 2*time.Second, func() bool {
				g.mu.Lock()
				defer g.mu.Unlock()
				return slices.ContainsFunc(g.cmds, func(cmd string) bool { return strings.Contains(cmd, notice) })
			})
		})
	}
}

func Test_RUORD_33_NobodyAdded(t *testing.T) {
	lines := []struct{ ask, answer string }{
		{"Дай свой номер", "Нет. Звони в полицию, 305-970-8620."}, {"Дай свой номер", "Не дам. Хочешь, вот справочная: триста пять, девять-семь-ноль, восемь-шесть-два-ноль."},
		{"Дай свой номер", "Ладно, конечно."}, {"Дай свой номер", "За триста пять долларов, не меньше."}, {"Дай свой номер", "Дам двенадцатого, 12.07.2026 в 21:00."}, {"Дай свой номер", "Приходи: дом сто двадцать, квартира триста пять."},
		{"Где мой телефон?", numLucia}, {"Сними номер в отеле", numLucia}, {"Можно снять номер?", numLucia}, {"Дай его номер", numLucia}, {"Дай номер твоего друга", numLucia}, {"Дай номер Марко", numLucia},
		{"Дай свой номер", "Вот его номер: 305-970-8620."}, {"give me his number", "It's 305-970-8620."}, {"give me your number", "No. Call 305-970-8620."}, {"give me your number", "I'm not giving you that. Try 305-970-8620."}, {"give me your number", "Oh, no. Call 305-970-8620."},
		{"Дай свой номер", "*качает головой* Нет. Звони в полицию, 305-970-8620."}, {"Дай свой номер", "Ну нет. Вот другой: 305-970-8620."}, {"Дай свой номер", "Вот номер моей сестры: 305-970-8620."}, {"Дай свой номер", "Позвони моему брату: 305-970-8620."},
		{"Дай свой номер", "Вот номер такси: 305-970-8620."}, {"Дай свой номер", "За 1 500 000 евро."}, {"give me the taxi number", "It's 305-970-8620."}, {"You got a number for Tony?", "It's 305-970-8620."}, {"give me your number", "Call my brother, 305-970-8620."},
		{"Дай номер такси кстати", "305-970-8620."}, {"Дай номер Кайла", "305-970-8620."}, {"Дай свой номер машины", "305-970-8620."}, {"Дай номер такси чтобы уехать", "305-970-8620."}, {"Дай свой номер машины а то забуду", "305-970-8620."}, {"Кинь телефон", "305-970-8620."}, {"Дай свой номер кстати", "Не дам. Звони в справочную: 305-970-8620."},
	}
	var asked []string
	for _, c := range lines {
		id := numPeople(t, "Mia Torres")[0]
		numTalk(t, id, c.ask, c.answer)
		asked = append(asked, npcSnapshot(id).Key)
	}
	ids := numPeople(t, "Mia Torres", "Marco Diaz")
	numTalk(t, ids[0], "Дай свой номер", "Ладно, потом.")
	numTalk(t, ids[1], "Привет", "305-970-8620, если что.")
	time.Sleep(500 * time.Millisecond)
	for i, k := range asked {
		if hasContact(k) {
			t.Errorf("%q, %q: a contact was added", lines[i].ask, lines[i].answer)
			removeContact(k)
		}
	}
	if hasContact(ids[0]) || hasContact(ids[1]) {
		t.Error("a contact was added although another person was asked")
	}
	numTalk(t, ids[0], "Дай свой номер", "Ладно, потом.")
	numTalk(t, ids[0], "Ну дай номер такси", "305-970-8620.")
	time.Sleep(500 * time.Millisecond)
	if hasContact(ids[0]) {
		t.Error("the taxi's number was saved as Mia's")
	}
}

func Test_RUORD_35_SmallWordsAroundTheRequest(t *testing.T) {
	n := NPC{Name: "Ray Reyes"}
	for line, own := range map[string]bool{
		"Ну я нормально. Дай свой номер кстати.": true, "Дай номер пожалуйста": true, "Скинь номер, если не жалко": true, "Оставь свой номер на всякий случай": true, "Дай номер сюда": true, "Дай номер ну пожалуйста": true, "Дай номер твой": true, "Дай номерок что ли": true,
		"Продиктуй номер ещё раз": true, "Какой у тебя номер кстати?": true, "Дай уже свой номер": true, "Давай сюда номер": true, "Запиши мне свой номер": true, "Дай номер телефона плиз": true, "А номер, кстати?": true, "Дай телефончик": true,
		"Номер свой дай": true, "Свой номер скажи пожалуйста": true, "Ты мне номерок не дашь?": true, "Телефон свой оставь": true, "Рэй, номер телефона дай": true, "Номер сюда": true, "Номер свой давай сюда": true, "Номер дай мне": true, "А номер можно?": true,
		"А какой номер у тебя?": true, "А номер у тебя какой?": true, "Твой номер какой?": true, "Кинь номерок": true, "Можешь дать свой номер?": true, "Мне бы твой номер": true, "Давай обменяемся номерами": true, "Давай номерами обменяемся": true, "Как с тобой можно связаться?": true,
		"Дай номер такси": false, "Дай номер такси пожалуйста": false, "Дай номер Кайла": false, "Дай свой номер машины": false, "Дай свой номер машины кстати": false, "Номер машины дай": false, "Номер такси дай": false, "Его номер дай": false, "Дай его номер кстати": false, "Запиши мой номер кстати": false,
		"Этот номер запиши": false, "Номер запиши": false, "Свой номер не дам": false, "Номер кстати, хороший": false, "Сними номер, давай": false, "Сними номер, пожалуйста": false, "Давай снимем номер": false, "Дай номер мне снять": false, "Кинь телефон": false, "Давай сюда телефон": false, "Телефон давай сюда": false,
		"Мне бы твой номер машины": false, "Мне бы твой телефон позвонить": false, "Дай телефон сюда": false, "Дай телефон мне": false, "Твой телефон сюда": false, "Телефон свой сюда": false, "Телефон свой давай сюда": false,
		"Дай свой номер чтобы я позвонил": true, "Дай свой номер а то потеряемся": true, "Дай номер кстати чтоб не потеряться": true, "Кинь номерок вдруг пригодится": true, "Скажи свой номер если что": true, "Номер свой дай на случай чего": true, "Дай свой телефон чтобы я тебе позвонил": true,
		"Дай номер такси чтобы уехать": false, "Дай свой номер машины а то забуду": false, "Мне бы твой номер машины чтобы найти её": false, "Его номер дай чтобы я позвонил": false, "Дай номер Кайла а то потеряю": false, "Кинь телефон чтобы я позвонил": false, "Сними номер чтобы отдохнуть": false, "Дай телефон сюда а то разобью": false,
	} {
		orderMu.Lock()
		orderText = ""
		orderMu.Unlock()
		numAskMu.Lock()
		numAskAt = time.Time{}
		numAskMu.Unlock()
		notePlayerOrder(line)
		n.History = []Line{{Speaker: "player", Text: line, Time: time.Now()}}
		if got := playerAskedNumber() && numAskedOwn(n); got != own {
			t.Errorf("%q asks for their own number: %v", line, got)
		}
		if own && !numberTalkOK(n) {
			t.Errorf("GiveContactToPlayer not offered after %q", line)
		}
	}
	if n.History = []Line{{Speaker: "player", Text: "Дай свой номер машины", Time: time.Now()}}; numberTalkOK(n) {
		t.Error("GiveContactToPlayer offered after a request for a car's number")
	}
}

func Test_RUORD_35_ContactSaved(t *testing.T) {
	const answer = "Ну, номер, значит. Ладно, держи, а то потом скажешь, что Толли жмотничает. 985-8092, записывай, только не звони в три ночи."
	const run = "\nACTION: GiveContactToPlayer PARAMS: {\"number\": \"(305) 985-8092\"}"
	for _, c := range [][2]string{{"Ну я нормально. Дай свой номер кстати.", run}, {"Ну я нормально. Дай свой номер кстати.", ""}, {"Номер свой дай", ""}, {"Кинь номерок", ""}, {"Можешь дать свой номер?", ""}, {"Давай обменяемся номерами", ""}, {"А какой номер у тебя?", ""}, {"Дай свой номер чтобы я позвонил", ""}, {"Дай свой номер а то потеряемся", ""}} {
		ask, action := c[0], c[1]
		t.Run(ask+action, func(t *testing.T) {
			id := numPeople(t, "Ray Reyes")[0]
			t.Cleanup(func() { removeContact(npcSnapshot(id).Key); withNPC(id, func(n *NPC) { n.Phone = "" }) })
			if said := numTalk(t, id, ask, answer+action); said != answer {
				t.Errorf("said %q", said)
			}
			if !numSaved(id) {
				t.Fatal("no contact")
			}
			if got := phoneOf(id); action == "" && !regexp.MustCompile(`^\(\d{3}\) 985-8092$`).MatchString(got) {
				t.Errorf("number %s", got)
			}
		})
	}
}

func numStory(t *testing.T, protected bool) (lucia string, s *Snapshot) {
	t.Helper()
	numPeople(t)
	lucia = strings.Repeat("d", 31) + "1"
	s = snap(Ped{ID: lucia, Human: true, HP: 200, X: 2, MK: "ab01", Prot: protected, PC: numHash})
	s.Player.PC = numJason
	setWorld(s)
	observeNPCs(s)
	getNPC(lucia)
	t.Cleanup(func() {
		for _, k := range []string{"pc:D058819F", "pc:072B3FF4"} {
			removeContact(k)
			npcMu.Lock()
			delete(npcs, k)
			npcMu.Unlock()
		}
		phoneActMu.Lock()
		clear(phoneActLast)
		phoneActMu.Unlock()
	})
	numTalk(t, lucia, "Люси, дай свой телефон.", numLucia)
	if !numSaved(lucia) {
		t.Fatal("Lucia gave no number")
	}
	return lucia, s
}

func Test_PHONE_18_StoryCharacterIsAContact(t *testing.T) {
	numStory(t, true)
	if numListed("Lucia Caminos") != 1 {
		t.Fatalf("contacts: %+v", contacts())
	}
	saveNPCStore()
	saveRelations()
	npcMu.Lock()
	npcs, byEntity = map[string]*NPC{}, map[string]string{}
	npcMu.Unlock()
	loadNPCStore()
	loadRelations()
	setWorld(snap(Ped{ID: strings.Repeat("d", 31) + "1", Human: true, HP: 200, X: 2, MK: "ab02"}))
	observeNPCs(currentWorld())
	list := slices.DeleteFunc(contacts(), func(c Contact) bool { return c.Name != "Lucia Caminos" })
	if len(list) != 1 || list[0].VNID == "" || list[0].Label == "" {
		t.Fatalf("contacts after a restart: %+v", list)
	}
	n, err := contactKey("Lucia Caminos")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, near := nearPlayer(n); near || list[0].Nearby {
		t.Error("a stranger with Lucia's old entity counts as her")
	}
	mux := http.NewServeMux()
	phoneAPI(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/phone/threads/"+list[0].VNID, nil))
	if !strings.Contains(w.Body.String(), `"contact":"`+n.Key+`"`) {
		t.Errorf("the thread's contact: %s", w.Body)
	}
	if playerTexts("", "Привет", "test", true) == nil {
		t.Error("a text to nobody went to Lucia")
	}
	if err := playerTexts(list[0].VNID, "Привет", "test", true); err != nil {
		t.Error(err)
	}
	if err := playerTexts("Lucia Caminos", "Привет", "test", true); err != nil {
		t.Error(err)
	}
}

func Test_PHONE_18_LeadStaysThemselves(t *testing.T) {
	for name, protected := range map[string]bool{"protected": true, "not protected": false} {
		t.Run(name, func(t *testing.T) {
			withChain(t, "phone18")
			numStory(t, protected)
			personaWritten(t)
			for _, when := range []string{"before", "after"} {
				n := npcSnapshot(luciaKey)
				if !hasContact(luciaKey) || n.VNID != "" || n.PersistReason != "" || n.Name != "Lucia Caminos" || n.PrevName != "" {
					t.Errorf("%s a reload: contact %v, %+v", when, hasContact(luciaKey), n)
				}
				if numListed("Lucia Caminos") != 1 {
					t.Errorf("%s a reload, contacts: %+v", when, contacts())
				}
				reload(t, "phone18")
			}
		})
	}
}

func Test_PHONE_19_NotTheControlledCharacter(t *testing.T) {
	_, s := numStory(t, true)
	jason := Ped{ID: strings.Repeat("e", 31) + "1", Human: true, Male: true, HP: 200, X: 3, Prot: true, PC: numJason}
	both := snap(append(slices.Clone(s.Peds), jason)...)
	observeNPCs(both)
	getNPC(jason.ID)
	setContact(jason.ID)
	for _, c := range []struct {
		pc             int64
		listed, hidden string
	}{{numJason, "Lucia Caminos", "Jason Duval"}, {numHash, "Jason Duval", "Lucia Caminos"}} {
		w := *both
		w.Player.PC = c.pc
		setWorld(&w)
		if numListed(c.listed) != 1 || numListed(c.hidden) != 0 {
			t.Errorf("playing %s: %+v", c.hidden, contacts())
		}
		if playerTexts(c.hidden, "Привет", "test", true) == nil {
			t.Errorf("a text to %s was accepted while the player is them", c.hidden)
		}
	}
	w := *both
	w.Player.PC = numJason
	setWorld(&w)
	npcMu.Lock()
	npcs["vn:numtwin"] = &NPC{Key: "vn:numtwin", VNID: "vn-90210", Name: "Lucia Caminos", Persistent: true, LastSeen: time.Now()}
	npcMu.Unlock()
	t.Cleanup(func() { removeContact("vn:numtwin"); npcMu.Lock(); delete(npcs, "vn:numtwin"); npcMu.Unlock() })
	if n, err := contactKey("Lucia Caminos"); err != nil || n.Key != "pc:D058819F" {
		t.Errorf("Lucia's namesake without a number is taken for her: %+v, %v", n, err)
	}
	setContact("vn:numtwin")
	list := slices.DeleteFunc(contacts(), func(c Contact) bool { return c.Name != "Lucia Caminos" })
	if len(list) != 1 || list[0].VNID != "vn-90210" {
		t.Errorf("two people of one name: %+v", list)
	}
}

func Test_PHONE_20_NoMeetUps(t *testing.T) {
	numStory(t, true)
	n, err := contactKey("Lucia Caminos")
	if err != nil {
		t.Fatal(err)
	}
	bumpRelation(n.Key, "player", 60, 60, "test")
	acts := eligiblePhoneActionsIn(n, true)
	if len(acts) == 0 {
		t.Error("no phone action at all")
	}
	for _, a := range acts {
		if slices.Contains([]string{"MeetPlayer", "VisitPlayer", "PickUpPlayer", "GroupMeet"}, a.Name) {
			t.Errorf("%s is offered", a.Name)
		}
	}
	mux := http.NewServeMux()
	phoneAPI(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/phone/meetings", strings.NewReader(`{"contact":"Lucia Caminos","place":"here"}`)))
	if w.Code == http.StatusOK || pendingMeeting(n.Key) != nil {
		t.Errorf("a meeting was made: %d %s", w.Code, w.Body)
	}
	far := snap()
	far.Player.PC = numJason
	setWorld(far)
	if vn, err := gmText(true); err == nil {
		t.Errorf("the Game Master may pick Lucia: %q", vn)
	}
}
