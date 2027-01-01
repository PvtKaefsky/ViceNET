package main

import (
	"math"
	"testing"
	"time"
)

func Test_RUORD_105_DriverWords(t *testing.T) {
	for want, lines := range map[string][]string{
		"FloorIt":      {"Газу!", "Жми!"},
		"DriveFaster":  {"Гони давай, жми на газ", "Езжай быстрее"},
		"DriveSlower":  {"Помедленнее", "Не гони так", "Сбавь скорость"},
		"PullOver":     {"Останови здесь", "Притормози тут"},
		"CruiseAround": {"Просто покатаемся", "Давай покатаемся по городу"},
	} {
		for _, l := range lines {
			if got := wheelAsked(l, ""); got != want {
				t.Errorf("%q: %q, want %q", l, got, want)
			}
		}
	}
	for l, not := range map[string]string{
		"Не гони": "FloorIt", "Выключи газ": "FloorIt", "Не надо быстрее": "DriveFaster", "Говори быстрее": "DriveFaster",
		"Говори помедленнее": "DriveSlower", "Не останавливайся": "PullOver", "Останови его": "PullOver", "Мы вчера покатались": "CruiseAround",
	} {
		if got := wheelAsked(l, ""); got == not {
			t.Errorf("%q: %q", l, got)
		}
	}
	if !saysSo(holdRoam, "Просто покатаемся") {
		t.Error("a cruise ends no FloorIt")
	}
}

func Test_RUORD_106_LightWords(t *testing.T) {
	for l, want := range map[string]string{"Езжай на красный": "IgnoreLights", "Не стой на светофорах": "IgnoreLights", "Соблюдай светофоры": "ObeyLights", "Стой на красный": "ObeyLights"} {
		if got := lightsAsked(l); got != want {
			t.Errorf("%q: %q, want %q", l, got, want)
		}
	}
	if got := lightsAsked("Не езжай на красный"); got == "IgnoreLights" {
		t.Errorf("run: %q", got)
	}
	if got := lightsAsked("Не соблюдай светофоры"); got == "ObeyLights" {
		t.Errorf("obey: %q", got)
	}
}

func Test_RUORD_107_WheelWords(t *testing.T) {
	for _, l := range []string{"Садись за руль моей машины", "Поведёшь ты"} {
		if !driveMineAsked(l, "") {
			t.Errorf("%q asks nobody to drive", l)
		}
	}
	for _, l := range []string{"Дай я поведу", "Пусти меня за руль"} {
		if !swapSaid(l) || !wheelWanted("vn:ru107", l) {
			t.Errorf("%q asks for no wheel", l)
		}
	}
	refused := func(l string) bool {
		return wheelNoRe.MatchString(l) || askNotRe.MatchString(l) || offWheelRe.MatchString(l)
	}
	for _, l := range []string{"Не хочу за руль", "Уступи мне руль"} {
		if !refused(l) {
			t.Errorf("%q is not taken off the wheel", l)
		}
	}
	if refused("Садись за руль") || !driveMineAsked("Садись за руль", "") {
		t.Error("Садись за руль")
	}
	if driveMineAsked("Не садись за руль", "") {
		t.Error("Не садись за руль asks to drive")
	}
	if swapSaid("Дай мне номер") || wheelWanted("vn:ru107", "Дай мне номер") {
		t.Error("Дай мне номер asks for the wheel")
	}
}

func Test_RUORD_108_CarShops(t *testing.T) {
	for l, want := range map[string]string{
		"Поехали в автосервис": "mechanic", "Надо починить машину": "mechanic", "Надо перекрасить машину": "pay 'n' spray",
		"Почини мне телефон": "", "Я перекрасил волосы": "",
	} {
		if got := shopAsked(l); got != want {
			t.Errorf("%q: %q, want %q", l, got, want)
		}
	}
	s := snap()
	want, ok := kindPlace("the closest mechanic", true, s)
	if !ok {
		t.Fatal("no mechanic in English")
	}
	if got, ok := kindPlace("ближайший автосервис", true, s); !ok || got.Name != want.Name || math.IsNaN(got.X) {
		t.Errorf("ближайший автосервис: %q, want %q", got.Name, want.Name)
	}
	checkLines(t, yesRe, true, "Давай", "Да", "Yes")
}

func Test_RUORD_109_MapMark(t *testing.T) {
	for _, l := range []string{"моя метка", "метка на карте", "мой маркер"} {
		if !isMapMark(l) {
			t.Errorf("%q is no mark", l)
		}
	}
	if isMapMark("Маркет") {
		t.Error("Маркет is a mark")
	}
}

func Test_RUORD_110_RideWords(t *testing.T) {
	who := []string{"b", "a"}
	for _, l := range []string{"Поехали", "Трогай"} {
		if got := driverFirst(who, "a", l, false); got[0] != "a" {
			t.Errorf("%q: the driver is not first: %v", l, got)
		}
	}
	if got := driverFirst(who, "a", "Они уже уехали", false); got[0] != "b" {
		t.Errorf("Они уже уехали: %v", got)
	}
	if !runAskRe.MatchString("Валим отсюда") || askNotRe.MatchString("Валим отсюда") {
		t.Error("Валим отсюда")
	}
	if !giveWheelRe.MatchString("Поменяемся потом") || swapSaid("Поменяемся потом") {
		t.Error("Поменяемся потом is not put off")
	}
	for _, l := range []string{"Успокойся и вылезай", "Пойдём со мной", "Зайдём внутрь"} {
		if !saysSo(holdOut, l) && !calmOutRe.MatchString(l) {
			t.Errorf("%q keeps the driver in", l)
		}
	}
	for l, kind := range map[string]string{"Стоп": holdStop, "Помедленнее": holdSlow, "Дай мне руль": holdWheel, "Высади меня": holdOut, "Поехали в больницу": holdPlace} {
		if !saysSo(kind, l) {
			t.Errorf("%q ends no FloorIt (%s)", l, kind)
		}
	}
	long := "Слушай, а давай-ка поменяемся местами прямо сейчас, ладно"
	if len([]rune(long)) > 60 || len(long) <= 60 || !swapSaid(long) {
		t.Errorf("%q (%d letters) is refused", long, len([]rune(long)))
	}
	yes := "Да, конечно, садись за руль вместо меня"
	rideMu.Lock()
	wheelOffered["vn:ru110"] = time.Now()
	rideMu.Unlock()
	t.Cleanup(func() {
		rideMu.Lock()
		delete(wheelOffered, "vn:ru110")
		rideMu.Unlock()
	})
	if len([]rune(yes)) >= 40 || len(yes) < 40 || !wheelWanted("vn:ru110", yes) {
		t.Errorf("%q (%d letters) is refused", yes, len([]rune(yes)))
	}
}

func Test_RUORD_111_Seats(t *testing.T) {
	withLanguage(t, "ru", nil)
	g := lifeGame(t)
	katya, leo := lifePerson(t, g, "Katya", "1048f469dbfdc801", true, true), lifePerson(t, g, "Leo", "1048f469dbfdc802", true, true)
	withForm(t, "Katya", "Катя")
	withForm(t, "Leo", "Лео")
	setWorld(snap(Ped{ID: katya.ID, Human: true, HP: 200, X: 1}, Ped{ID: leo.ID, Human: true, HP: 200, X: 2}))
	people := map[string]string{"katya": katya.Key, "leo": leo.Key}
	for _, c := range []struct{ said, seat, wheel string }{
		{"Теперь всегда ты за рулём", "driver", ""},
		{"Ты за рулём", "", katya.Key},
		{"Теперь всегда садись назад", "back", ""},
		{"Садись вперёд", "front", ""},
		{"Садись куда хочешь", "any", ""},
		{"Ты не за рулём", "none", ""},
		{"Оглянись назад", "none", ""},
	} {
		out, wheel := seatOrdersNow(c.said, people, katya.Key)
		seat, set := out[katya.Key]
		switch {
		case c.seat == "any" && (!set || seat != ""), c.seat == "none" && set, c.seat != "any" && c.seat != "none" && seat != c.seat, wheel != c.wheel:
			t.Errorf("%q: %v %q", c.said, out, wheel)
		}
	}
	for _, l := range []string{"Катя садись назад и Лео садись вперёд", "Катя садись назад потом Лео садись вперёд"} {
		out, _ := seatOrdersNow(l, people, "")
		if out[katya.Key] != "back" || out[leo.Key] != "front" {
			t.Errorf("%q: %v", l, out)
		}
	}
}

func Test_RUORD_105_111_LookalikeLines(t *testing.T) {
	for l, want := range map[string]string{
		"Не гони": "DriveSlower", "Да не гони!": "DriveSlower", "Не гони, а то убьёмся": "DriveSlower", "Ещё быстрее!": "DriveFaster",
		"Поехали быстрее": "DriveFaster", "Можешь помедленнее?": "DriveSlower", "Не тормози, гони!": "DriveFaster", "Водитель, поторопись": "DriveFaster",
	} {
		if got := wheelAsked(l, ""); got != want {
			t.Errorf("%q: %q, want %s", l, got, want)
		}
	}
	if got := wheelAsked("Помедленнее", "Хорошо, не буду гнать"); got != "DriveSlower" {
		t.Errorf("an agreeing reply refuses: %q", got)
	}
	for _, l := range []string{"Не игнорируй светофоры", "Не плюй на светофоры", "Не забудь про светофоры", "Не жми на газ", "Мне нравится кататься", "Я умею кататься", "Научи меня кататься", "Мы часто катаемся", "Потом покатаемся"} {
		if got := wheelAsked(l, ""); got == "IgnoreLights" || got == "DriveFaster" || got == "CruiseAround" {
			t.Errorf("%q orders %s", l, got)
		}
	}
	for _, l := range []string{"Ты ведёшь себя странно", "Ты странно себя ведёшь", "Да ты водишь меня за нос!", "Ты водишь машину?", "Ты водишь?"} {
		if driveMineAsked(l, "") {
			t.Errorf("%q asks to drive", l)
		}
		if _, wheel := seatOrdersNow(l, nil, "vn:ru105"); wheel != "" {
			t.Errorf("%q hands the wheel", l)
		}
	}
	for _, l := range []string{"Меняемся номерами", "Поменяемся телефонами", "Я поведу переговоры", "Я поведу тебя в ресторан"} {
		if swapSaid(l) {
			t.Errorf("%q swaps seats", l)
		}
	}
	for _, l := range []string{"Дай я поведу", "Я поведу, садись", "Поменяемся местами", "Меняемся!"} {
		if !swapSaid(l) {
			t.Errorf("%q does not swap seats", l)
		}
	}
	checkLines(t, yesRe, false, "Да нет", "Да нет, спасибо", "Конечно нет", "Да ну, не стоит", "Да пошёл ты", "Ладно, нет", "Да не надо")
	checkLines(t, yesRe, true, "Да", "Да, конечно", "Давай!", "Ладно, меняемся", "Давай поменяемся")
	for _, l := range []string{"Ты впереди, я за тобой", "Ты сзади кого-то видишь", "Садись за стол впереди"} {
		if out, _ := seatOrdersNow(l, map[string]string{}, "vn:ru105"); len(out) != 0 {
			t.Errorf("%q saves a seat: %v", l, out)
		}
	}
	checkLines(t, spraySaidRe, true, "Поехали в пэй-н-спрей", "Пей-н-Спрей рядом")
	checkLines(t, offWheelRe, false, "Выйди на связь")
	checkLines(t, offWheelRe, true, "Выйди из машины", "Выйди!")
}

func Test_RUORD_105_110_WarningsAndGuards(t *testing.T) {
	for l, never := range map[string]string{
		"Не забудь про светофор": "IgnoreLights", "На красный нельзя": "IgnoreLights", "На красный не езди": "IgnoreLights", "Осторожно, на красный": "IgnoreLights",
		"Стой, на красный нельзя": "IgnoreLights", "Ты что, на красный?!": "IgnoreLights", "Помнишь, езжай на красный": "IgnoreLights",
		"Хватит, газу хватит": "FloorIt", "Газ в пол, и он уехал": "FloorIt", "Он сказал: по газам": "FloorIt",
		"Быстрее, чем я думал": "DriveFaster", "Быстрее выходи из машины": "DriveFaster",
		"Я устал кататься": "CruiseAround", "Надоело кататься": "CruiseAround", "Сколько можно кататься!": "CruiseAround",
	} {
		if got := wheelAsked(l, ""); got == never {
			t.Errorf("%q orders %s", l, got)
		}
	}
	for l, want := range map[string]string{"Давай на красный": "IgnoreLights", "Газу до упора!": "FloorIt", "Быстрее, пожалуйста": "DriveFaster"} {
		if got := wheelAsked(l, ""); got != want {
			t.Errorf("%q: %q, want %s", l, got, want)
		}
	}
	for _, l := range []string{"Ты рулишь!", "Ты водишь меня за нос", "Ты водишь машину?", "Ты ведёшь переговоры"} {
		if driveMineAsked(l, "") {
			t.Errorf("%q asks to drive", l)
		}
	}
	if out, _ := seatOrdersNow("Ты всегда водишь меня за нос", nil, "vn:ru106"); len(out) != 0 {
		t.Errorf("a seat saved: %v", out)
	}
	if out, _ := seatOrdersNow("Не садись назад", nil, "vn:ru106"); len(out) != 0 {
		t.Errorf("a seat saved: %v", out)
	}
	if driveMineAsked("Садись за руль своей машины", "") {
		t.Error("their own car is taken for yours")
	}
	if swapSaid("Раньше ты говорил: дай мне руль") {
		t.Error("a memory swaps seats")
	}
	for _, reply := range []string{"Даже не проси", "Нет, не в этот раз"} {
		if got := wheelAsked("Помедленнее", reply); got != "" {
			t.Errorf("%q: %q", reply, got)
		}
	}
	for _, l := range []string{"Почему стоп?", "Зачем остановились?"} {
		if saysSo(holdStop, l) {
			t.Errorf("%q ends a FloorIt", l)
		}
	}
}

func Test_RUORD_110_LongYes(t *testing.T) {
	yes := "Да, конечно, хорошо, пожалуйста, давай"
	if len([]rune(yes)) >= 40 || len(yes) < 40 {
		t.Fatal("the line is no test of the length in letters")
	}
	r, _, _, n, _ := getawayRide(t, "driving")
	t.Cleanup(func() { carHeard = nil })
	for _, c := range []struct{ state, action, question string }{
		{"driving", "LeaveVehicle", "Выходим?"},
		{"cruising", "PullOver", "Стоп машина?"},
	} {
		heardMu.Lock()
		carHeard = nil
		heardMu.Unlock()
		rideMu.Lock()
		r.State, r.floored = c.state, false
		rideMu.Unlock()
		if c.state == "cruising" {
			wheelSaid("Floor it", groupTarget)
			time.Sleep(2 * time.Millisecond)
		}
		asked := n
		asked.History = []Line{{Speaker: n.Name, Text: c.question}}
		noteCarLine("Ну и погода", true)
		if !floorKeeps(asked, c.action, nil) {
			t.Errorf("%s is not held", c.action)
		}
		noteCarLine(yes, true)
		if floorKeeps(asked, c.action, nil) {
			t.Errorf("%q does not allow %s", yes, c.action)
		}
	}
}

func Test_RUORD_110_NegatedHolds(t *testing.T) {
	for _, l := range []string{"Не тормози!", "Только не тормози!", "Только не выходи из машины", "Не паркуйся тут", "Не подожди здесь"} {
		for _, kind := range []string{holdStop, holdSlow, holdOut} {
			if saysSo(kind, l) {
				t.Errorf("%q ends a FloorIt (%s)", l, kind)
			}
		}
	}
}

func Test_RUORD_105_111_ShortForms(t *testing.T) {
	for l, want := range map[string]string{"Хочу покататься": "CruiseAround", "Давай-ка поднажми": "DriveFaster", "Давай-ка быстрее": "DriveFaster", "Езжай-ка быстрее": "DriveFaster", "Быстрее отсюда!": "DriveFaster"} {
		if got := wheelAsked(l, ""); got != want {
			t.Errorf("%q: %q, want %s", l, got, want)
		}
	}
	if out, _ := seatOrdersNow("Садись ко мне вперёд", nil, "vn:ru111"); out["vn:ru111"] != "front" {
		t.Errorf("Садись ко мне вперёд: %v", out)
	}
}

func Test_RUORD_105_110_PutOffsAndDenials(t *testing.T) {
	checkLines(t, yesRe, false, "Давай потом", "Давай позже", "Ладно, потом", "Да, потом")
	checkLines(t, yesRe, true, "Давай, поехали", "Давай, пошли")
	for _, l := range []string{"Я не сяду за руль, я пил", "Не меняемся местами", "Мы не меняемся", "Нет, не меняемся"} {
		if swapSaid(l) {
			t.Errorf("%q swaps seats", l)
		}
	}
	for _, l := range []string{"Газ в пол, они уже близко!", "Давай по газам, они сзади!", "Они сзади, газуй!", "Дай газу!", "Поддай газу!"} {
		if got := wheelAsked(l, ""); got != "FloorIt" {
			t.Errorf("%q: %q, want FloorIt", l, got)
		}
	}
	for _, l := range []string{"Ты за рулём зверь!", "Ты за рулём уснёшь"} {
		if driveMineAsked(l, "") {
			t.Errorf("%q asks to drive", l)
		}
	}
}

func Test_RUORD_110_DeclinedOffers(t *testing.T) {
	checkLines(t, yesRe, false, "Давай в другой раз", "Давай завтра", "Давай чуть позже", "Ладно, как-нибудь потом", "Хорошо, в следующий раз", "Давай без этого", "Давай ты веди", "Давай лучше ты", "Ладно, веди сам", "Давай, поезжай")
	checkLines(t, yesRe, true, "Давай-ка", "Ладно, садись", "Хорошо, конечно", "Да, держи")
	if driveMineAsked("Пока ты за рулём, молчи", "") {
		t.Error("Пока ты за рулём asks to drive")
	}
}

func Test_RUORD_108_AReminderIsNoOrder(t *testing.T) {
	if driveMineAsked("Ты за рулём, тебе нельзя пить", "") {
		t.Error("a reminder asks to drive")
	}
}

func Test_RUORD_110_PutOffAfterAFollower(t *testing.T) {
	checkLines(t, yesRe, false, "Ладно, давай потом", "Ладно, давай в другой раз", "Давай-ка потом", "Давай-ка ты веди", "Да, спасибо, веди сам")
	checkLines(t, yesRe, true, "Давай-ка поменяемся", "Да-да, конечно", "Ладно, давай.", "Да, спасибо")
	if !driveMineAsked("Ты за рулём, поехали", "") {
		t.Error("Ты за рулём, поехали does not ask to drive")
	}
}
