package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type companionMenuGame struct {
	mu   sync.Mutex
	sent [][]string
}

var companionMenuReq = regexp.MustCompile(`^r\d+$`)

const companionMenuTheirs, companionMenuYours = "5:0,6:0", "1487329954:0,1574299245:0"

// newCompanionMenuGame has Ray Reyes follow the player and a game that has every animation and does whatever it is told.
func newCompanionMenuGame(t *testing.T, code string) (*companionMenuGame, NPC) {
	t.Helper()
	realNames(t)
	n := questTextCast(t, code)
	withNPC(n.Key, func(x *NPC) { x.Following, x.Age = true, 30 })
	have := paHave
	paMu.Lock()
	paHave = map[uint32]bool{}
	for _, a := range pairedList(defaultPairedAnims) {
		paHave[animHash(a.DictA)], paHave[animHash(a.DictB)] = true, true
	}
	paMu.Unlock()
	companionMenuReset()
	g, stop, stopped := &companionMenuGame{}, make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			case c := <-cmdCh:
				f := strings.Split(c, "\t")
				g.mu.Lock()
				g.sent = append(g.sent, f)
				g.mu.Unlock()
				if len(f) > 2 && companionMenuReq.MatchString(f[1]) {
					guns := companionMenuTheirs
					if f[2] == "player" {
						guns = companionMenuYours
					}
					deliverReply(f[1], []byte(`{"ok":true,"guns":"`+guns+`"}`))
				}
			}
		}
	}()
	t.Cleanup(func() {
		companionMenuDone(t)
		close(stop)
		<-stopped
		companionMenuReset()
		cmMu.Lock()
		delete(menuGunsShown, menuGive+n.ID)
		delete(menuGunsShown, menuTake+n.ID)
		cmMu.Unlock()
		forgetGivenAll(n.Key)
		paMu.Lock()
		paHave = have
		paMu.Unlock()
	})
	return g, npcSnapshot(n.Key)
}

func (g *companionMenuGame) wait(t *testing.T, what string, ok func(f []string) bool) []string {
	t.Helper()
	var hit []string
	eventually(t, what, 10*time.Second, func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		for _, f := range g.sent {
			if ok(f) {
				hit = f
				return true
			}
		}
		return false
	})
	return hit
}

// pick reports the player's pick and returns the page or the command that it leads to.
func (g *companionMenuGame) pick(t *testing.T, id, page, label string) []string {
	t.Helper()
	g.mu.Lock()
	g.sent = nil
	g.mu.Unlock()
	line, _ := json.Marshal(map[string]any{"t": "pmenu", "id": id, "page": page, "pick": label})
	onCompanionMenu(line)
	f := g.wait(t, page+" / "+label, func(f []string) bool {
		return f[0] == "PMPAGE" && f[2] != "" || f[0] == "PHAND" || f[0] == "HHOLD" || f[0] == "PAIR" || f[0] == "ACT" && f[1] == "bag_handover"
	})
	companionMenuDone(t)
	if f = slices.Clone(f); companionMenuReq.MatchString(f[1]) {
		f[1] = ""
	}
	return f
}

// companionMenuDone waits until the companion is through with the player's last pick.
func companionMenuDone(t *testing.T) {
	buf := make([]byte, 1<<20)
	eventually(t, "the end of the last pick", 30*time.Second, func() bool {
		return !strings.Contains(string(buf[:runtime.Stack(buf, true)]), "vicenet.menuDo")
	})
}

// companionMenuUnqueue empties the AI translator's queue of what the setup put there.
func companionMenuUnqueue() {
	i18nMu.Lock()
	clear(i18nQueue)
	i18nMu.Unlock()
}

func companionMenuHold(id string) {
	cmMu.Lock()
	cmHand = id
	cmMu.Unlock()
}

var companionMenuRu = []struct{ page, en, ru string }{
	{menuTop, "Give Item|Give...|Take...|Orders...|Social...", "Дать предмет|Дать...|Взять...|Приказы...|Общение..."},
	{menuSocial, "Handhold|Animations...|||Back", "Взять за руку|Анимации...|||Назад"},
	{menuSocial, "Let Go|Animations...|||Back", "Отпустить руку|Анимации...|||Назад"},
	{menuGives, "Give Weapon|Give Bag|||Back", "Дать оружие|Дать сумку|||Назад"},
	{menuTakes, "Take Weapon|Take Bag|||Back", "Взять оружие|Взять сумку|||Назад"},
	{"Anims", "Hugs...|Kisses...|Greetings...|Fun...|Back", "Объятия...|Поцелуи...|Приветствия...|Веселье...|Назад"},
	{"Hugs", "Hug|Supportive Hug|Playful Hug|Holding Hug|Back", "Объятие|Ободряющее объятие|Шутливое объятие|Крепкое объятие|Назад"},
	{"Kisses", "Kiss|Passionate Kiss|Long Kiss|Cheek Kiss|Back", "Поцелуй|Страстный поцелуй|Долгий поцелуй|Поцелуй в щёку|Назад"},
	{"Greetings", "Fist Bump|Long Fist Bump|Dap Up||Back", "Кулак о кулак|Кулак о кулак долго|Рукопожатие||Назад"},
	{"Fun", "Celebrate|Play Around|Playful Touch||Back", "Праздновать|Подурачиться|Игривое касание||Назад"},
	{menuGive, "Klose K17 MCD|Kozlov KZ-59|||Back", "Klose K17 MCD|Kozlov KZ-59|||Назад"},
	{menuTake, "Gun|Gun 2|||Back", "Gun|Gun 2|||Назад"},
}

// companionMenuFrom holds, for each page, the page and the English label that open it.
var companionMenuFrom = map[string][2]string{menuTop: {"", menuTop}, menuSocial: {menuTop, menuSocial}, "Anims": {menuSocial, menuAnimations}, menuGives: {menuTop, menuGives},
	menuTakes: {menuTop, menuTakes}, menuGive: {menuGives, menuGive}, menuTake: {menuTakes, menuTake},
	"Hugs": {"Anims", "Hugs"}, "Kisses": {"Anims", "Kisses"}, "Greetings": {"Anims", "Greetings"}, "Fun": {"Anims", "Fun"}}

func Test_MENU_1_PagesInTheLanguage(t *testing.T) {
	g, n := newCompanionMenuGame(t, "ru")
	companionMenuUnqueue()
	for _, code := range []string{"ru", "en"} {
		updateConfig(func(c *Config) { c.Language = code })
		for _, p := range companionMenuRu {
			companionMenuHold(map[bool]string{true: n.ID}[strings.Contains(p.en, menuFree)])
			from, want := companionMenuFrom[p.page], p.en
			if code == "ru" {
				want = p.ru
			}
			if f := g.pick(t, n.ID, from[0], from[1]); f[2] != p.page || f[3] != want {
				t.Errorf("%s: %q, want %q", code, f, want)
			}
		}
	}
	if q := queued(); len(q) != 0 {
		t.Errorf("queued for the AI translator: %q", q)
	}
}

func Test_MENU_2_RussianPickDoesWhatTheEnglishDoes(t *testing.T) {
	g, n := newCompanionMenuGame(t, "ru")
	for _, p := range companionMenuRu {
		ru := strings.Split(p.ru, "|")
		for i, en := range strings.Split(p.en, "|") {
			if en == "" {
				continue
			}
			var did [2][]string
			for j, label := range []string{en, ru[i]} {
				updateConfig(func(c *Config) { c.Language = []string{"en", "ru"}[j] })
				companionMenuHold("")
				if p.page == menuGive || p.page == menuTake {
					g.pick(t, n.ID, companionMenuFrom[p.page][0], p.page)
				}
				if did[j] = g.pick(t, n.ID, p.page, label); did[j][0] == "PMPAGE" {
					did[j] = did[j][:3]
				}
			}
			if a, b := fmt.Sprint(did[0]), fmt.Sprint(did[1]); a != b {
				t.Errorf("%s / %s does %s, %s does %s", p.page, en, a, ru[i], b)
			}
		}
	}
	for page, back := range map[string]string{menuGives: menuTop, menuTakes: menuTop, menuSocial: menuTop, menuAnim: menuSocial} {
		if f := g.pick(t, n.ID, page, "Назад"); f[2] != back {
			t.Errorf("Back of %s: %q", page, f)
		}
	}
	updateConfig(func(c *Config) { c.Language = "en" })
	if f := g.pick(t, n.ID, menuSocial, "Анимации"); f[2] != menuAnim {
		t.Errorf("a page still in Russian after the switch to English: %q", f)
	}
}

func Test_MENU_3_LabelsFitThePlugin(t *testing.T) {
	g, n := newCompanionMenuGame(t, "ru")
	for _, en := range []string{menuTop, menuOthers, aidPage} {
		if w := companionMenuWord(en + "..."); !strings.HasSuffix(w, "...") || len(w) > 39 {
			t.Errorf("first word %q has %d bytes", w, len(w))
		}
	}
	for _, p := range companionMenuRu {
		companionMenuHold(map[bool]string{true: n.ID}[strings.Contains(p.en, menuFree)])
		from, seen := companionMenuFrom[p.page], map[string]bool{}
		l := strings.Split(g.pick(t, n.ID, from[0], from[1])[3], "|")
		if len(l) != 5 {
			t.Errorf("%s: %q", p.page, l)
		}
		for _, s := range l {
			if s != "" && (len(s) > 39 || seen[s]) {
				t.Errorf("%s: %q has %d bytes, twice: %v", p.page, s, len(s), seen[s])
			}
			seen[s] = true
		}
	}
}

func Test_MENU_4_GunPages(t *testing.T) {
	g, n := newCompanionMenuGame(t, "ru")
	for _, c := range []struct{ from, page, ru, gun, dir, hash string }{
		{menuGives, menuGive, "Дать оружие", "Kozlov KZ-59", "give", "1574299245"},
		{menuTakes, menuTake, "Взять оружие", "Gun 2", "take", "6"},
	} {
		if f := g.pick(t, n.ID, c.from, c.ru); f[2] != c.page || !strings.Contains(f[3], c.gun+"|||Назад") {
			t.Errorf("the page: %q", f)
		}
		if f := g.pick(t, n.ID, c.page, c.gun); f[0] != "PHAND" || f[3] != c.dir || f[5] != c.hash {
			t.Errorf("%s: %q", c.gun, f)
		}
		if f := g.pick(t, n.ID, c.page, "Назад"); f[2] != c.from {
			t.Errorf("Back: %q", f)
		}
	}
}

func Test_MENU_5_FirstWordSent(t *testing.T) {
	g, n := newCompanionMenuGame(t, "ru")
	updateConfig(func(c *Config) { c.CompanionMenu, c.InteractMenu = true, true })
	stranger, wounded := pplPed("5", 2, true), pplPed("6", 3, true)
	stranger.Human, wounded.Human, wounded.Down = true, true, true
	w := *currentWorld()
	adrenaline := 1
	w.Player.Adr = &adrenaline
	w.Peds = append(slices.Clone(w.Peds), stranger, wounded)
	setWorld(&w)
	t.Cleanup(func() { aidTrack(nil) })
	for _, c := range []struct{ code, words string }{{"ru", "Компаньон...|Взаимодействие...|Реанимация..."}, {"en", "Companion...|Interact...|Revive..."}} {
		updateConfig(func(x *Config) { x.Language = c.code })
		syncCompanionMenu(currentWorld())
		want := n.ID + ",!" + wounded.ID + ",~" + stranger.ID + "|" + c.words
		g.wait(t, want, func(f []string) bool { return f[0] == "PMENU" && f[1] == want })
	}
	syncCompanionMenu(nil)
	g.wait(t, "nobody", func(f []string) bool { return f[0] == "PMENU" && f[1] == "" })
}

func Test_MENU_6_FirstWordPicked(t *testing.T) {
	g, n := newCompanionMenuGame(t, "ru")
	if f := g.pick(t, n.ID, "", "Компаньон..."); f[2] != menuTop || f[3] != companionMenuRu[0].ru {
		t.Errorf("%q", f)
	}
}

func Test_MENU_7_RefusalsInRussian(t *testing.T) {
	n := questTextCast(t, "ru")
	uiConnected(t)
	updateConfig(func(c *Config) { c.NoticeAction = "card" })
	companionMenuUnqueue()
	const gun = "Hawk & Little Morgan"
	for why, want := range map[string]string{
		"nothing in the hand":      "У вас в руке нет ничего, что можно отдать",
		"no gun in the hand":       "У вас нет оружия, чтобы отдать",
		"they have no gun":         "Рэй Рейес: нет оружия, которое можно отдать вам",
		sameGunWhy + ": " + gun:    "Рэй Рейес: уже есть " + gun,
		sameGunWhy:                 "Рэй Рейес: такое оружие уже есть",
		sameGunYouWhy + ": " + gun: "У вас уже есть " + gun,
		sameGunYouWhy:              "У вас уже есть такое оружие",
		onlyPistolWhy + ": " + gun: "Игра не даёт отдать единственный пистолет",
		gameSaysNo + ": " + gun:    "Игра сейчас не даёт передать " + gun,
		gameSaysNo + ": ":          "Игра сейчас не даёт передать это оружие",
		gameSaysNo:                 "Игра сейчас не даёт это передать",
		"a fight":                  "Не сейчас: Рэй Рейес занимается другим делом, или идёт бой",
		"in a vehicle":             "В машине нельзя",
		"too far":                  "Рэй Рейес слишком далеко",

		"the player carries no bag":            "У вас нет сумки, чтобы отдать",
		"they carry no bag":                    "Рэй Рейес: сумки нет",
		"the player already carries something": "Вы уже что-то несёте",
		"they already carry something":         "Рэй Рейес: руки уже заняты",

		"something new": "Рэй Рейес: сейчас не получилось",
	} {
		if got := questTextNotices(t, func() { menuSay(n, why) }); !strings.HasSuffix(got, "| "+want) {
			t.Errorf("%q shows %q, want %q", why, got, want)
		}
	}
	if q := queued(); len(q) != 0 {
		t.Errorf("queued for the AI translator: %q", q)
	}
}

func Test_MENU_9_BagNoticesInRussian(t *testing.T) {
	n := questTextCast(t, "ru")
	uiConnected(t)
	updateConfig(func(c *Config) { c.NoticeAction = "card" })
	t.Cleanup(func() { setBag(n.Key, nil) })
	companionMenuUnqueue()
	for items, holds := range map[string]string{
		`[]`:                                  "она пуста",
		`[{"h":"0A","q":1}]`:                  "в ней 1 вещь",
		`[{"h":"0A","q":2},{"h":"0B","q":3}]`: "вещей в ней 5",
	} {
		for _, c := range [][2]string{{"take", "Рэй Рейес несёт вашу сумку: "}, {"give", "Рэй Рейес отдаёт вам сумку: "}} {
			line := fmt.Sprintf(`{"t":"bag","id":%q,"dir":%q,"ok":true,"items":%s}`, n.ID, c[0], items)
			if got, want := questTextNotices(t, func() { onBagReply([]byte(line)) }), c[1]+holds; !strings.HasSuffix(got, "| "+want) {
				t.Errorf("%s %s shows %q, want %q", c[0], items, got, want)
			}
		}
	}
	if q := queued(); len(q) != 0 {
		t.Errorf("queued for the AI translator: %q", q)
	}
}

// menuStrangers adds an adult who is up and one who is down to the world, with the player carrying Zombix and Adrenaline.
func menuStrangers(t *testing.T) (up, down NPC) {
	t.Helper()
	a, b := pplPed("5", 2, true), pplPed("6", 3, true)
	w := *currentWorld()
	one := 1
	w.Player.Zbx, w.Player.Adr = &one, &one
	w.Peds = append(slices.Clone(w.Peds), a, b)
	setWorld(&w)
	observeNPCs(&w)
	for _, id := range []string{a.ID, b.ID} {
		getNPC(id)
		withNPC(id, func(n *NPC) { n.Name, n.Age, n.Following, n.Guard = "Ray Reyes", 30, false, false })
	}
	fallen := w
	fallen.Peds = slices.Clone(w.Peds)
	fallen.Peds[len(fallen.Peds)-1].Down = true
	setWorld(&fallen)
	aidTrack(&fallen)
	t.Cleanup(func() {
		aidMu.Lock()
		clear(aidWith)
		aidMu.Unlock()
	})
	return npcSnapshot(a.ID), npcSnapshot(b.ID)
}

// menuPickDoes reports the pick and returns what the player is shown, or the command the game gets.
func menuPickDoes(t *testing.T, g *companionMenuGame, id, page, label string) []string {
	t.Helper()
	dupMu.Lock()
	dupSeen, recentNotes = map[string]time.Time{}, nil
	dupMu.Unlock()
	g.mu.Lock()
	g.sent = nil
	g.mu.Unlock()
	line, _ := json.Marshal(map[string]any{"t": "pmenu", "id": id, "page": page, "pick": label})
	onCompanionMenu(line)
	f := slices.Clone(g.wait(t, page+" / "+label, func(f []string) bool {
		return f[0] == "PMPAGE" && f[2] != "" || slices.Contains([]string{"PHAND", "PAIR", "AID", "UI"}, f[0])
	}))
	companionMenuDone(t)
	return f
}

func Test_MENU_10_StrangersAndAidInRussian(t *testing.T) {
	g, n := newCompanionMenuGame(t, "ru")
	uiConnected(t)
	updateConfig(func(c *Config) { c.CompanionMenu, c.InteractMenu, c.AIOn, c.NoticeAction = true, true, false, "card" })
	up, down := menuStrangers(t)
	companionMenuUnqueue()
	for _, c := range []struct{ id, from, pick, page, en, ru string }{
		{up.ID, "", "Interact...", menuOthers, "Give Item|Follow Me|Get Contact|Zombix|Anims...", "Дать предмет|За мной|Взять номер|Зомбикс|Анимации..."},
		{n.ID, menuTop, "Give...", menuGives, "Give Weapon|Give Bag|Zombix||Back", "Дать оружие|Дать сумку|Зомбикс||Назад"},
		{down.ID, "", "Revive...", aidPage, "Adrenaline", "Адреналин"},
		{up.ID, menuOthers, "Anims...", menuAnim, "Hugs...|Kisses...|Greetings...|Fun...|Back", "Объятия...|Поцелуи...|Приветствия...|Веселье...|Назад"},
		{up.ID, menuAnim, "Hugs...", "Hugs", "Hug|Supportive Hug|Playful Hug|Holding Hug|Back", "Объятие|Ободряющее объятие|Шутливое объятие|Крепкое объятие|Назад"},
		{up.ID, menuAnim, "Kisses...", "Kisses", "Kiss|Passionate Kiss|Long Kiss|Cheek Kiss|Back", "Поцелуй|Страстный поцелуй|Долгий поцелуй|Поцелуй в щёку|Назад"},
		{up.ID, menuAnim, "Greetings...", "Greetings", "Fist Bump|Long Fist Bump|Dap Up||Back", "Кулак о кулак|Кулак о кулак долго|Рукопожатие||Назад"},
		{up.ID, menuAnim, "Fun...", "Fun", "Celebrate|Play Around|Playful Touch||Back", "Праздновать|Подурачиться|Игривое касание||Назад"},
	} {
		for code, want := range map[string]string{"en": c.en, "ru": c.ru} {
			updateConfig(func(x *Config) { x.Language = code })
			if f := menuPickDoes(t, g, c.id, c.from, companionMenuWord(c.pick)); f[0] != "PMPAGE" || f[2] != c.page || f[3] != want {
				t.Errorf("%s: %s / %s opens %q, want %q", code, c.from, c.pick, f, want)
			}
		}
		ru := strings.Split(c.ru, "|")
		for i, en := range strings.Split(c.en, "|") {
			if got := companionMenuPick(c.page, ru[i]); got != en {
				t.Errorf("%s / %s is read as %q", c.page, ru[i], got)
			}
			if en == "" || c.id == n.ID && en != aidZombix || en == menuFollow || en == menuContact {
				continue
			}
			var did [2]string
			for j, label := range []string{en, ru[i]} {
				updateConfig(func(x *Config) { x.Language = []string{"en", "ru"}[j] })
				f := menuPickDoes(t, g, c.id, c.page, label)
				if f[0] == "UI" {
					if j == 1 && f[3] != "Рэй Рейес не сможет ответить: ИИ ViceNet выключен" {
						t.Errorf("%s shows %q", label, f[3])
					}
					f = f[:1]
				} else if companionMenuReq.MatchString(f[1]) {
					f[1] = ""
				}
				did[j] = strings.Join(f[:min(len(f), 3)], " ")
				if f[0] == "AID" {
					did[j] = strings.Join(f, " ")
					aidMu.Lock()
					if w := aidWith[c.id]; w != nil {
						w.downAt = time.Now()
					}
					aidMu.Unlock()
				}
			}
			if did[0] != did[1] {
				t.Errorf("%s / %s does %q, %s does %q", c.page, en, did[0], ru[i], did[1])
			}
		}
	}
	if q := queued(); len(q) != 0 {
		t.Errorf("queued for the AI translator: %q", q)
	}
}

func Test_MENU_11_GestureInRussian(t *testing.T) {
	g, _ := newCompanionMenuGame(t, "ru")
	up, _ := menuStrangers(t)
	talkAI(t, func(string) string { return "Не здесь.\n\nVIBE: 1" })
	updateConfig(func(c *Config) { c.InteractMenu, c.AIOn, c.SubtitleMode, c.Subtitles = true, true, "all", true })
	t.Cleanup(func() { talkClear(t) })
	uiMu.Lock()
	subs = nil
	uiMu.Unlock()
	line, _ := json.Marshal(map[string]any{"t": "pmenu", "id": up.ID, "page": "Hugs", "pick": "Объятие"})
	onCompanionMenu(line)
	eventually(t, "the player's line", 10*time.Second, func() bool {
		uiMu.Lock()
		defer uiMu.Unlock()
		return slices.ContainsFunc(subs, func(s subtitle) bool { return s.text == "Я тебя обнимаю" })
	})
	eventually(t, "the gesture asked for", 10*time.Second, func() bool { return menuAskedNow(up.ID) })
	if said, _ := lastPlayerLineTo(up.ID); said != "*I hug you*" {
		t.Errorf("compared: %q", said)
	}
	eventually(t, "the answer", 20*time.Second, func() bool {
		l := lastDLines(1)
		return len(l) == 1 && l[0].SpeakerID == up.ID
	})
	g.mu.Lock()
	if slices.ContainsFunc(g.sent, func(f []string) bool { return f[0] == "PAIR" }) {
		t.Error("the refused hug plays")
	}
	g.mu.Unlock()
	for reply, want := range map[string]string{
		"Не здесь.": "", "Отстань.": "", "Убери руки.": "", "Руки прочь!": "", "Я на работе.": "", "*отталкивает тебя* Эй.": "", "*качает головой* Нет уж.": "", "Не надо.": "", "Не надо так.": "", "Не надо этого.": "", "Не надо меня целовать.": "", "Не так быстро!": "", "Не так!": "", "Что ты делаешь?": "", "*дернулась* Эй.": "", "*морщится* Эй.": "", "*поморщившись* Фу.": "", "*морщу нос*": "", "*плечи напряглись*": "", "*всё тело вздрогнуло*": "", "*отвращённо* Фу.": "", "*поджала губки*": "", "Не надо так делать.": "", "Не надо — мы не одни.": "", "*отвернувшись* Фу.": "", "*дёрнувшись* Фу.": "",
		"Иди сюда.": "hug", "*обнимает* Не надо слов.": "hug", "Ммм, не так уж и плохо.": "hug", "*обнимает* А что ты делаешь сегодня вечером?": "hug", "*улыбается, вокруг глаз морщинки*": "hug", "*обнимает в ответ* Я скучаю по тебе.": "hug", "Здесь так хорошо.": "hug", "Всё не так, как я думала, а даже лучше.": "hug", "Не надо меня отпускать.": "hug", "Хорошо, что ты здесь, а не там.": "hug",
	} {
		if got := menuAskTaken("*I hug you*", reply, 1); got != want {
			t.Errorf("%q takes %q, want %q", reply, got, want)
		}
	}
}

func Test_MENU_3_EveryPageOnFootAndInACar(t *testing.T) {
	questTextCast(t, "ru")
	all := func(string) bool { return true }
	for _, page := range []string{menuTop, menuSocial, menuOrders, menuActivities, menuVehicles, menuDriving, menuOthers, aidPage, menuGives, menuTakes, menuAnim, "Hugs", "Kisses", "Greetings", "Fun", menuDance} {
		for _, who := range [][2]bool{{true, false}, {true, true}, {false, false}} {
			foot := menuPage(page, who[0], who[1], all)
			for _, l := range [][]string{foot, menuCarPageFor(page, foot)} {
				if l == nil {
					continue
				}
				shown, seen := strings.Split(companionMenuLabels(page, l), "|"), map[string]bool{}
				for i, s := range shown {
					if l[i] == "" {
						continue
					}
					if s == l[i] || len(s) > 39 || seen[s] {
						t.Errorf("%s: %q shows as %q (%d bytes, twice: %v)", page, l[i], s, len(s), seen[s])
					}
					if got := companionMenuPick(page, s); got != l[i] {
						t.Errorf("%s: %q is read as %q, want %q", page, s, got, l[i])
					}
					seen[s] = true
				}
			}
		}
	}
}

func Test_MENU_13_MENU_14_OrdersPagesOpenAndGoBack(t *testing.T) {
	g, n := newCompanionMenuGame(t, "ru")
	companionMenuUnqueue()
	for _, car := range []bool{false, true} {
		w := *currentWorld()
		w.Player.Veh = car
		setWorld(&w)
		activities := "Пообщайся с людьми|Займись своим|Придумай план|Позови друга|Назад"
		if car {
			activities = "||Придумай план|Позови друга|Назад"
		}
		for _, c := range [][4]string{
			{menuTop, "Приказы...", menuOrders, "Занятия...|Машины...|Вождение...|Вернись ко мне|Назад"},
			{menuOrders, "Занятия...", menuActivities, activities},
			{menuActivities, "Назад", menuOrders, ""},
			{menuOrders, "Машины...", menuVehicles, "Пригони мою машину|Закажи мою машину|Машина на продажу||Назад"},
			{menuVehicles, "Назад", menuOrders, ""},
			{menuOrders, "Вождение...", menuDriving, "Следуй на машине|Садись за руль|||Назад"},
			{menuDriving, "Назад", menuOrders, ""},
			{menuOrders, "Назад", menuTop, ""},
		} {
			if f := g.pick(t, n.ID, c[0], c[1]); f[2] != c[2] || c[3] != "" && f[3] != c[3] {
				t.Errorf("in a car %v: %s / %s opens %q, want %s %q", car, c[0], c[1], f, c[2], c[3])
			}
		}
	}
	if q := queued(); len(q) != 0 {
		t.Errorf("queued for the AI translator: %q", q)
	}
}

func Test_MENU_15_GunAndBagFromASeat(t *testing.T) {
	g, n := newCompanionMenuGame(t, "ru")
	uiConnected(t)
	updateConfig(func(c *Config) { c.NoticeAction = "card" })
	t.Cleanup(func() {
		bagQueueMu.Lock()
		clear(bagQueue)
		bagQueueMu.Unlock()
	})
	w := *currentWorld()
	w.Player.Veh = true
	setWorld(&w)
	worldMu.Lock()
	moved := lastGTMove
	lastGTMove = time.Now()
	worldMu.Unlock()
	t.Cleanup(func() {
		worldMu.Lock()
		lastGTMove = moved
		worldMu.Unlock()
	})
	companionMenuUnqueue()
	if f := g.pick(t, n.ID, menuTakes, "Взять оружие"); f[2] != menuTake || !strings.Contains(f[3], "Gun 2|||Назад") {
		t.Errorf("the gun page: %q", f)
	}
	line, _ := json.Marshal(map[string]any{"t": "pmenu", "id": n.ID, "page": menuTake, "pick": "Gun 2"})
	onCompanionMenu(line)
	g.wait(t, "the gun straight across", func(f []string) bool { return f[0] == "ACT" && f[1] == "drop_weapon" && f[len(f)-1] == "6" })
	line, _ = json.Marshal(map[string]any{"t": "pmenu", "id": n.ID, "page": menuTakes, "pick": "Взять сумку"})
	onCompanionMenu(line)
	g.wait(t, "the notice in Russian", func(f []string) bool {
		return f[0] == "UI" && len(f) > 3 && f[3] == "Рэй Рейес отдаст вам сумку, когда вы выйдете из машины"
	})
	companionMenuDone(t)
	w.Player.Veh = false
	setWorld(&w)
	worldMu.Lock()
	lastSnapAt, lastGTMove = time.Now(), time.Now()
	worldMu.Unlock()
	bagQueueTick(&w)
	g.wait(t, "the bag once both are out", func(f []string) bool { return f[0] == "ACT" && f[1] == "bag_handover" })
	if q := queued(); len(q) != 0 {
		t.Errorf("queued for the AI translator: %q", q)
	}
}

// menuDottedWorld is menuStrangers with n still a companion and a game that has the couple dances.
func menuDottedWorld(t *testing.T, n NPC) (up, down NPC) {
	t.Helper()
	up, down = menuStrangers(t)
	withNPC(n.Key, func(x *NPC) { x.Following = true })
	paMu.Lock()
	for _, l := range coupleDances {
		a := l[0].anim("")
		paHave[animHash(a.DictA)], paHave[animHash(a.DictB)] = true, true
	}
	paMu.Unlock()
	return up, down
}

func Test_MENU_17_ButtonsThatOpenAPageEndInDots(t *testing.T) {
	g, n := newCompanionMenuGame(t, "ru")
	updateConfig(func(c *Config) { c.CompanionMenu, c.InteractMenu = true, true })
	up, _ := menuDottedWorld(t, n)
	companionMenuUnqueue()
	for _, c := range []struct{ id, from, pick, en, ru string }{
		{n.ID, "", menuTop, "Give Item|Give...|Take...|Orders...|Social...", "Дать предмет|Дать...|Взять...|Приказы...|Общение..."},
		{up.ID, "", menuOthers, "Give Item|Follow Me|Get Contact|Zombix|Anims...", "Дать предмет|За мной|Взять номер|Зомбикс|Анимации..."},
		{n.ID, menuTop, menuOrders, "Activities...|Vehicles...|Driving...|Come Back to Me|Back", "Занятия...|Машины...|Вождение...|Вернись ко мне|Назад"},
		{n.ID, menuTop, menuSocial, "Handhold|Animations...|||Back", "Взять за руку|Анимации...|||Назад"},
		{up.ID, menuOthers, menuAnim, "Hugs...|Kisses...|Greetings...|Fun...|Back", "Объятия...|Поцелуи...|Приветствия...|Веселье...|Назад"},
		{up.ID, menuAnim, "Fun", "Celebrate|Play Around|Playful Touch|Dance...|Back", "Праздновать|Подурачиться|Игривое касание|Танец...|Назад"},
	} {
		for code, want := range map[string]string{"en": c.en, "ru": c.ru} {
			updateConfig(func(x *Config) { x.Language = code })
			if f := menuPickDoes(t, g, c.id, c.from, c.pick); f[3] != want {
				t.Errorf("%s: %s / %s shows %q, want %q", code, c.from, c.pick, f[3], want)
			}
		}
	}
	if q := queued(); len(q) != 0 {
		t.Errorf("queued for the AI translator: %q", q)
	}
}

func Test_MENU_18_ADottedButtonOpensItsPage(t *testing.T) {
	g, n := newCompanionMenuGame(t, "ru")
	updateConfig(func(c *Config) { c.CompanionMenu, c.InteractMenu = true, true })
	up, down := menuDottedWorld(t, n)
	for _, c := range []struct{ id, from, en, ru, page string }{
		{n.ID, "", "Companion...", "Компаньон...", menuTop},
		{up.ID, "", "Interact...", "Взаимодействие...", menuOthers},
		{down.ID, "", "Revive...", "Реанимация...", aidPage},
		{n.ID, menuTop, "Give...", "Дать...", menuGives},
		{n.ID, menuTop, "Take...", "Взять...", menuTakes},
		{n.ID, menuTop, "Orders...", "Приказы...", menuOrders},
		{n.ID, menuTop, "Social...", "Общение...", menuSocial},
		{n.ID, menuOrders, "Activities...", "Занятия...", menuActivities},
		{n.ID, menuOrders, "Vehicles...", "Машины...", menuVehicles},
		{n.ID, menuOrders, "Driving...", "Вождение...", menuDriving},
		{n.ID, menuSocial, "Animations...", "Анимации...", menuAnim},
		{up.ID, menuOthers, "Anims...", "Анимации...", menuAnim},
		{up.ID, menuAnim, "Hugs...", "Объятия...", "Hugs"},
		{up.ID, menuAnim, "Kisses...", "Поцелуи...", "Kisses"},
		{up.ID, menuAnim, "Greetings...", "Приветствия...", "Greetings"},
		{up.ID, menuAnim, "Fun...", "Веселье...", "Fun"},
		{up.ID, "Fun", "Dance...", "Танец...", menuDance},
	} {
		for code, label := range map[string]string{"en": c.en, "ru": c.ru} {
			updateConfig(func(x *Config) { x.Language = code })
			if f := menuPickDoes(t, g, c.id, c.from, label); f[0] != "PMPAGE" || f[2] != c.page {
				t.Errorf("%s: %s / %s opens %q, want %q", code, c.from, label, f, c.page)
			}
		}
	}
}
