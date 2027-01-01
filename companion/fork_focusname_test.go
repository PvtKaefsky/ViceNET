package main

import (
	"strings"
	"sync"
	"testing"
	"time"
)

type focusPerson struct{ id, name string }

func focusScene(t *testing.T, people ...focusPerson) *Snapshot {
	t.Helper()
	npcMu.Lock()
	oldN, oldE := npcs, byEntity
	npcs, byEntity = map[string]*NPC{}, map[string]string{}
	s := &Snapshot{}
	for i, p := range people {
		npcs[p.id] = &NPC{Key: p.id, Name: p.name}
		s.Peds = append(s.Peds, Ped{ID: p.id, Human: true, X: 1 + float64(i)/10})
	}
	npcMu.Unlock()
	t.Cleanup(func() { npcMu.Lock(); npcs, byEntity = oldN, oldE; npcMu.Unlock() })
	return s
}

var focusMixed = []focusPerson{{"a", "Михаил"}, {"b", "Ray Reyes"}, {"c", "Jane Doe"}, {"d", "Ángela"}, {"e", "李"}}

func namesAsked() int {
	nameMu.Lock()
	defer nameMu.Unlock()
	return len(nameAsks)
}

func Test_CYRNAME_15_FocusMenuNamesInRussian(t *testing.T) {
	withNames(t, "ru")
	st := withNameAI(t, "Рэй Рейес", 0)
	withForm(t, "Ray Reyes", "Рэй Рейес")
	s := focusScene(t, focusMixed...)
	if got, want := focusNames(s), "a=Михаил|b=Рэй Рейес|c=Jane Doe|d=Angela"; got != want {
		t.Errorf("%q, not %q", got, want)
	}
	if namesAsked() != 0 || st.calls() != 0 {
		t.Error("meta was asked for somebody not looked at")
	}
}

func Test_CYRNAME_16_AsksOnlyForThePersonLookedAt(t *testing.T) {
	withNames(t, "ru")
	st := withNameAI(t, "Боб Стоун", 0)
	st.mu.Lock()
	release := sync.OnceFunc(st.mu.Unlock)
	defer release()
	withForm(t, "Ray Reyes", "Рэй")
	people := []focusPerson{{"cut", "Ray Reyes"}, {"look", "Bob Stone"}}
	for i := 0; len(people) < focusNamesMax; i++ {
		people = append(people, focusPerson{"p" + string(rune('A'+i)), "Person " + string(rune('A'+i))})
	}
	s := focusScene(t, people...)
	s.Player.Aim = "look"
	for range 2 {
		got := "|" + focusNames(s) + "|"
		if !strings.Contains(got, "|cut=Рэй|") || !strings.Contains(got, "|look=Bob Stone|") || !strings.Contains(got, "|pA=Person A|") {
			t.Fatal(got)
		}
		if n := strings.Count(got, "="); n != focusNamesMax {
			t.Fatal(n, got)
		}
	}
	nameMu.Lock()
	a := nameAsks["Bob Stone"]
	busy := a != nil && a.busy
	nameMu.Unlock()
	if !busy {
		t.Fatal("the list waited for meta, or meta was not asked for the person looked at")
	}
	if namesAsked() != 1 {
		t.Fatal("meta asked for", namesAsked(), "names")
	}
	release()
	nameIdle(t, "Bob Stone")
	if got := focusNames(s); !strings.Contains(got, "look=Боб Стоун") || st.calls() != 1 {
		t.Error(st.calls(), got)
	}
}

func Test_CYRNAME_17_LongNameCutAtALetter(t *testing.T) {
	withNames(t, "ru")
	withNameAI(t, "x", 0)
	const long = "Александра Константиновна Преображенская"
	withForm(t, "Alexandra Preobrazhenskaya", long)
	s := focusScene(t, focusPerson{"a", long}, focusPerson{"b", strings.Repeat("ж", 30)}, focusPerson{"c", "Alexandra Preobrazhenskaya"})
	want := "a=Александра|b=" + strings.Repeat("ж", 23) + "|c=Александра"
	if got := focusNames(s); got != want {
		t.Errorf("%q, not %q", got, want)
	}
	for _, c := range []struct{ in, out string }{
		{strings.Repeat("ж", 23) + " я", strings.Repeat("ж", 23)},
		{strings.Repeat("ж", 20) + " abcdef", strings.Repeat("ж", 20) + " abcdef"},
		{strings.Repeat("ж", 20) + " abcdef я", strings.Repeat("ж", 20) + " abcdef"},
		{strings.Repeat("ж", 20) + " abcdefg", strings.Repeat("ж", 20)},
	} {
		if got := focusFit(c.in); got != c.out {
			t.Errorf("%q: %q (%d bytes), not %q", c.in, got, len(got), c.out)
		}
	}
}

func Test_CYRNAME_18_CommandMarksAreSpaces(t *testing.T) {
	withNames(t, "ru")
	withNameAI(t, "x", 0)
	withForm(t, "Ray Reyes", "Рэй|=~<>Рейес")
	s := focusScene(t, focusPerson{"a", "Анна|Мария"}, focusPerson{"b", "Пётр = Ким"}, focusPerson{"c", "~Олег~<Ян>"},
		focusPerson{"d", "Ли\x04Ван\x7fЮ\u009fА"}, focusPerson{"e", "Ray Reyes"}, focusPerson{"f", "someone"})
	s.Player.Aim = "f"
	want := "a=Анна Мария|b=Пётр Ким|c=Олег Ян|d=Ли Ван Ю А|e=Рэй Рейес"
	if got := focusNames(s); got != want {
		t.Errorf("%q, not %q", got, want)
	}
	if namesAsked() != 0 {
		t.Error("meta asked for someone")
	}
}

func Test_CYRNAME_19_OtherLanguagesAsUpstream(t *testing.T) {
	for _, code := range []string{"en", "de"} {
		t.Run(code, func(t *testing.T) {
			withNames(t, "ru")
			st := withNameAI(t, "Рэй Рейес", 0)
			withForm(t, "Ray Reyes", "Рэй Рейес")
			updateConfig(func(c *Config) { c.Language = code })
			s := focusScene(t, focusMixed...)
			s.Player.Aim = "c"
			if got, want := focusNames(s), "b=Ray Reyes|c=Jane Doe|d=Angela"; got != want {
				t.Errorf("%q, not %q", got, want)
			}
			if namesAsked() != 0 || st.calls() != 0 {
				t.Error("meta was asked")
			}
		})
	}
}

func Test_CYRNAME_15_FocusNamesLeaveNpcMuFree(t *testing.T) {
	for _, c := range []struct{ name, aim string }{{"cached form", ""}, {"person looked at", "a"}} {
		t.Run(c.name, func(t *testing.T) {
			withNames(t, "ru")
			withNameAI(t, "x", 0)
			withForm(t, "Ray Reyes", "Рэй Рейес")
			s := focusScene(t, focusPerson{"a", "Ray Reyes"})
			s.Player.Aim = c.aim
			i18nMu.Lock()
			release := sync.OnceFunc(i18nMu.Unlock)
			defer release()
			got, free := make(chan string, 1), make(chan struct{})
			go func() { got <- focusNames(s) }()
			time.Sleep(100 * time.Millisecond)
			go func() {
				npcMu.Lock()
				defer npcMu.Unlock()
				close(free)
			}()
			select {
			case <-free:
			case <-time.After(5 * time.Second):
				t.Error("npcMu is held while focusNames waits for the name cache")
			}
			if len(got) != 0 {
				t.Error("focusNames did not wait for the name cache")
			}
			release()
			if names := <-got; names != "a=Рэй Рейес" {
				t.Error(names)
			}
			<-free
		})
	}
}
