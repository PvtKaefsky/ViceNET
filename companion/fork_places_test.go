package main

import (
	"math"
	"strings"
	"sync"
	"testing"
)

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
		"Bowling Kingpin":   "Боулинг-клуб «Воротила»|боулинг-клуба «Воротила»|Боулинг-клубе \"Воротила\"|боулинг-клубу Воротиле",
		"Port Gellhorn":     "Порт-Геллхорн|Порт-Геллхорна|Порт-Геллхорне",
		"Garage 7th Avenue": "Гараж на 7-й авеню|гаражом на 7-й авеню|гараже на 7-ой авеню",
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
	if ru, _ := placeRu("Bar Tamarro"); ru != "Tamarro" {
		t.Fatalf("Bar Tamarro is %q in Russian", ru)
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

func Test_PHONE_39_NamesFile(t *testing.T) {
	placesAsMain(t)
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
	if len(forkPlaces) == 0 {
		t.Fatal("PHONE-39: the names file is empty")
	}
	people := peopleNames()
	if !people["reyes"] || !people["luna"] {
		t.Fatal("PHONE-39: the mod's lists of people are not read")
	}
	for name, ru := range forkPlaces {
		if !loaded[name] {
			t.Errorf("PHONE-39: the companion loads no %q", name)
		}
		if ru == "" || ru != strings.TrimSpace(ru) || name == "" || name != strings.TrimSpace(name) {
			t.Errorf("PHONE-39: %q = %q is empty or has a space at an end", name, ru)
		}
		if people[nameFold(name)] || people[nameFold(ru)] {
			t.Errorf("PHONE-39: %q = %q is a person's name", name, ru)
		}
	}
}

func Test_PlacesShown(t *testing.T) {
	placesAsMain(t)
	withLanguage(t, "ru", nil)
	for text, want := range map[string]string{
		"": "",
		"Жду у Bowling Kingpin, не спи!":      "Жду у Боулинг-клуб «Воротила», не спи!",
		"near Bowling Kingpin, Port Gellhorn": "near Боулинг-клуб «Воротила», Порт-Геллхорн",
		"Capri Concert Hall and Capri":        "Capri Concert Hall and " + forkPlaces["Capri"],
		"District Vice-Dale (West)":           forkPlaces["District Vice-Dale (West)"],
		"District Vice-Dale":                  forkPlaces["District Vice-Dale"],
		"Склад Paper Boys, Paper Boys":        "Склад Paper Boys, Склад Paper Boys",
		"На складе Paper Boys":                "На складе Paper Boys",
		"Порт-Геллхорн":                       "Порт-Геллхорн",
		"Shorefront, Steal the Style":         forkPlaces["Shorefront"] + ", " + forkPlaces["Steal the Style"],
		"Bowling Kingpins":                    "Bowling Kingpins",
		"bowling kingpin":                     "bowling kingpin",
		"Bowling. Kingpin":                    "Bowling. Kingpin",
	} {
		if got := placesShown(text); got != want {
			t.Errorf("%q shows as %q, want %q", text, got, want)
		}
	}
	withLanguage(t, "en", nil)
	if got := placesShown("Bowling Kingpin"); got != "Bowling Kingpin" {
		t.Errorf("in English the name shows as %q", got)
	}
}

func Test_WithPlaces(t *testing.T) {
	placesAsMain(t)
	withLanguage(t, "ru", nil)
	msgs := []Msg{
		{Role: "system", Content: "Meet at Port Gellhorn or Capri Concert Hall."},
		{Role: "user", Content: "From Bowling Kingpin to Port Gellhorn, by Taco Jonudo."},
	}
	want := msgs[1].Content.(string) + placesNote + "\nPort Gellhorn = Порт-Геллхорн\nBowling Kingpin = Боулинг-клуб «Воротила»"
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
		"Жду в боулинг-клубе «Воротила».": "Bowling Kingpin",
		"Я у Bowling Kingpin":                   "Bowling Kingpin",
		"Я у Juice Fruit, подходи":              "Juice Fruit Sign",
		"Сижу в Порт-Геллхорне":                 "Port Gellhorn",
		"Я в Порт-Геллхорне, у Juice Fruit":     "Juice Fruit Sign",
		"Я в Порт-Геллхорне, у Bowling Kingpin": "Bowling Kingpin",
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
		if got := namesPlace(text); got != want {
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
