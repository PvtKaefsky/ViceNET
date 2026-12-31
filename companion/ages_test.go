package main

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// setGameDate: the game's date for one test ("" = not known).
func setGameDate(t *testing.T, day string) {
	t.Helper()
	var d time.Time
	if day != "" {
		var err error
		if d, err = time.Parse("2006-01-02", day); err != nil {
			t.Fatal(err)
		}
	}
	gameDateMu.Lock()
	was, seen := gameDateNow, gameDateSeen
	gameDateNow, gameDateSeen = d, time.Time{}
	gameDateMu.Unlock()
	t.Cleanup(func() {
		gameDateMu.Lock()
		gameDateNow, gameDateSeen = was, seen
		gameDateMu.Unlock()
	})
}

func ageChain(t *testing.T, chain string) {
	t.Helper()
	oldBase, oldChain := baseDir, C().SaveChain
	baseDir = t.TempDir()
	cfgMu.Lock()
	cfg.SaveChain = chain
	cfgMu.Unlock()
	if err := os.MkdirAll(chainDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	npcMu.Lock()
	oldNPCs, oldEnt := npcs, byEntity
	npcs, byEntity = map[string]*NPC{}, map[string]string{}
	npcMu.Unlock()
	t.Cleanup(func() {
		npcMu.Lock()
		npcs, byEntity = oldNPCs, oldEnt
		npcMu.Unlock()
		cfgMu.Lock()
		cfg.SaveChain = oldChain
		cfgMu.Unlock()
		baseDir = oldBase
	})
}

func snapOn(y, mon0, d int) *Snapshot {
	s := &Snapshot{}
	s.Clock.Yr, s.Clock.Mon, s.Clock.Day = y, mon0, d
	return s
}

func ageOfKey(k string) int {
	npcMu.Lock()
	defer npcMu.Unlock()
	return npcs[k].Age
}

// The reported case: made in 2019, read back seven years older. The store is read before the game connects.
func TestAgesFollowGameDate(t *testing.T) {
	ageChain(t, "ages")
	b, _ := json.Marshal(map[string]*NPC{
		"a": {Key: "a", Name: "Ana Ruiz", Persistent: true, Age: 35, DOB: "1991-05-02"},
		"b": {Key: "b", Name: "Bo Reed", Persistent: true, Age: 44},
	})
	if err := os.WriteFile(npcStorePath(), b, 0o644); err != nil {
		t.Fatal(err)
	}
	loadGameDate()
	loadNPCStore()
	if a := ageOfKey("a"); a != 35 {
		t.Fatalf("no date known: the saved age changed to %d", a)
	}
	noteGameDate(snapOn(2019, 10, 20))
	if !todayInGame().IsZero() {
		t.Fatal("one snapshot alone decided the date")
	}
	noteGameDate(snapOn(2019, 10, 20))
	if a, b := ageOfKey("a"), ageOfKey("b"); a != 28 || b != 44 {
		t.Fatalf("ages %d and %d, want 28 and (no birth date) 44", a, b)
	}
	// the next start: the date comes from the save, before the game connects
	npcMu.Lock()
	npcs = map[string]*NPC{}
	npcMu.Unlock()
	loadGameDate()
	loadNPCStore()
	if a := ageOfKey("a"); a != 28 {
		t.Fatalf("read back with the saved date: %d", a)
	}
	// a birthday, then an older game save
	for _, c := range []struct{ y, m, d, want int }{{2020, 4, 2, 29}, {2019, 10, 20, 28}} {
		noteGameDate(snapOn(c.y, c.m, c.d))
		noteGameDate(snapOn(c.y, c.m, c.d))
		if a := ageOfKey("a"); a != c.want {
			t.Fatalf("%d-%d-%d: age %d, want %d", c.y, c.m+1, c.d, a, c.want)
		}
	}
	// dates that can't be: nothing moves
	for _, s := range []*Snapshot{nil, {}, snapOn(1900, 0, 1), snapOn(2026, 3, 0), snapOn(2026, 3, 40)} {
		noteGameDate(s)
		noteGameDate(s)
	}
	if got := todayInGame().Format("2006-01-02"); got != "2019-11-20" {
		t.Fatalf("date moved to %s", got)
	}
	// another chain starts without a date of its own
	cfgMu.Lock()
	cfg.SaveChain = "other"
	cfgMu.Unlock()
	loadGameDate()
	if !todayInGame().IsZero() {
		t.Fatal("the other chain got this one's date")
	}
}

func TestBadGameDateFile(t *testing.T) {
	ageChain(t, "ages")
	for _, body := range []string{"\x00\x00\x00", `{"date":"soon"}`, `{"date":"0001-01-01"}`} {
		if err := os.WriteFile(gameDateFile(), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		loadGameDate()
		if !todayInGame().IsZero() {
			t.Fatalf("%q was taken as a date", body)
		}
	}
}

// Whoever is made with an age has that age today in the game, whatever the birthday.
func TestBirthDateGivesTheAge(t *testing.T) {
	for _, day := range []string{"2019-01-01", "2019-06-15", "2019-12-31", "2020-02-29"} {
		setGameDate(t, day)
		for m := time.January; m <= time.December; m++ {
			for _, d := range []int{1, 15, 28} {
				if a := ageOnDate(birthDateFor(18, m, d).Format("2006-01-02"), todayInGame()); a != 18 {
					t.Fatalf("game %s, birthday %d/%d: %d", day, m, d, a)
				}
			}
		}
		if a := ageOnDate(dobFor(NPC{Key: "x" + day, Age: 40}, ""), todayInGame()); a != 40 {
			t.Fatalf("dobFor on %s: %d", day, a)
		}
	}
	if got := dobFor(NPC{Key: "y", Age: 30}, "1989-03-04"); got != "1989-03-04" {
		t.Fatalf("a bio's date that fits the game's year was replaced by %s", got)
	}
}

// The adult check counts on the game's date too, and refuses when in doubt.
func TestAdultCheckOnGameDate(t *testing.T) {
	for _, c := range []struct {
		today, dob string
		age        int
		want       bool
	}{
		{"2019-11-20", "2003-02-01", 23, false}, // 23 on the PC's clock, 16 in the game
		{"2019-11-20", "2021-02-01", 30, false}, // not born yet: never an adult
		{"2019-11-20", "2001-11-20", 18, true},
		{"2019-11-20", "2001-11-21", 18, false},
		{"2019-11-20", "1990-01-01", 17, false}, // the record's own age still refuses
		{"", "2001-06-01", 25, false},           // date unknown: the start of 2019
		{"", "1990-01-01", 29, true},
	} {
		setGameDate(t, c.today)
		if got := romAdult(NPC{Key: "z", Age: c.age, DOB: c.dob}); got != c.want {
			t.Errorf("game %q, born %s, age %d: %v", c.today, c.dob, c.age, got)
		}
	}
}

// The age the vision model saw stays theirs: the date of birth is made from it, and reading the store again gives
// the same age. Without one, the age they have is used the same way.
func TestVisionAgeStays(t *testing.T) {
	for _, c := range []struct {
		name string
		n    NPC
		ap   Appearance
		want int
	}{
		{"seen", NPC{Age: 30}, Appearance{ApparentAge: 47}, 47},
		{"not seen", NPC{Age: 30}, Appearance{}, 30},
		{"not an age", NPC{Age: 30}, Appearance{ApparentAge: 7}, 30},
		{"family", NPC{Age: 22, FamilyAgeLocked: true}, Appearance{ApparentAge: 47}, 22},
	} {
		ageChain(t, "ages")
		noteGameDate(snapOn(2019, 10, 20))
		noteGameDate(snapOn(2019, 10, 20))
		age := personaAge(c.n, c.ap)
		if age != c.want {
			t.Fatalf("%s: %d, want %d", c.name, age, c.want)
		}
		n := c.n
		n.Key, n.Name, n.Persistent, n.Age, n.Appearance = "a", "Ana Ruiz", true, age, c.ap
		n.DOB = birthDateFor(age, time.December, 28).Format("2006-01-02") // the birthday is still to come
		if want := time.Date(2019-c.want-1, time.December, 28, 0, 0, 0, 0, time.UTC).Format("2006-01-02"); n.DOB != want {
			t.Fatalf("%s: born %s, want %s", c.name, n.DOB, want)
		}
		b, _ := json.Marshal(map[string]*NPC{"a": &n})
		if err := os.WriteFile(npcStorePath(), b, 0o644); err != nil {
			t.Fatal(err)
		}
		loadGameDate()
		loadNPCStore()
		if a := ageOfKey("a"); a != c.want {
			t.Fatalf("%s: read back as %d, want %d", c.name, a, c.want)
		}
	}
}

// Someone made an adult on the PC's clock whose date of birth says under 18 in the game: their age stays and the
// year of birth moves. Whoever may really be under 18 follows their date of birth, and stays refused.
func TestAdultsMadeOnThePCsClock(t *testing.T) {
	ageChain(t, "ages")
	const dob = "2003-04-14" // 23 in 2026, 16 on the game's date
	b, _ := json.Marshal(map[string]*NPC{
		"adult":  {Key: "adult", Persistent: true, Age: 23, DOB: dob, Bio: &Bio{DateOfBirth: dob}},
		"bio":    {Key: "bio", Persistent: true, Age: 23, Bio: &Bio{DateOfBirth: dob}},
		"seen":   {Key: "seen", Persistent: true, Age: 23, DOB: dob, Appearance: Appearance{ApparentAge: 31}},
		"looks":  {Key: "looks", Persistent: true, Age: 23, DOB: dob, Appearance: Appearance{ApparentAge: 16}},
		"quick":  {Key: "quick", Persistent: true, Age: 23, DOB: dob, Quick: &QuickBio{Age: 17}},
		"family": {Key: "family", Persistent: true, Age: 23, DOB: dob, FamilyAgeLocked: true},
		"minor":  {Key: "minor", Persistent: true, Age: 16, DOB: dob},
		"typed":  {Key: "typed", Persistent: true, Age: 23, DOB: "1990-01-01"},
		"older":  {Key: "older", Persistent: true, Age: 35, DOB: "1991-05-02"},
	})
	if err := os.WriteFile(npcStorePath(), b, 0o644); err != nil {
		t.Fatal(err)
	}
	loadGameDate()
	loadNPCStore()
	npcMu.Lock()
	npcs["typed"].DOB = dob // typed in the dashboard before the game ever connected
	typedDOB(npcs["typed"], "1990-01-01")
	npcMu.Unlock()
	check := func(when string, want map[string]int, born map[string]string) {
		t.Helper()
		npcMu.Lock()
		defer npcMu.Unlock()
		for k, w := range want {
			n := *npcs[k]
			if n.Age != w || romAdult(n) != (w >= 18) {
				t.Errorf("%s: %s is %d (adult %v), want %d", when, k, n.Age, romAdult(n), w)
			}
			if b := born[k]; b != "" && npcDOB(n) != b {
				t.Errorf("%s: %s born %s, want %s", when, k, npcDOB(n), b)
			}
			if n.Bio != nil && n.Bio.DateOfBirth != npcDOB(n) {
				t.Errorf("%s: %s has two dates of birth", when, k)
			}
		}
	}
	born := map[string]string{"adult": "1996-04-14", "bio": "1996-04-14", "seen": "1988-04-14", "looks": dob,
		"quick": dob, "family": dob, "minor": dob, "typed": dob, "older": "1991-05-02"}
	noteGameDate(snapOn(2019, 10, 20))
	noteGameDate(snapOn(2019, 10, 20))
	check("first date", map[string]int{"adult": 23, "bio": 23, "seen": 31, "looks": 16, "quick": 16, "family": 16,
		"minor": 16, "typed": 16, "older": 28}, born)
	// only once: an adult who is under 18 again in an older game save isn't moved
	npcMu.Lock()
	npcs["late"] = &NPC{Key: "late", Persistent: true, Age: 18, DOB: "2001-11-01"}
	npcMu.Unlock()
	noteGameDate(snapOn(2019, 8, 1))
	noteGameDate(snapOn(2019, 8, 1))
	check("older save", map[string]int{"adult": 23, "late": 17, "minor": 16}, map[string]string{"late": "2001-11-01"})
}
