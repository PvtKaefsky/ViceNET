package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The names in gamedata/runtime are the game's English text, and the rules that go by a name still work with them.
func TestRuntimeNamesEnglish(t *testing.T) {
	old := baseDir
	baseDir = ".."
	defer func() { baseDir = old }()
	loadRuntimeData()
	if len(rtStreets) == 0 {
		t.Skip("no runtime data:", rtStatus)
	}
	names := map[string]bool{}
	for _, n := range rtWeapons {
		names[n] = true
	}
	for _, s := range rtSpots {
		names[s.Name] = true
	}
	for _, d := range rtDistricts {
		names[d.Name] = true
	}
	for _, n := range []string{"Crowbar", "Unarmed", "Downtown", "Crosstown", "Decor District", "Stockyard", "South Kelly County", "Waning Sands"} {
		if !names[n] {
			t.Errorf("%q isn't in the runtime data", n)
		}
	}

	// whole words that are only in the Portuguese text ("Navio de Lixo", "Casa de Empeño" are names in English too)
	bad := []string{"posto", "loja", "apto.", "restaurante", "desarmado", "veículo", "carro", "praia", "distrito", "oficina", "mercado", "leste", "oeste"}
	files, _ := filepath.Glob(filepath.Join("..", "gamedata", "runtime", "locations", "*.tsv"))
	for _, f := range append(files, filepath.Join("..", "gamedata", "runtime", "streets.tsv"), filepath.Join("..", "gamedata", "runtime", "districts.tsv"),
		filepath.Join("..", "gamedata", "runtime", "vehicles.tsv"), filepath.Join("..", "gamedata", "runtime", "items", "weapons_and_variants.tsv")) {
		if _, err := os.Stat(f); err != nil {
			t.Fatal(err)
		}
		readTSV(f, func(c []string) {
			for _, x := range c {
				l := " " + strings.ToLower(x) + " "
				for _, w := range bad {
					if strings.Contains(l, " "+w+" ") {
						t.Errorf("%s: %q is Portuguese", filepath.Base(f), x)
					}
				}
			}
		})
	}

	// the vehicle classes are compared by their text
	kinds := map[string]string{}
	for k, v := range rtVehicles {
		kinds[v.Class] = vehKind(v.Class)
		four := carSeatsFour(k)
		switch v.Class {
		case "Motorcycle", "Bicycle", "Scooter", "Quad Bike", "Watercraft", "Aircraft":
			if four {
				t.Errorf("%s (%s) counts as a car for four", v.Name, v.Class)
			}
		case "Car", "Van", "Pickup":
			if !four {
				t.Errorf("%s (%s) doesn't count as a car for four", v.Name, v.Class)
			}
		}
	}
	for class, want := range map[string]string{"Car": "car", "Pickup": "pickup", "Van": "van", "Motorcycle": "motorbike", "Scooter": "scooter",
		"Truck": "truck", "Off-Road Vehicle": "off-roader", "Motorhome": "motorhome", "Quad Bike": "quad bike"} {
		if got, ok := kinds[class]; !ok || got != want {
			t.Errorf("class %q: kind %q (in the data: %v), want %q", class, got, ok, want)
		}
	}
	if !isUnarmedHash(0x5595784F) {
		t.Errorf("unarmed hash is %q", weaponName(0x5595784F))
	}
}
