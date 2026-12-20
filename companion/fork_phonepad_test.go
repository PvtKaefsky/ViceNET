package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const (
	vkSquare = 0xC5
	vkCircle = 0xC4
	vkDUp    = 0xCB
	vkDDown  = 0xCC
	vkDRight = 0xCE
)

var phoneSeed = 0x7000

func phoneContacts(t *testing.T, n int) []string {
	t.Helper()
	var keys []string
	var peds []Ped
	for i := 0; i < n; i++ {
		phoneSeed++
		peds = append(peds, Ped{ID: fmt.Sprintf("%032x", phoneSeed), Human: true, HP: 200, X: float64(2 + i), Male: i%2 == 0})
	}
	s := snap(peds...)
	setWorld(s)
	observeNPCs(s)
	for i, p := range peds {
		vn, err := persistNPC(p.ID, "test")
		if err != nil {
			t.Fatal(err)
		}
		setContact(p.ID)
		key := "vn:" + vn
		appendMsg(key, PhoneMsg{From: "npc", Text: fmt.Sprintf("hello %d", i), Time: time.Now().Add(time.Duration(-i) * time.Minute), Read: true})
		keys = append(keys, key)
		id := p.ID
		t.Cleanup(func() {
			_ = removeContact(key)
			npcMu.Lock()
			delete(npcs, key)
			delete(byEntity, id)
			npcMu.Unlock()
		})
	}
	return keys
}

func withPhone(t *testing.T, native bool) {
	t.Helper()
	old := C().GamePhone
	appMu.Lock()
	oldApp := appPhone
	appPhone = native
	appMu.Unlock()
	updateConfig(func(c *Config) { c.GamePhone = native })
	t.Cleanup(func() {
		closeMenu()
		appMu.Lock()
		appPhone = oldApp
		appMu.Unlock()
		updateConfig(func(c *Config) { c.GamePhone = old })
	})
	openPhone()
}

func phoneScreen(native bool) string {
	out := render()
	if native {
		uiMu.Lock()
		defer uiMu.Unlock()
		return phoneView
	}
	return out
}

func phonePage() (page, int) {
	uiMu.Lock()
	defer uiMu.Unlock()
	return cur(), cursor[pgPhone]
}

func press(vk int) {
	pad(vk, true)
	pad(vk, false)
}

func eachVersion(t *testing.T, f func(t *testing.T, native bool)) {
	for _, native := range []bool{true, false} {
		t.Run(map[bool]string{true: "native", false: "standalone"}[native], func(t *testing.T) {
			withPhone(t, native)
			f(t, native)
		})
	}
}

func Test_PHONE_1_ContactListByController(t *testing.T) {
	phoneContacts(t, 3)
	eachVersion(t, func(t *testing.T, native bool) {
		uiMu.Lock()
		cursor[pgPhone] = 0
		uiMu.Unlock()
		press(vkDDown)
		if p, c := phonePage(); p != pgPhone || c != 1 {
			t.Fatalf("after Down: page %v cursor %d", p, c)
		}
		uiMu.Lock()
		want := phoneRows[1].Key
		uiMu.Unlock()
		press(vkCross)
		uiMu.Lock()
		p, k := cur(), phoneKey
		uiMu.Unlock()
		if p != pgThread || k != want {
			t.Fatalf("after Cross: page %v thread %q, want %q", p, k, want)
		}
		press(vkCircle)
		if p, _ := phonePage(); p != pgPhone || !phoneShown() {
			t.Fatalf("after Circle: page %v", p)
		}
	})
}

func Test_PHONE_2_SquareRemovesContact(t *testing.T) {
	keys := phoneContacts(t, 2)
	eachVersion(t, func(t *testing.T, native bool) {
		key := keys[map[bool]int{true: 0, false: 1}[native]]
		rows := phoneList()
		uiMu.Lock()
		phoneRows = rows
		for i, r := range rows {
			if r.Key == key {
				cursor[pgPhone] = i
			}
		}
		uiMu.Unlock()
		press(vkSquare)
		if !hasContact(key) {
			t.Fatal("one Square removed the contact")
		}
		press(vkSquare)
		if hasContact(key) {
			t.Fatal("two Squares kept the contact")
		}
	})
}

func Test_PHONE_3_L1ScrollsUp(t *testing.T) {
	keys := phoneContacts(t, 1)
	for i := 0; i < 30; i++ {
		appendMsg(keys[0], PhoneMsg{From: "npc", Text: fmt.Sprintf("line %d", i), Time: time.Now(), Read: true})
	}
	eachVersion(t, func(t *testing.T, native bool) {
		openThread(keys[0])
		press(vkL1)
		uiMu.Lock()
		s := phoneScroll
		uiMu.Unlock()
		if s != 1 {
			t.Fatalf("L1: scroll %d, want 1", s)
		}
		press(vkR1)
		uiMu.Lock()
		s = phoneScroll
		uiMu.Unlock()
		if s != 0 {
			t.Fatalf("R1: scroll %d, want 0", s)
		}
	})
}

func Test_PHONE_4_DPadRightOpensGroup(t *testing.T) {
	keys := phoneContacts(t, 2)
	g, err := createGroup("crew", keys)
	if err != nil {
		t.Fatal(err)
	}
	eachVersion(t, func(t *testing.T, native bool) {
		rows := phoneList()
		i := -1
		for j, r := range rows {
			if r.Key == groupPrefix+g.ID {
				i = j
			}
		}
		uiMu.Lock()
		phoneRows, cursor[pgPhone] = rows, i
		uiMu.Unlock()
		press(vkDRight)
		uiMu.Lock()
		p, id := cur(), grpEditID
		uiMu.Unlock()
		if p != pgGroup || id != g.ID {
			t.Fatalf("page %v group %q, want the group's settings", p, id)
		}
	})
}

func Test_PHONE_12_RussianStampsUse24Hours(t *testing.T) {
	withLanguage(t, "ru", nil)
	now := time.Date(2026, 6, 12, 23, 30, 0, 0, time.UTC)
	today := msgStamp(PhoneMsg{GameAt: time.Date(2026, 6, 12, 10, 4, 0, 0, time.UTC)}, now)
	before := msgStamp(PhoneMsg{GameAt: time.Date(2026, 6, 10, 15, 4, 0, 0, time.UTC)}, now)
	if got := tr(today); got != "Сегодня, 10:04" {
		t.Fatalf("today: %q", got)
	}
	if got := tr(before); got != "Среда, 15:04" {
		t.Fatalf("two days ago: %q", got)
	}
	for _, s := range []string{today, before} {
		if strings.Contains(s, "AM") || strings.Contains(s, "PM") {
			t.Fatalf("12-hour stamp %q", s)
		}
	}
	if got := hudText(today); got != "Сегодня, 10:04" {
		t.Fatalf("hudText: %q", got)
	}
}

func Test_PHONE_13_FixedRowsInRussian(t *testing.T) {
	withLanguage(t, "ru", nil)
	keys := phoneContacts(t, 2)
	appendMsg(keys[0], PhoneMsg{From: "npc", Text: "see you", Action: "MeetPlayer: Ocean Beach", Time: time.Now(), Read: true})
	appendMsg(keys[1], PhoneMsg{From: "player", Text: "on my way", Time: time.Now(), Read: true})
	want := []string{"+ Новая группа", "+ Контакт по номеру", "Вы: on my way"}
	eachVersion(t, func(t *testing.T, native bool) {
		rows := phoneList()
		uiMu.Lock()
		phoneRows = rows
		for i, r := range rows {
			if r.Key == keys[1] {
				cursor[pgPhone] = i
			}
		}
		uiMu.Unlock()
		screen := phoneScreen(native)
		uiMu.Lock()
		cursor[pgPhone] = len(phoneRows) - 1
		uiMu.Unlock()
		screen += phoneScreen(native)
		for _, w := range want {
			if !strings.Contains(screen, w) {
				t.Errorf("list: no %q", w)
			}
		}
		openThread(keys[0])
		screen = phoneScreen(native)
		for _, w := range []string{"Встреча: Ocean Beach", "Сообщение"} {
			if !strings.Contains(screen, w) {
				t.Errorf("conversation: no %q", w)
			}
		}
		openGroupEdit("")
		if screen = phoneScreen(native); !strings.Contains(screen, "(введите имя)") {
			t.Errorf("group page: no name placeholder")
		}
		uiMu.Lock()
		stack = []page{pgPhone, pgAddNum}
		addNum, addNumMsg, addNumMsgUntil = nil, "Save failed", time.Now().Add(time.Minute)
		uiMu.Unlock()
		screen = phoneScreen(native)
		for _, w := range []string{"Номер телефона", "Не удалось сохранить"} {
			if !strings.Contains(screen, w) {
				t.Errorf("add-number page: no %q", w)
			}
		}
		uiMu.Lock()
		addNumMsg = "Saved: Mike 5551234567"
		uiMu.Unlock()
		if screen = phoneScreen(native); !strings.Contains(screen, "Сохранено: Mike 5551234567") {
			t.Errorf("add-number page: no saved note")
		}
	})
}

func Test_PHONE_14_SubtitleInRussian(t *testing.T) {
	withLanguage(t, "ru", nil)
	c := Contact{Key: "vn:x", Name: "Mike", Label: "Bartender", Level: "met once"}
	if got := phoneSub(c); got != "Бармен - виделись однажды" {
		t.Fatalf("subtitle %q", got)
	}
	if c.Level != "met once" {
		t.Fatal("the stored level changed")
	}
	eachVersion(t, func(t *testing.T, native bool) {
		uiMu.Lock()
		stack, phoneRows, cursor[pgPhone] = []page{pgPhone}, []Contact{c}, 0
		uiMu.Unlock()
		if screen := phoneScreen(native); !strings.Contains(screen, "Бармен - виделись однажды") {
			t.Fatalf("screen has no Russian subtitle")
		}
	})
}

func Test_PHONE_15_NativeMarksTyping(t *testing.T) {
	uiMu.Lock()
	defer uiMu.Unlock()
	old := stack
	defer func() { stack = old }()
	stack, phoneRows = []page{pgPhone}, []Contact{{Key: "vn:t", Name: "Ana", Typing: true}, {Key: "vn:u", Name: "Bo"}}
	items := strings.Split(phoneViewLocked(time.Now()), "\x1D")
	for i, want := range []string{"1", "0"} {
		f := strings.Split(items[1+i], "\x1F")
		if len(f) < 7 || f[6] != want {
			t.Fatalf("contact item %q: field 7 is not %s", items[1+i], want)
		}
	}
}

func Test_PHONE_16_TileKeepsOpenPhone(t *testing.T) {
	keys := phoneContacts(t, 1)
	withPhone(t, true)
	openThread(keys[0])
	openPhoneFrom(true)
	uiMu.Lock()
	p, k := cur(), phoneKey
	uiMu.Unlock()
	if p != pgThread || k != keys[0] {
		t.Fatalf("page %v thread %q after the tile", p, k)
	}
}

func Test_PHONE_17_HintsNameControllerButtons(t *testing.T) {
	handleGameLine([]byte(`{"t":"app_bridge","kit":true,"phone":true,"hud":true,"aud":false,"pad":true}`))
	t.Cleanup(func() {
		handleGameLine([]byte(`{"t":"app_bridge","kit":true,"phone":true,"hud":true,"aud":false,"pad":false}`))
	})
	phoneContacts(t, 1)
	eachVersion(t, func(t *testing.T, native bool) {
		screen := phoneScreen(native)
		if !strings.Contains(screen, "Cross") || !strings.Contains(screen, "Circle") {
			t.Fatal("the hint names no controller buttons")
		}
		for _, key := range []string{"Enter", "Backspace", "Del:", "Del "} {
			if strings.Contains(screen, key) {
				t.Fatalf("the hint names %q", key)
			}
		}
	})
}

func Test_PHONE_PhoneControlsOff(t *testing.T) {
	phoneContacts(t, 1)
	drainCmds()
	withPhone(t, false)
	if got := sentCmd(t, "PHONECTL"); len(got) < 2 || got[1] != "1" {
		t.Fatalf("PHONECTL on open: %q", got)
	}
	closeMenu()
	if got := sentCmd(t, "PHONECTL"); len(got) < 2 || got[1] != "0" {
		t.Fatalf("PHONECTL on close: %q", got)
	}
}

func Test_PAUSE_1_LabelInRussian(t *testing.T) {
	withLanguage(t, "ru", nil)
	drainCmds()
	sendGameSettings()
	if got := sentCmd(t, "PAUSELABEL"); len(got) < 2 || got[1] != "Настройки ViceNet" {
		t.Fatalf("PAUSELABEL %q", got)
	}
	want := []string{"Выбрать", "Выход", "Назад", forkRu["On"], forkRu["Off"]}
	if got := sentCmd(t, "KITWORDS"); len(got) < 2 || got[1] != strings.Join(want, "\x1F") {
		t.Fatalf("KITWORDS %q", got)
	}
}

func Test_PAUSE_2_LabelInEnglish(t *testing.T) {
	withLanguage(t, "en", nil)
	drainCmds()
	sendGameSettings()
	if got := sentCmd(t, "PAUSELABEL"); len(got) < 2 || got[1] != "ViceNet Settings" {
		t.Fatalf("PAUSELABEL %q", got)
	}
}

func Test_PAUSE_3_ToastsInRussian(t *testing.T) {
	withLanguage(t, "ru", nil)
	for _, s := range []string{"ViceNet AI on", "ViceNet AI off: no AI calls until you switch it back on"} {
		if got := tr(s); got == s || got != forkRu[s] {
			t.Errorf("toast %q shows %q", s, got)
		}
	}
	if q := queued(); len(q) > 0 {
		t.Fatalf("queued for the AI translator: %q", q)
	}
}

func Test_PAUSE_4_PhoneRowNamesBoundKey(t *testing.T) {
	withLanguage(t, "ru", nil)
	withKeys(t, func(c *Config) { c.KeyPhone = 0x72 })
	for _, r := range gsRows {
		if r.Key != "game_phone" {
			continue
		}
		got := gsLocal(r).Desc
		if !strings.Contains(got, "F3") || got == r.Desc || !strings.Contains(got, "телефон") {
			t.Fatalf("game_phone description %q", got)
		}
		return
	}
	t.Fatal("no game_phone row")
}

func TestPhoneStatePutAway(t *testing.T) {
	if got := phoneState(false, true); strings.Contains(got, "VISE") || !strings.Contains(got, "put away") {
		t.Errorf("phone away with the HUD drawn: %q", got)
	}
	if got := phoneState(false, false); !strings.Contains(got, "VISE") {
		t.Errorf("no HUD: %q", got)
	}
	if got := phoneState(true, true); got != "ready" {
		t.Errorf("phone up: %q", got)
	}
	appMu.Lock()
	oldKit, oldPhone, oldSeen := appKit, appPhone, appSeen
	appMu.Unlock()
	oldHUD := hudInGame.Load()
	t.Cleanup(func() {
		appMu.Lock()
		appKit, appPhone, appSeen = oldKit, oldPhone, oldSeen
		appMu.Unlock()
		hudInGame.Store(oldHUD)
	})
	handleGameLine([]byte(`{"t":"app_bridge","kit":true,"phone":false,"hud":true,"aud":false}`))
	if s := appStatus(); s["phone"] != false || s["hud"] != true {
		t.Errorf("GET /api/apps: %v", s)
	}
}

func TestGroupMembersNotQueued(t *testing.T) {
	withLanguage(t, "ru", nil)
	resetTmplCache(t)
	if got := hudText("You, Tony, Maria"); got != "Вы, Tony, Maria" {
		t.Fatalf("%q", got)
	}
	c := Contact{Key: "vn:x", Name: "Mike", Label: "Tony's cousin", Level: "met once"}
	phoneSub(c)
	pvLocal([]string{"e\x1FTony is running late and driving over."})
	if q := queued(); len(q) != 0 {
		t.Fatalf("queued for the AI translator: %q", q)
	}
}

func TestPhoneControlsBackAfterFormOverPhone(t *testing.T) {
	phoneContacts(t, 1)
	drainCmds()
	withPhone(t, false)
	sentCmd(t, "PHONECTL")
	uiMu.Lock()
	stack = []page{pgForm}
	uiMu.Unlock()
	closeMenu()
	if got := sentCmd(t, "PHONECTL"); len(got) < 2 || got[1] != "0" {
		t.Fatalf("PHONECTL after a form replaced the phone: %q", got)
	}
}
