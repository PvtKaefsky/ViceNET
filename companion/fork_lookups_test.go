package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func lookupsBaseDir(t *testing.T) string {
	old := baseDir
	baseDir = t.TempDir()
	t.Cleanup(func() { baseDir = old })
	return baseDir
}

func lookupsProvider(t *testing.T, url string) {
	old := C()
	t.Cleanup(func() { updateConfig(func(c *Config) { *c = old }) })
	updateConfig(func(c *Config) {
		c.AIOn, c.PlayerOutfitVision = true, true
		c.Providers = append([]Provider{{ID: "lookups", Name: "lookups", BaseURL: url, APIKey: "k"}}, c.Providers...)
		roles := map[string]Role{}
		for k, r := range c.Roles {
			r.Provider, r.Models = "lookups", []ModelParam{{Name: "m"}}
			roles[k] = r
		}
		c.Roles = roles
	})
}

func lookupsPlaces(t testing.TB) {
	old := places
	places = nil
	if !loadPlaces(filepath.Join("..", "package", "locations.txt")) || len(places) < 1000 {
		t.Fatalf("locations.txt gave %d places", len(places))
	}
	t.Cleanup(func() { places = old })
}

func lookupsWait(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal(what)
}

func Test_COMP_1_EventsLiveAsLongAsTheirRow(t *testing.T) {
	for typ, minutes := range map[string]int{"phone_message": 30, "meeting_planned": 60, "meeting_started": 30} {
		if got := schemas[typ].DefaultTTLMs; got != int64(minutes)*60000 {
			t.Errorf("%s lives %d ms, want %d minutes", typ, got, minutes)
		}
		evMu.Lock()
		old := events
		events = nil
		evMu.Unlock()
		emitEvent(typ, map[string]any{}, "", "", EmitOpts{Text: "lookups " + typ, ShortLived: true})
		after := func(d time.Duration) int {
			evMu.Lock()
			for i := range events {
				events[i].Expires = events[i].Expires.Add(-d)
			}
			evMu.Unlock()
			return len(recentEvents("", 10))
		}
		if n := after(20 * time.Minute); n != 1 {
			t.Errorf("%s: %d recent events after 20 minutes, want 1", typ, n)
		}
		if n := after(41 * time.Minute); n != 0 {
			t.Errorf("%s: %d recent events after 61 minutes, want 0", typ, n)
		}
		evMu.Lock()
		events = old
		evMu.Unlock()
	}
}

func Test_COMP_2_FailedUsualDayWaits(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, `{"choices":[{"message":{"content":"sorry, I can not do that"}}]}`)
	}))
	defer srv.Close()
	lookupsBaseDir(t)
	lookupsProvider(t, srv.URL)
	const key = "comp2"
	npcMu.Lock()
	npcs[key] = &NPC{Key: key, ID: "comp2e", Name: "Test Person", First: "Test", Quick: &QuickBio{Occupation: "clerk"}}
	byEntity["comp2e"] = key
	npcMu.Unlock()
	defer func() {
		npcMu.Lock()
		delete(npcs, key)
		delete(byEntity, "comp2e")
		npcMu.Unlock()
		pedMu.Lock()
		delete(schedFailed, key)
		pedMu.Unlock()
	}()
	tick := func() {
		ensureSchedule(key)
		lookupsWait(t, "the usual day never ended", func() bool {
			pedMu.Lock()
			defer pedMu.Unlock()
			return !schedPending[key]
		})
	}
	tick()
	if n := calls.Load(); n != 0 {
		t.Fatalf("%d requests with no position known, want 0", n)
	}
	withNPC(key, func(n *NPC) { n.LastPos = [3]float64{10, 10, 0} })
	for range 6 {
		tick()
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("6 ticks made %d requests, want 1", n)
	}
	pedMu.Lock()
	schedFailed[key] = schedFailed[key].Add(-10 * time.Minute)
	pedMu.Unlock()
	tick()
	if n := calls.Load(); n != 2 {
		t.Fatalf("%d requests after 10 minutes, want 2", n)
	}
}

func lookupsSortedByDistance(x, y float64) []Place {
	type at struct {
		i int
		d float64
	}
	l := make([]at, len(places))
	for i := range places {
		l[i] = at{i, math.Hypot(places[i].X-x, places[i].Y-y)}
	}
	slices.SortStableFunc(l, func(a, b at) int { return cmp.Compare(a.d, b.d) })
	out := make([]Place, len(l))
	for i := range l {
		out[i] = places[l[i].i]
	}
	return out
}

func Test_COMP_3_NearestPlaceMatchesTheSortedAnswer(t *testing.T) {
	lookupsPlaces(t)
	const hash = 0xC03B0003
	named := 0
	for i := range 1000 {
		p := places[i*len(places)/1000]
		x, y := p.X+float64(i%37)*9, p.Y-float64(i%23)*11
		sorted := lookupsSortedByDistance(x, y)
		want := sorted[0]
		got := nearestPlaces(x, y, 1, nil)
		if len(got) != 1 || math.Hypot(got[0].X-x, got[0].Y-y) != math.Hypot(want.X-x, want.Y-y) {
			t.Fatalf("at %.1f,%.1f: got %+v, want %+v", x, y, got, want)
		}
		street := ""
		for _, p := range sorted {
			if math.Hypot(p.X-x, p.Y-y) >= 140 {
				break
			}
			if roadRe.MatchString(p.Name) {
				street = p.Name
				named++
				break
			}
		}
		if s := streetName(hash, x, y); s != street {
			t.Fatalf("street at %.1f,%.1f: got %q, want %q", x, y, s, street)
		}
	}
	if named == 0 {
		t.Fatal("no point stands near a named road")
	}
	if n := testing.AllocsPerRun(10, func() { nearestPlaces(places[0].X, places[0].Y, 1, nil) }); n > 1 {
		t.Errorf("one lookup makes %.0f allocations, want at most 1", n)
	}
	if l := nearestPlaces(0, 0, 1, func(Place) bool { return false }); len(l) != 0 {
		t.Errorf("no place passes, got %+v", l)
	}
}

func lookupsPlacesInPlay(b *testing.B) {
	lookupsPlaces(b)
	const inPlay = 5080
	for i := 0; len(places) < inPlay; i++ {
		p := places[i]
		p.X, p.Y = p.X+31, p.Y-47
		places = append(places, p)
	}
}

func Benchmark_COMP_3_NearestPlace(b *testing.B) {
	lookupsPlacesInPlay(b)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		p := places[i%len(places)]
		nearestPlaces(p.X+5, p.Y+5, 1, nil)
	}
}

func Benchmark_COMP_3_LocationAt(b *testing.B) {
	lookupsPlacesInPlay(b)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		p := places[i%len(places)]
		locationAt(p.X+5, p.Y+5, 0, 0xC03B0001, 0xC03B0002)
	}
}

func Test_COMP_4_FailedDeletionKeepsTheVoice(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		code := http.StatusNotFound
		if strings.HasSuffix(r.URL.Path, "/busy") {
			code = http.StatusTooManyRequests
		}
		http.Error(w, "no", code)
	}))
	defer srv.Close()
	lookupsBaseDir(t)
	old := C()
	defer updateConfig(func(c *Config) { *c = old })
	updateConfig(func(c *Config) {
		c.Providers = append([]Provider{{ID: "elevenlabs", BaseURL: srv.URL, APIKey: "k"}}, c.Providers...)
	})
	dvMu.Lock()
	loadDesigned()
	oldVoices, oldAssign := dvVoices, dvAssign
	dvVoices = []DesignedVoice{{Provider: "elevenlabs", VoiceID: "lost"}, {Provider: "elevenlabs", VoiceID: "busy"}, {Provider: "inworld", VoiceID: "lost"}}
	dvAssign = map[string]voiceAssign{"elevenlabs|a": {VoiceID: "lost"}, "elevenlabs|b": {VoiceID: "busy"}}
	dvMu.Unlock()
	cloneMu.Lock()
	oldClones := clones
	clones = map[string]string{"elevenlabs|x": "busy", "elevenlabs|y": "lost"}
	cloneMu.Unlock()
	defer func() {
		dvMu.Lock()
		dvVoices, dvAssign = oldVoices, oldAssign
		dvMu.Unlock()
		cloneMu.Lock()
		clones = oldClones
		cloneMu.Unlock()
	}()
	if done, errs := freeVoiceSlots("elevenlabs", 2); done != 0 || len(errs) != 2 {
		t.Fatalf("done %d, errors %v", done, errs)
	}
	if len(clones) != 1 || clones["elevenlabs|x"] != "busy" {
		t.Errorf("mappings left: %v, want the busy voice alone", clones)
	}
	if c := slotCandidates("elevenlabs"); len(c) != 1 || c[0].ID != "busy" {
		t.Errorf("offered again: %+v, want the busy voice alone", c)
	}
	if len(dvAssign) != 1 || len(dvVoices) != 2 {
		t.Errorf("designed voices %+v, assigned %+v", dvVoices, dvAssign)
	}
}

func Test_COMP_5_AlikeNoticesAreBothShown(t *testing.T) {
	uiMu.Lock()
	oldQ := feedQ
	feedQ = nil
	uiMu.Unlock()
	dupMu.Lock()
	recentNotes = nil
	clear(dupSeen)
	dupMu.Unlock()
	defer func() {
		uiMu.Lock()
		feedQ = oldQ
		uiMu.Unlock()
	}()
	for _, s := range []string{"Mia gets in your car", "Luis gets in your car", "Luis gets in your car"} {
		showStyled("help", "ViceNet", s, "", 5)
	}
	var shown []string
	uiMu.Lock()
	for _, n := range feedQ {
		shown = append(shown, n.text)
	}
	uiMu.Unlock()
	if strings.Join(shown, "|") != "Mia gets in your car|Luis gets in your car" {
		t.Errorf("shown: %q", shown)
	}
	if !sameAsRecentNotice("CAR: Luis gets in your car.") {
		t.Error("a notice that holds every word of a shown one is a repeat")
	}
}

func Test_COMP_5_DroppedNoticeDoesNotCountAsShown(t *testing.T) {
	uiMu.Lock()
	oldQ := feedQ
	feedQ = nil
	uiMu.Unlock()
	dupMu.Lock()
	recentNotes = nil
	clear(dupSeen)
	dupMu.Unlock()
	defer func() {
		uiMu.Lock()
		feedQ = oldQ
		uiMu.Unlock()
	}()
	showStyled("card", "", "Vera waves", "", 5)
	showStyled("card", "", "Vera waves again", "", 5)
	dupMu.Lock()
	recentNotes = nil
	dupMu.Unlock()
	showStyled("card", "", "Vera waves again", "", 5)
	uiMu.Lock()
	defer uiMu.Unlock()
	if len(feedQ) != 2 {
		t.Errorf("%d notices shown, want 2", len(feedQ))
	}
}

func Test_COMP_6_FightHealthIsMeasuredFromDeath(t *testing.T) {
	for _, c := range []struct {
		low  int
		want string
	}{{195, "barely hurt"}, {170, "hurt"}, {140, "badly hurt"}} {
		if got := fsHurtWord(&fsPart{HP0: 200, HPMin: c.low, Hurt: 1}); got != c.want {
			t.Errorf("lowest health %d: %q, want %q", c.low, got, c.want)
		}
	}
	if got := fsHurtWord(&fsPart{HP0: 90, HPMin: 80, Hurt: 1}); got != "barely hurt" {
		t.Errorf("start below 100: %q", got)
	}
	p := fsPlugin()
	fsMu.Lock()
	oldCur, oldDone := fsCur, fsDone
	fsCur, fsDone = nil, nil
	fsMu.Unlock()
	defer func() {
		fsMu.Lock()
		fsCur, fsDone = oldCur, oldDone
		fsMu.Unlock()
		setWorld(nil)
	}()
	foe := Ped{ID: strings.Repeat("f", 32), X: 10, Human: true, HP: 200, Combat: true, Shoot: true, Tgt: "player"}
	setWorld(snap(foe))
	fsTick(p)
	foe.HP = 101
	setWorld(snap(foe))
	fsTick(p)
	fsMu.Lock()
	defer fsMu.Unlock()
	if fsCur == nil || fsCur.Parts[foe.ID] == nil {
		t.Fatal("no fight was noticed")
	}
	if got := fsHurtWord(fsCur.Parts[foe.ID]); got != "nearly killed" {
		t.Errorf("from 200 to 101: %q, want nearly killed", got)
	}
}

func Test_COMP_7_WordsAboutPeopleMatchWhole(t *testing.T) {
	for ask, want := range map[string]string{"bring my brother": "m", "bring my other friend": "", "bring my mother": "f", "bring my father": "m",
		"one of my girlfriends": "f", "my two sugar daddies": "m", "bring her along": "f", "a couple of guys": "m", "a policeman's partner": "",
		"bring my stepmom": "f", "bring my policewoman friend": "f", "bring my momma": "f", "bring my godfather": "m"} {
		if got := friendWantFrom("", ask).gender; got != want {
			t.Errorf("%q: gender %q, want %q", ask, got, want)
		}
	}
	for ask, want := range map[string]string{"bring my golfer buddy": "golf", "a businessman": "business", "someone informal": "casual"} {
		if got := friendWantFrom("", ask).style; got != want {
			t.Errorf("%q: style %q, want %q", ask, got, want)
		}
	}
	calm := map[string]int{"party_loving": 0}
	for job, want := range map[string]bool{"insurance adjuster": false, "camera operator": false, "barber": false, "scammer": false,
		"DJ": true, "bar owner": true, "nightclub bouncer": true, "strippers' manager": true, "swimsuit modeling": true, "tattooist": true} {
		if got := nightlifeType(NPC{Occupation: job, TraitVals: calm}); got != want {
			t.Errorf("%q: nightlife %v, want %v", job, got, want)
		}
	}
	if !nightlifeType(NPC{PedType: "service worker / uniformed · female · stripclubdancers", TraitVals: calm}) {
		t.Error("the game's own joined-up type names still count")
	}
	if nightlifeType(NPC{PedType: "ambient civilian · male · criminalscammer (casual)", TraitVals: calm}) {
		t.Error("a scammer type is no nightlife")
	}
	for job, want := range map[string]bool{"insurance adjuster": false, "bartender at a dive bar": true, "bartending at a beach bar": true, "DJ": true} {
		if got := workSocial(NPC{Occupation: job}); got != want {
			t.Errorf("%q: social work %v, want %v", job, got, want)
		}
	}
	for sc, want := range map[string]int{"carry pickup golfclub cart": 0, "prop treadmill": 0, "stand flirty": 3, "prop cooler grabdrink": 1,
		"sit chair fallasleep": -2, "lite stand joh makeitrain far": 3} {
		if got := postureSocial(sc); got != want {
			t.Errorf("%q: %d, want %d", sc, got, want)
		}
	}
}

func Test_COMP_8_JobsInsideOtherJobs(t *testing.T) {
	police := "clipped and commanding"
	for job, want := range map[string]bool{"copywriter": false, "helicopter pilot": false, "cop": true, "corrupt cop": true, "two cops": true} {
		if got := strings.Contains(mannerFor(NPC{Occupation: job, Male: true}, "x"), police); got != want {
			t.Errorf("%q: police manner %v, want %v", job, got, want)
		}
	}
	if m := mannerFor(NPC{Occupation: "building contractor", Male: true}, "x"); strings.Contains(m, "an audition") {
		t.Error("a contractor is no actor")
	}
	for job, want := range map[string]string{"copywriter": "", "cop": "", "insurance adjuster": "office", "club DJ": "entertainment",
		"lifeguard": "beach", "news reporter": "", "port worker": "industrial", "security guard": "security"} {
		if got := jobKind(NPC{Occupation: job}); got != want {
			t.Errorf("%q: kind %q, want %q", job, got, want)
		}
	}
}

func Test_COMP_9_ViperModsUnderACyrillicFolder(t *testing.T) {
	old := lookupsBaseDir(t)
	game := filepath.Join(old, "Игры", "GTA")
	baseDir = filepath.Join(game, "bin", "plugins", "ViceNet")
	mod := filepath.Join(game, "mods", "viper-test")
	for _, d := range []string{baseDir, mod} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	want := filepath.Join(mod, "data.json")
	if err := os.WriteFile(want, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	vbMu.Lock()
	oldExe := gameExe
	vbMu.Unlock()
	defer func() {
		vbMu.Lock()
		gameExe = oldExe
		vbMu.Unlock()
	}()
	for _, exe := range []string{"D:\\\xc8\xe3\xf0\xfb\\GTA\\bin\\game.exe", ""} {
		vbMu.Lock()
		gameExe = exe
		vbMu.Unlock()
		if got := viperModFile("", "viper-test", "data.json"); got != want {
			t.Errorf("game path %q: found %q, want %q", exe, got, want)
		}
	}
}

func Test_COMP_10_PedKindScansNoModelList(t *testing.T) {
	resolveModelKeys()
	modelMu.Lock()
	for _, m := range modelNames {
		if got := modelByKey[modelKeyOf(m.Name)].Category; got != m.Category {
			t.Errorf("%s: category %q, want %q", m.Name, got, m.Category)
		}
	}
	for i := range 100 {
		modelByKey[fmt.Sprintf("decoy%d", i)] = modelInfo{fmt.Sprintf("zz_unlisted_%d", i), "Found By A Scan"}
	}
	modelMu.Unlock()
	defer func() {
		modelMu.Lock()
		for i := range 100 {
			delete(modelByKey, fmt.Sprintf("decoy%d", i))
		}
		modelMu.Unlock()
	}()
	for range 2 {
		for i := range 100 {
			if s := pedTypeText(fmt.Sprintf("zz_unlisted_%d", i), true, "", 0); strings.Contains(s, "scan") {
				t.Fatalf("the model list was scanned: %q", s)
			}
		}
	}
	if s := pedTypeText("cs_kai", true, "", 0); !strings.Contains(s, "story character") {
		t.Errorf("cs_kai: %q", s)
	}
}

func Benchmark_COMP_10_PedKind(b *testing.B) {
	resolveModelKeys()
	for b.Loop() {
		pedTypeText("a_m_m_unlisted_casual_mixed_mid_00", true, "", 5)
	}
}

func Test_COMP_11_NobodySeenWaitsTenMinutes(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, []string{`{"outfit": ""}`, "No person is visible."}[(calls.Load()-1)%2])
	}))
	defer srv.Close()
	shot := filepath.Join(lookupsBaseDir(t), "shot.png")
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 64, 64))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shot, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VICENET_TEST_IMAGE", shot)
	lookupsProvider(t, srv.URL)
	if _, err := captureGame(); err != nil {
		t.Skip("the screenshot stand-in is not for Windows")
	}
	worldMu.Lock()
	oldConn, oldSnap, oldGT := connected, lastSnapAt, lastGTMove
	worldMu.Unlock()
	defer func() {
		worldMu.Lock()
		connected, lastSnapAt, lastGTMove = oldConn, oldSnap, oldGT
		worldMu.Unlock()
	}()
	const outfit = 4242
	defer func() {
		plOutfitMu.Lock()
		delete(outfitUnseen, outfit)
		plOutfitMu.Unlock()
	}()
	s := snap()
	s.Player.Outfit = outfit
	due := func(shift time.Duration) {
		worldMu.Lock()
		connected, lastSnapAt, lastGTMove = true, time.Now(), time.Now()
		worldMu.Unlock()
		plOutfitMu.Lock()
		plOutfitCur, plOutfitSeen, plOutfitTry = outfit, time.Now().Add(-time.Minute), time.Now().Add(-91*time.Second)
		if at, ok := outfitUnseen[outfit]; ok {
			outfitUnseen[outfit] = at.Add(-shift)
		}
		plOutfitMu.Unlock()
		watchPlayerOutfit(s)
	}
	unseenAt := func() time.Time {
		plOutfitMu.Lock()
		defer plOutfitMu.Unlock()
		return outfitUnseen[outfit]
	}
	due(0)
	lookupsWait(t, "the empty answer was not noted", func() bool { return !unseenAt().IsZero() })
	due(91 * time.Second)
	time.Sleep(100 * time.Millisecond)
	if n := calls.Load(); n != 1 {
		t.Fatalf("%d requests 91 s after nobody was seen, want 1", n)
	}
	due(10 * time.Minute)
	lookupsWait(t, "no request after 10 minutes", func() bool { return calls.Load() == 2 && time.Since(unseenAt()) < time.Minute })
}

func Test_COMP_12_CarGoneBeforeItsLook(t *testing.T) {
	lookupsBaseDir(t)
	const key = "comp12"
	npcMu.Lock()
	npcs[key] = &NPC{Key: key, Name: "Test Person"}
	npcMu.Unlock()
	defer func() {
		npcMu.Lock()
		delete(npcs, key)
		npcMu.Unlock()
	}()
	recordLiveCar(key, carLook{RGB: []int{165, 20, 20}})
	recordLiveCar("nobody-here", carLook{RGB: []int{165, 20, 20}})
	withNPC(key, func(n *NPC) { n.Car = &Car{} })
	recordLiveCar(key, carLook{RGB: []int{165, 20, 20}})
	if c := npcSnapshot(key).Car; c == nil || c.LiveColor != "red" {
		t.Errorf("car after its look: %+v", c)
	}
}

func Test_COMP_13_CyrillicFriendName(t *testing.T) {
	for ask, want := range map[string]bool{"Лена": true, "Лена Орлова": true, "Ёлка": true, "Jen": true, "подруга": false, "мой друг": false, "42": false} {
		if got := looksLikeName(ask); got != want {
			t.Errorf("%q: name %v, want %v", ask, got, want)
		}
	}
}

func Test_COMP_14_KnownModConnectsAgain(t *testing.T) {
	lookupsBaseDir(t)
	b, _ := json.Marshal([]ModInfo{{Name: "CompMod", Version: "1.2", LastSeen: time.Now().Add(-48 * time.Hour)}})
	if err := os.WriteFile(modsFile(), b, 0o644); err != nil {
		t.Fatal(err)
	}
	loadKnownMods()
	defer func() {
		modMu.Lock()
		delete(mods, "compmod")
		delete(knownMods, "compmod")
		modMu.Unlock()
	}()
	view := func() apiModView {
		for _, v := range apiModsList() {
			if v.Key == "compmod" {
				return v
			}
		}
		t.Fatal("the mod is not listed")
		return apiModView{}
	}
	if view().Connected {
		t.Fatal("connected before it called")
	}
	noteMod("CompMod")
	if v := view(); !v.Connected || v.Version != "1.2" {
		t.Errorf("after its call: %+v", v)
	}
}

func Test_COMP_15_ShadedReds(t *testing.T) {
	for _, c := range []string{"deep red", "faded red"} {
		if rgb, ok := carColorRGB[c]; !ok || rgb[0] < 2*rgb[1] || rgb[0] < 2*rgb[2] {
			t.Errorf("%s: %v %v is no red paint", c, rgb, ok)
		}
	}
}
