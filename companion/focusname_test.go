package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestFocusNameText(t *testing.T) {
	for in, want := range map[string]string{
		"Molly Reyes": "Molly Reyes", "João Conceição": "Joao Conceicao", "Ángela Núñez": "Angela Nunez", "A|B=C~r~": "A B C r",
		"  Ana\t Lee\n": "Ana Lee", "someone": "", "": "", "李": "", strings.Repeat("n", 90): strings.Repeat("n", focusNameLen),
		"José Muñoz": "Jose Munoz", "Jürgen Groß": "Jurgen Gross", "Æsa Øst": "Aesa Ost", "Łukasz Wójcik": "Lukasz Wojcik", "Paweł": "Pawel",
		"Şebnem Yıldız": "Sebnem Yildiz", "İpek": "Ipek", "Dvořák": "Dvorak", "Nguyễn Đức": "Nguyen Duc", "Ștefan": "Stefan", "Þóra": "Thora",
		"Jose\u0301": "Jose", "Ka\u02bbiulani": "Ka'iulani", "D\u2019Angelo": "D'Angelo", "Ana \U0001F600": "Ana",
		"Иван Петров": "", "김민준": "", "李 Wei": "", "Ana Петров": "",
	} {
		if got := focusNameText(in); got != want {
			t.Errorf("%q: %q, not %q", in, got, want)
		}
	}
}

func TestFocusNames(t *testing.T) {
	npcMu.Lock()
	oldN, oldE := npcs, byEntity
	npcs, byEntity = map[string]*NPC{}, map[string]string{}
	for id, name := range map[string]string{"b": "Bea", "a": "Ana", "far": "Far", "story": "Story", "named": "Named", "dog": "Dog", "none": "someone"} {
		npcs[id] = &NPC{Key: id, Name: name}
	}
	npcMu.Unlock()
	defer func() { npcMu.Lock(); npcs, byEntity = oldN, oldE; npcMu.Unlock() }()
	s := &Snapshot{Peds: []Ped{{ID: "b", Human: true, X: 1}, {ID: "a", Human: true, X: 2, Dead: true}, {ID: "far", Human: true, X: 60},
		{ID: "story", Human: true, Prot: true}, {ID: "named", Human: true, PC: 5}, {ID: "dog"}, {ID: "none", Human: true}, {ID: "unknown", Human: true}}}
	if got := focusNames(s); got != "a=Ana|b=Bea|named=Named" {
		t.Error(got)
	}
	npcMu.Lock()
	made := npcs["unknown"] != nil
	for i := 0; i < 50; i++ {
		id := fmt.Sprintf("p%02d", i)
		npcs[id] = &NPC{Key: id, Name: "N"}
		s.Peds = append(s.Peds, Ped{ID: id, Human: true, X: 3 + float64(i)/10})
	}
	npcMu.Unlock()
	if made {
		t.Error("a person was made just to be named")
	}
	got := strings.Split(focusNames(s), "|")
	if len(got) != focusNamesMax || got[0] != "a=Ana" || got[len(got)-1] != "p28=N" { // the nearest
		t.Error(len(got), got)
	}
	if focusNames(nil) != "" {
		t.Error("nothing to read")
	}
}

// On for everyone, a config.json from before it included; and it can be switched off.
func TestFocusNamesSetting(t *testing.T) {
	c := defaultConfig()
	if !c.FocusNames || json.Unmarshal([]byte(`{"interact_menu":false}`), &c) != nil || !c.FocusNames {
		t.Error("not on by default")
	}
	if json.Unmarshal([]byte(`{"focus_names":false}`), &c) != nil || c.FocusNames {
		t.Error("can't be switched off")
	}
	for _, r := range gsRows {
		if r.Key == "focus_names" {
			return
		}
	}
	t.Error("not on the game's settings page")
}
