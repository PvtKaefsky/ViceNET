package main

import (
	"math"
	"strings"
	"testing"
	"time"
)

func kindsWorld(t *testing.T, x, y float64) *Snapshot {
	t.Helper()
	lookupsPlaces(t)
	loadRuntimeData()
	s := snap()
	s.Player.X, s.Player.Y = x, y
	prev := currentWorld()
	setWorld(s)
	t.Cleanup(func() { setWorld(prev) })
	return s
}

func Test_EVT_21_GeneralWordIsTheNearestOfItsKind(t *testing.T) {
	kindsWorld(t, 0, 0)
	named := func(parts ...string) func(Place) bool {
		return func(p Place) bool {
			for _, w := range parts {
				if strings.Contains(p.Name, w) {
					return true
				}
			}
			return false
		}
	}
	cat := func(c string) func(Place) bool { return func(p Place) bool { return p.Category == c } }
	for _, tc := range []struct {
		words string
		is    func(Place) bool
	}{
		{"beach|the beach|пляж|на пляж|ближайшего пляжа|на море", named("Beach Volleyball", "Beach Party Site", "Crystal Beach Club", "Bar in Beach Tipsy")},
		{"hospital|nearest hospital|больница|в больницу|до ближайшей больницы|госпиталь", named("Hospital", "Medical Center", "Health C")},
		{"police station|полиция|в полицейский участок|к полицейскому участку", named("Police", "Sheriff")},
		{"gas station|petrol station|заправка|на ближайшую заправку|до заправки", func(p Place) bool { return p.Category == "Gas Stations" && !strings.Contains(p.Name, "Derelict") }},
		{"shop|the nearest store|магазин|в магазин|до магазина", cat("Shops")},
		{"hotel|гостиница|в отель|в гостиницу", cat("Hotels & Motels")},
		{"bar|pub|бар|в бар|в ближайшем баре", named("Hoodwinks Bar")},
		{"cafe|кафе|в кофейню", named("Caf", "Coffee", "Espresso", "Diner")},
		{"restaurant|ресторан|в ресторане", cat("Food & Drink")},
		{"supermarket|супермаркет|в продуктовый магазин", named("arket", "rocer", "onvenience", "24")},
		{"gun store|оружейный|в оружейный магазин|магазин оружия", named("Ammu", "Gun")},
		{"mall|торговый центр|в торговом центре|тц", named("Mall", "Shopping Plaza")},
		{"bank|банк|в банке", named("Bank")},
		{"gym|спортзал|в тренажёрный зал", named("Boxing Gym", "Ajax Gym")},
		{"church|церковь|в церкви|к церкви", named("Church")},
		{"casino|казино", named("Casino")},
		{"airport|аэропорт|в аэропорту", func(p Place) bool { return p.District == "Airport" }},
		{"pier|пирс|на причал", named("Pier", "Marina", "Docks", "The Dock")},
		{"park|парк|в парке", named("Park")},
		{"train station|вокзал|на вокзале", named("Train Station", "Tequesta Station", "Ambrosia Station")},
	} {
		dist, name := math.Inf(1), ""
		for _, p := range places {
			if d := math.Hypot(p.X, p.Y); d < dist && tc.is(p) {
				dist, name = d, p.Name
			}
		}
		for _, w := range strings.Split(tc.words, "|") {
			p, ok := resolvePlace(w, "")
			if !ok || !tc.is(p) || math.Hypot(p.X, p.Y) > dist+1 {
				t.Errorf("%q leads to %q at %.0f m, want %q at %.0f m", w, p.Name, math.Hypot(p.X, p.Y), name, dist)
			}
		}
	}
	old := rtSpots
	rtSpots = []rtSpot{{Name: "Beira-Mar", Kind: "area", X: 100}, {Name: "Beira-Mar", Kind: "shop", X: 1}}
	t.Cleanup(func() { rtSpots = old })
	if p, _ := resolvePlace("пляж", ""); p.Name != "the beach" || p.X != 100 {
		t.Errorf("with the game's own areas the beach is %+v", p)
	}
	rtSpots = old
	for at, want := range map[[2]float64]string{{-6800, 2300}: "Capri", {-6400, 300}: "Port Gellhorn", {-5000, -3000}: "", {-2400, -300}: "Hamlet"} {
		s := kindsWorld(t, at[0], at[1])
		for _, w := range []string{"ближайший город", "в ближайший город", "nearest city", "town"} {
			p, ok := resolvePlace(w, "")
			_, here, _ := areaNow(s.Player.X, s.Player.Y)
			if !ok || p.Category != "district" || p.Name == here || want != "" && p.Name != want {
				t.Errorf("from %s %q leads to %q, want %q", here, w, p.Name, want)
			}
		}
	}
	for at, want := range map[[2]float64]string{{-1900, 700}: "Docks", {1800, 1300}: "The Dock"} {
		kindsWorld(t, at[0], at[1])
		for _, w := range []string{"dock", "docks", "на причал"} {
			if p, ok := resolvePlace(w, ""); !ok || p.Name != want {
				t.Errorf("%q leads to %q, want %q", w, p.Name, want)
			}
		}
	}
	kindsWorld(t, -7700, 4600)
	if p, ok := resolvePlace("на причал", ""); !ok || p.Name == "Dry Dock" {
		t.Errorf("a pier is %q", p.Name)
	}
}

func Test_EVT_22_DistrictBeforePlacesThatNameIt(t *testing.T) {
	kindsWorld(t, -300, 0)
	for _, tc := range []struct {
		q, name string
		x, y, r float64
	}{
		{"Vice Beach", "Vice Beach", 1750, 900, 500},
		{"the ocean beach", "Ocean Beach", 1750, 600, 500},
		{"Waxman Island", "Waxman Island", 150, 400, 800},
		{"Southwind", "Southwind", -6380, -6250, 700},
		{"Vice Beach Police Department", "Vice Beach Police Department", 1494.9, 400.2, 1},
		{"Boardwalk", "Boardwalk", 1935, 564.9, 1},
	} {
		p, ok := resolvePlace(tc.q, "")
		if !ok || p.Name != tc.name || math.Hypot(p.X-tc.x, p.Y-tc.y) > tc.r {
			t.Errorf("%q leads to %q at %.0f, %.0f, want %q near %.0f, %.0f", tc.q, p.Name, p.X, p.Y, tc.name, tc.x, tc.y)
		}
	}
}

func Test_EVT_24_LineAboutGoingIsForTheDriver(t *testing.T) {
	driver, mate := driverPed("81"), testPed("82", 1)
	mate.Veh, mate.Inpv = true, true
	s := rideWorld(t, driver, mate)
	s.Player.Look = &Look{T: 1, ID: mate.ID}
	observeNPCs(s)
	withFakeGame(t, s)
	withNPC(driver.ID, func(x *NPC) { x.Name, x.First = "Pruitt Hale", "Pruitt" })
	withNPC(mate.ID, func(x *NPC) { x.Name, x.First = "Lucia Caminos", "Lucia" })
	for line, want := range map[string]string{
		"Поехали на пляж.": driver.ID, "Не, я передумал. Давай ближайший город.": driver.ID, "Давай в бар": driver.ID,
		"Отвези нас домой": driver.ID, "Мне нужно домой": driver.ID, "Take me to the hospital.": driver.ID, "Let's go to the beach": driver.ID,
		"Как тебе этот город?": mate.ID, "Тебе надо домой?": mate.ID, "Ты давай не грусти": mate.ID, "What do you think of him?": mate.ID,
		"Can you take us downtown?": driver.ID, "Едем на пляж!": driver.ID,
		"Мы едем на этой машине уже час": mate.ID, "I hit my head over there": mate.ID, "Do you want to go to the bar with him sometime?": mate.ID,
	} {
		if got, why := selectTarget(line); got != want {
			t.Errorf("%q goes to %s (%s)", line, npcName(got), why)
		}
	}
	if got := lineFor(s, "Поехали на пляж", mate.ID); got != driver.ID {
		t.Error("the driver is not asked")
	}
	if got := lineFor(s, "Lucia, let's go to the beach", "someone"); got != "someone" {
		t.Error("a line that names Lucia changes who is looked at")
	}
	s.Player.Drv = true
	if got := lineFor(s, "Поехали на пляж", mate.ID); got != mate.ID {
		t.Error("a line at the player's own wheel leaves its target")
	}
	s.Player.Drv = false
	if got, why := selectTarget("Lucia, let's go to the beach"); got != mate.ID {
		t.Errorf("a line that names Lucia goes to %s (%s)", npcName(got), why)
	}
}

func Test_EVT_25_PlayersOwnWordWins(t *testing.T) {
	lookupsPlaces(t)
	for _, tc := range []struct{ place, line, want string }{
		{"Vice Beach", "Поехали на пляж", "пляж"},
		{"Vice Beach", "Take me to the nearest beach.", "beach"},
		{"Vice City", "Не, я передумал. Давай ближайший город.", "город"},
		{"Ocean Beach", "Take me to Ocean Beach", "Ocean Beach"},
		{"Ocean Beach", "ocean beach please", "Ocean Beach"},
		{"Ocean Beach", "Поехали на пляж Оушен", "Ocean Beach"},
		{"Ocean Beach", "Да, на этот пляж", "Ocean Beach"},
		{"Burger Shot", "Поехали в бар", "Burger Shot"},
		{"Vice Beach", "", "Vice Beach"},
		{"Vice Beach", "Поехали на пляж. Я хочу купаться.", "пляж"},
		{"Vice Beach", "Поехали на пляж, Джейсон!", "пляж"},
		{"Vice Beach", "Take me to the beach. Now!", "beach"},
		{"Vice City", "Не хочу на пляж, давай в ближайший город", "город"},
		{"Hamlet", "Давай в ближайший город", "город"},
		{"Vice City", "Поехали в Вайс-Сити, классный город", "Vice City"},
		{"Vice City Hospital", "Вези в больницу", "больницу"},
		{"Vice City Hospital", "Вези в больницу Вайс-Сити", "Vice City Hospital"},
		{"Vice Beach Police Department", "Отвези в полицию", "полицию"},
		{"Vice Beach", "В городе жарко, поехали на пляж", "пляж"},
		{"Vice Beach", "Поехали из города на пляж", "пляж"},
		{"Vice City Hospital", "Из бара вези меня в больницу", "больницу"},
		{"Vice Beach Police Department", "Отвези в полицию, на пляже стреляют", "полицию"},
		{"Vice City Hospital", "Вези в больницу, ненавижу город", "больницу"},
		{"", "Классный город, да?", ""},
		{"Phil's Ammu-Nation", "Поехали в магазин", "магазин"},
	} {
		if got := saidPlace(tc.place, tc.line); got != tc.want {
			t.Errorf("%q for %q gives %q, want %q", tc.place, tc.line, got, tc.want)
		}
	}
	driver := driverPed("83")
	s := rideWorld(t, driver)
	observeNPCs(s)
	g := withFakeGame(t, s)
	addDialogue("player", driver.ID, "Поехали на пляж", "voice", false, "")
	eventually(t, "the line in the log", 5*time.Second, func() bool { return saidLastMinute(driver.ID) != "" })
	oldGap := saidPlaceIn
	saidPlaceIn = 0
	if l := saidLastMinute(driver.ID); l != "" {
		t.Errorf("an old line still counts: %q", l)
	}
	saidPlaceIn = oldGap
	n := npcSnapshot(driver.ID)
	actionByName("SetRideDestination").run(s, n, map[string]string{"place": "Vice Beach"})
	if r := activeRide(n.Key); r == nil || r.DestName == "Vice Beach" || !kindOf("beach").has(Place{Name: r.DestName}) || !strings.Contains(g.markerAt(), "true") {
		t.Errorf("the ride %+v, marker %s", r, g.markerAt())
	}
	r := activeRide(n.Key)
	end := func(from string) bool {
		rideMu.Lock()
		defer rideMu.Unlock()
		if r == nil || from != "" && r.State != from {
			return false
		}
		r.State = "failed"
		return true
	}
	t.Cleanup(func() { end("") })
	lookupsWait(t, "the ride pulls off", func() bool { return end("driving") })
	lookupsWait(t, "the ride ends", func() bool { return !hasPackage(driver.ID, BusyPackage) })
}

func Test_EVT_21_RepairShopByItsOwnName(t *testing.T) {
	shopWorld(t)
	before := currentWorld()
	s := snap()
	s.Player.X, s.Player.Y = 0, 0
	setWorld(s)
	t.Cleanup(func() { setWorld(before) })
	if p, ok := resolvePlace("ближайший автосервис", ""); !ok || p.Name != "Stockyard Speedshop" {
		t.Errorf("%q, %v", p.Name, ok)
	}
}
