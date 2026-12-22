package main

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func Test_RUORD_10_ClothesAndWeapons(t *testing.T) {
	youthCatalogue(t)
	for ru, en := range map[string]string{"чёрная футболка": "black t-shirt", "красная шляпа": "red hat", "Белое платье": "white dress", "джинсовая куртка": "denim jacket", "синие джинсы": "blue jeans",
		"солнечные очки": "sunglasses", "серые кроссовки": "grey sneakers", "серебряные серьги": "silver earrings", "чёрное нижнее бельё": "black underwear", "вечернее платье": "dress"} {
		if got, want := parseClothDesc(ru), parseClothDesc(en); got.kind != want.kind || !reflect.DeepEqual(got.colours, want.colours) || !reflect.DeepEqual(got.cats, want.cats) {
			t.Errorf("%q is read as %+v, %q as %+v", ru, got, en, want)
		}
		r, ok := findCloth(ru, false, nil)
		e, _ := findCloth(en, false, nil)
		if !ok || r.Category != e.Category {
			t.Errorf("%q: %s %s, %q: %s %s", ru, r.Category, r.Name, en, e.Category, e.Name)
		}
	}
	if got := splitPieces("чёрная футболка и красная шляпа"); len(got) != 2 {
		t.Errorf("two pieces are read as %q", got)
	}
	for in, want := range map[string]string{"сердце на футболке": "сердце on t-shirt", "синтетическая куртка": "синтетическая jacket", "белка": "белка", "маскировка": "маскировка", "каскад": "каскад",
		"серая рубашка": "grey shirt", "синюю юбочку": "blue skirt", "кожаных перчаток": "leather gloves", "трусики": "panties", "босоножки": "sandals"} {
		if got := enClothes(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	if got := enClothes("Black T-shirt"); got != "Black T-shirt" {
		t.Errorf("English changed to %q", got)
	}
	old := baseDir
	baseDir, _ = filepath.Abs("..")
	defer func() { baseDir = old }()
	for w, want := range map[string]bool{"пистолет": true, "Нож": true, "дробовиком": true, "gun": true, "телефон": false, "битва": false, "ножницы": false, "сигареты": false} {
		if got := isWeaponWord(w); got != want {
			t.Errorf("%q: %v", w, got)
		}
	}
}

func Test_RUORD_11_LanguageNote(t *testing.T) {
	withLanguage(t, "ru", nil)
	note := langNote()
	for _, want := range []string{"names an item or clothes in English", "A diary entry is written in Russian", "overrides any instruction above to write it in English"} {
		if !strings.Contains(note, want) {
			t.Errorf("no %q in %q", want, note)
		}
	}
}
