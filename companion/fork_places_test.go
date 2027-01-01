package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func init() {
	npcSaverOnce.Do(func() {})
}

func placesAsMain(t *testing.T) *Snapshot {
	t.Helper()
	dir, prev := baseDir, currentWorld()
	oldPlaces, oldSpots, oldDistricts := places, rtSpots, rtDistricts
	t.Cleanup(func() {
		baseDir, places, rtSpots, rtDistricts = dir, oldPlaces, oldSpots, oldDistricts
		setWorld(prev)
	})
	baseDir, places, rtSpots, rtDistricts, rtOnce = "../package", nil, nil, nil, sync.Once{}
	loadGameData()
	loadRuntimeData()
	baseDir = dir
	if len(places) < 2000 || len(rtDistricts) == 0 {
		t.Fatalf("loaded %d places and %d districts", len(places), len(rtDistricts))
	}
	s := snap()
	s.Player.X, s.Player.Y = -1000, 500
	setWorld(s)
	return s
}

func Test_PHONE_35_EveryStoredNameLeadsToItsPlace(t *testing.T) {
	s := placesAsMain(t)
	near := map[string]float64{}
	for _, p := range places {
		n := strings.ToLower(p.Name)
		if d, ok := near[n]; !ok || playerFrom(s, p) < d {
			near[n] = playerFrom(s, p)
		}
	}
	for _, p := range places {
		got, ok := realPlace(p.Name)
		if !ok || !strings.EqualFold(got.Name, p.Name) || playerFrom(s, got) > near[strings.ToLower(p.Name)] {
			t.Errorf("PHONE-35: %q leads to %q at %.0f m, want its nearest at %.0f m", p.Name, got.Name, playerFrom(s, got), near[strings.ToLower(p.Name)])
		}
	}
}

func Test_PHONE_35_RussianNameInEveryCase(t *testing.T) {
	placesAsMain(t)
	for want, forms := range map[string]string{
		"Kingpin Bowling":   "Боулинг-клуб «Воротила»|боулинг-клуба «Воротила»|Боулинг-клубе \"Воротила\"|боулинг-клубу Воротиле",
		"Port Gellhorn":     "Порт-Геллхорн|Порт-Геллхорна|Порт-Геллхорне",
		"7th Avenue Garage": "Гараж на 7-й авеню|гаражом на 7-й авеню|гараже на 7-ой авеню",
		"State Gallery":     "Государственная галерея|Государственной галерее|Государственную галерею",
	} {
		for _, lang := range []string{"ru", "en"} {
			withLanguage(t, lang, nil)
			for _, q := range strings.Split(forms, "|") {
				if got, ok := realPlace(q); !ok || got.Name != want {
					t.Errorf("PHONE-35: with %s %q leads to %q, want %q", lang, q, got.Name, want)
				}
			}
		}
	}
	for _, p := range places {
		ru, ok := placeRu(p.Name)
		if !ok {
			continue
		}
		got, ok := realPlace(ru)
		shown, _ := placeRu(got.Name)
		if bare := strings.NewReplacer("«", "", "»", ""); !ok || bare.Replace(shown) != bare.Replace(ru) && got.Name != ru {
			t.Errorf("PHONE-35: %q, the Russian name of %q, leads to %q", ru, p.Name, got.Name)
		}
	}
}

func Test_PHONE_35_StoredNameWinsAndTheNearestIsTaken(t *testing.T) {
	s := placesAsMain(t)
	if ru, _ := placeRu("Tamarro Bar"); ru != "Tamarro" {
		t.Fatalf("Tamarro Bar is %q in Russian", ru)
	}
	if got, _ := realPlace("Tamarro"); got.Name != "Tamarro" {
		t.Errorf("PHONE-35: Tamarro leads to %q", got.Name)
	}
	places = []Place{{Name: "Airfield"}, {Name: "Private Airfield", X: 3500}, {Name: "State Gallery", X: -900}, {Name: "State Gallery", X: 900}}
	for x, want := range map[float64]float64{-1000: -900, 1000: 900} {
		s.Player.X, s.Player.Y = x, 0
		for _, q := range []string{"State Gallery", "state gallery", "Государственной галерее"} {
			if got, _ := realPlace(q); got.X != want {
				t.Errorf("PHONE-35: from %.0f %q leads to %.0f, want %.0f", x, q, got.X, want)
			}
		}
	}
	if got, _ := realPlace("Private Airfield"); got.X != 3500 {
		t.Errorf("PHONE-35: Private Airfield leads to %q", got.Name)
	}
	if got, ok := realPlace("the Airfield"); !ok || got.Name != "Airfield" {
		t.Errorf("PHONE-35: upstream's search no longer finds the Airfield: %q", got.Name)
	}
	places = append(places, Place{Name: "Moreau", X: 5})
	for _, q := range []string{"море", "моря", "морю"} {
		if got, ok := realPlace(q); ok {
			t.Errorf("PHONE-35: the general word %q leads to %q", q, got.Name)
		}
	}
	if got, ok := realPlace("Клуб «Выдумка»"); ok {
		t.Errorf("PHONE-35: a made-up place leads to %q", got.Name)
	}
}

// oldPlaceNames returns the fixed list of old stored names, each with the one that replaced it.
func oldPlaceNames(t *testing.T) map[string]string {
	t.Helper()
	list, err := os.ReadFile("../tools/fork_place_old_names.tsv")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, row := range strings.Split(strings.TrimSpace(string(list)), "\n")[1:] {
		old, now, _ := strings.Cut(row, "\t")
		out[old] = now
	}
	if len(out) == 0 {
		t.Fatal("the list of old names is empty")
	}
	return out
}

// loadedPlaceNames returns every name the companion loads: places, streets, districts and the parts of an address.
func loadedPlaceNames() map[string]bool {
	loaded := map[string]bool{}
	for _, p := range places {
		loaded[p.Name], loaded[p.District], loaded[p.Region] = true, true, true
		for _, part := range strings.Split(p.Area, ",") {
			loaded[strings.TrimSpace(part)] = true
		}
	}
	for _, s := range rtSpots {
		loaded[s.Name] = true
	}
	for _, d := range rtDistricts {
		loaded[d.Name] = true
	}
	for _, n := range rtStreets {
		loaded[n] = true
	}
	return loaded
}

func Test_PHONE_39_NamesFile(t *testing.T) {
	placesAsMain(t)
	loaded, old := loadedPlaceNames(), oldPlaceNames(t)
	known := func(name string) bool { return loaded[name] || old[name] != "" }
	if !known("Kingpin Bowling") || !known("Bowling Kingpin") || known("Kingpin Bowlng") {
		t.Error("PHONE-39: a stored name, an old one or a mistyped one is taken for another kind")
	}
	for name, now := range old {
		if loaded[name] || !loaded[now] || forkPlaces[name] == "" || forkPlaces[name] != forkPlaces[now] {
			t.Errorf("PHONE-39: the old name %q = %q stands for %q = %q", name, forkPlaces[name], now, forkPlaces[now])
		}
	}
	if len(forkPlaces) == 0 {
		t.Fatal("PHONE-39: the names file is empty")
	}
	people := peopleNames()
	if !people["reyes"] || !people["luna"] {
		t.Fatal("PHONE-39: the mod's lists of people are not read")
	}
	for name, ru := range forkPlaces {
		if !known(name) {
			t.Errorf("PHONE-39: the companion loads no %q, and it is no old name", name)
		}
		if ru == "" || ru != strings.TrimSpace(ru) || name == "" || name != strings.TrimSpace(name) {
			t.Errorf("PHONE-39: %q = %q is empty or has a space at an end", name, ru)
		}
		if people[nameFold(name)] || people[nameFold(ru)] {
			t.Errorf("PHONE-39: %q = %q is a person's name", name, ru)
		}
	}
}

func Test_PHONE_45_OldNameLeadsToTheNearestOfItsRussianName(t *testing.T) {
	s := placesAsMain(t)
	near, listed := map[string]float64{}, map[string]bool{}
	for _, p := range places {
		listed[strings.ToLower(p.Name)] = true
		ru := forkPlaces[p.Name]
		if d, seen := near[ru]; ru != "" && (!seen || playerFrom(s, p) < d) {
			near[ru] = playerFrom(s, p)
		}
	}
	led := 0
	for name := range oldPlaceNames(t) {
		ru := forkPlaces[name]
		want, has := near[ru]
		if !has || listed[strings.ToLower(name)] {
			continue
		}
		led++
		if got, ok := placeByName(name); !ok || forkPlaces[got.Name] != ru && got.Name != ru || playerFrom(s, got) > want {
			t.Errorf("PHONE-45: %q leads to %q at %.0f m, want %q at %.0f m", name, got.Name, playerFrom(s, got), ru, want)
		}
	}
	if led == 0 {
		t.Error("PHONE-45: no old name leads to a place")
	}
	places = []Place{{Name: "Ocean Beach"}}
	if got, ok := placeByName("Bowling Kingpin"); ok {
		t.Errorf("PHONE-45: with no such place on the list the old name leads to %q", got.Name)
	}
}

func Test_PlacesShown(t *testing.T) {
	placesAsMain(t)
	withLanguage(t, "ru", nil)
	for text, want := range map[string]string{
		"": "",
		"Жду у Kingpin Bowling, не спи!":      "Жду у Боулинг-клуб «Воротила», не спи!",
		"near Kingpin Bowling, Port Gellhorn": "near Боулинг-клуб «Воротила», Порт-Геллхорн",
		"Capri Concert Hall and Capri":        "Capri Concert Hall and " + forkPlaces["Capri"],
		"West Vice-Dale County":               forkPlaces["West Vice-Dale County"],
		"Vice-Dale County":                    forkPlaces["Vice-Dale County"],
		"Склад Paper Boys, Paper Boys":        "Склад Paper Boys, Склад Paper Boys",
		"На складе Paper Boys":                "На складе Paper Boys",
		"Порт-Геллхорн":                       "Порт-Геллхорн",
		"Shorefront, Steal the Style":         forkPlaces["Shorefront"] + ", " + forkPlaces["Steal the Style"],
		"Kingpin Bowlings":                    "Kingpin Bowlings",
		"kingpin bowling":                     "kingpin bowling",
		"Kingpin. Bowling":                    "Kingpin. Bowling",
	} {
		if got := placesShown(text); got != want {
			t.Errorf("%q shows as %q, want %q", text, got, want)
		}
	}
	withLanguage(t, "en", nil)
	if got := placesShown("Kingpin Bowling"); got != "Kingpin Bowling" {
		t.Errorf("in English the name shows as %q", got)
	}
}

func Test_WithPlaces(t *testing.T) {
	placesAsMain(t)
	withLanguage(t, "ru", nil)
	msgs := []Msg{
		{Role: "system", Content: "Meet at Port Gellhorn or Capri Concert Hall."},
		{Role: "user", Content: "From Kingpin Bowling to Port Gellhorn, by Taco Jonudo."},
	}
	want := msgs[1].Content.(string) + placesNote + "\nPort Gellhorn = Порт-Геллхорн\nKingpin Bowling = Боулинг-клуб «Воротила»"
	got := withPlaces(msgs)
	if got[0] != msgs[0] || got[1].Content != want {
		t.Errorf("the request ends with %q", got[1].Content)
	}
	if strings.Contains(msgs[1].Content.(string), "PLACES") {
		t.Error("the caller's request changed")
	}
	for _, same := range [][]Msg{nil, {{Role: "user", Content: "Как дела?"}}, {{Role: "user", Content: "Taco Jonudo"}}} {
		if got := withPlaces(same); len(got) != len(same) || len(got) > 0 && got[0] != same[0] {
			t.Errorf("%v became %v", same, got)
		}
	}
	withLanguage(t, "en", nil)
	if got := withPlaces(msgs); got[1] != msgs[1] {
		t.Errorf("in English the request ends with %q", got[1].Content)
	}
}

func Test_PlaceInText(t *testing.T) {
	placesAsMain(t)
	places = append(places, Place{Name: "Luna", X: 2}, Place{Name: "Garage", X: 3})
	for text, want := range map[string]string{
		"Жду в боулинг-клубе «Воротила».": "Kingpin Bowling",
		"Я у Kingpin Bowling":                   "Kingpin Bowling",
		"Я у Juice Fruit, подходи":              "Juice Fruit Sign",
		"Сижу в Порт-Геллхорне":                 "Port Gellhorn",
		"Я в Порт-Геллхорне, у Juice Fruit":     "Juice Fruit Sign",
		"Я в Порт-Геллхорне, у Kingpin Bowling": "Kingpin Bowling",
		"Был на складе. Paper Boys играли":      "",
		"Вместе с тобой до последней минуты":    "",
		"Жду у «Волны», звони":                  "Waves",
		"волны сегодня большие":                 "",
		"Море сегодня тёплое":                   "",
		"Встретимся в Гараже":                   "Garage",
		"Живу в Моро":                           "Moreau",
		"Luna звонила":                          "",
		"Как дела?":                             "",
	} {
		got, ok := placeInText(text)
		if ok != (want != "") || got.Name != want {
			t.Errorf("%q names %q, want %q", text, got.Name, want)
		}
	}
}

func Test_NamesPlace(t *testing.T) {
	placesAsMain(t)
	for text, want := range map[string]bool{
		"Жду в боулинг-клубе «Воротила»": true,
		"Я у Juice Fruit":                 true,
		"Живу на Бэйпойнт-роуд":           true,
		"Сижу в баре":                     true,
		"Я в самом ближайшем баре":        true,
		"Стою у пляжа":                    true,
		"Бар закрыт":                      false,
		"Люблю магию":                     false,
		"магия какая-то":                  false,
		"Приходи, тут «Магия»":            true,
		"Как дела?":                       false,
		"Она дома, со мной всё в порядке": false,
	} {
		if got := mentionsPlace(text); got != want {
			t.Errorf("%q names a place: %v, want %v", text, got, want)
		}
	}
}

func Test_StreetHasNoPoint(t *testing.T) {
	placesAsMain(t)
	if got, ok := placeInText("Живу на Бэйпойнт-роуд"); ok {
		t.Errorf("a street leads to %q", got.Name)
	}
	if got, ok := placeByName("Port Gellhorn"); !ok || got.Category != "district" || math.Hypot(got.X, got.Y) == 0 {
		t.Errorf("a town leads to %+v", got)
	}
}

func Test_TALK_59_RussianNameSurvivesTheMergeOfDuplicates(t *testing.T) {
	placesAsMain(t)
	worldTestReset(t)
	identityStaff(t)
	withLanguage(t, "ru", nil)
	save := map[string]string{
		"world_registry.json": `{"version":1,"seeded":1,"next":1000,"properties":{
			"prop_00901":{"propertyId":"prop_00901","name":"Mezzasega Espresso","propertyType":"commercial","ownerType":"business","ownerId":"corp_tequesta_0",
				"access":"public","x":-901.9,"y":-1089.2,"z":0,"district":"Tequesta","place":"Mezzasega Espresso","source":"procedural","persistent":true,
				"createdAt":"2026-12-01T00:00:00Z","revision":1,"ownershipSource":"procedural"},
			"prop_00902":{"propertyId":"prop_00902","name":"Mezzasega Espresso - Tequesta","propertyType":"commercial","ownerType":"player","ownerId":"player",
				"access":"public","x":-899,"y":-1087.4,"z":0,"district":"Tequesta","place":"Mezzasega Espresso - Tequesta","source":"procedural","persistent":true,
				"ownerConfirmed":true,"createdAt":"2026-12-02T00:00:00Z","revision":1,"ownershipSource":"dashboard","previousOwnerId":"corp_tequesta_0"}}}`,
		"employees.json":     `{}`,
		"npcs.json":          `{}`,
		"quests/quests.json": `[]`,
	}
	for name, body := range save {
		path := filepath.Join(chainDir(), filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	wrMu.Lock()
	wr, wrPath = newWorldStore(), ""
	wrMu.Unlock()
	loadWorld()
	identityStaffPassForce()

	if got := canonicalPropertyID("prop_00901"); got != "prop_00902" {
		t.Fatalf("the duplicate is %q now, want the owned prop_00902", got)
	}
	const stored, shown = "Mezzasega Espresso - Tequesta", "Mezzasega Espresso – Текеста"
	if got := ownPlaceName(shown); got != stored {
		t.Errorf("ownPlaceName(%q) = %q, want %q", shown, got, stored)
	}
	if _, p, ok := playerPropertyByName(shown); !ok || p.ID != "prop_00902" {
		t.Errorf("%q finds %q (%v), want prop_00902", shown, p.ID, ok)
	}

	backups, err := filepath.Glob(filepath.Join(chainDir(), "backups", "identity-*"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("identity backups %v (%v), want one", backups, err)
	}
	for name, body := range save {
		got, err := os.ReadFile(filepath.Join(backups[0], filepath.Base(name)))
		if err != nil {
			t.Errorf("no backup of %s: %v", name, err)
			continue
		}
		if name != "world_registry.json" {
			if string(got) != body {
				t.Errorf("the backup of %s holds %s", name, got)
			}
			continue
		}
		var before worldStore
		if err := json.Unmarshal(got, &before); err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"prop_00901", "prop_00902"} {
			if p := before.Props[id]; p == nil || p.AliasOf != "" {
				t.Errorf("the backup of the registry holds %s as %+v, want it unmerged", id, p)
			}
		}
	}
}
