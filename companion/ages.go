package main

// Ages are counted on the GAME's date. They were counted on the PC's clock, while becoming persistent makes the date
// of birth for the game's year: everyone came out years too old as soon as the store was read, also those whose age
// the vision model had read off a close-up.
//
// The store is read before the game connects, so the last game date is kept with the save chain (gamedate.json).
// While no date is known at all, saved ages stay as they are.

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	gameDateMu   sync.Mutex
	gameDateNow  time.Time // the date ages are counted on; zero while none is known
	gameDateSeen time.Time // the last snapshot's date: a date counts once two snapshots in a row carry it
)

// unknownGameDate stands in where a date is needed and none is known: the start of the game's year, the
// youngest anyone can be in it (what the adult checks need).
var unknownGameDate = time.Date(2019, time.January, 1, 0, 0, 0, 0, time.UTC)

func gameDateFile() string { return filepath.Join(chainDir(), "gamedate.json") }

type gameDateRec struct {
	Date string `json:"date"`
}

// loadGameDate: this chain's last known game date (none: zero, ages stay as saved).
func loadGameDate() {
	var d time.Time
	if b, err := readSave(gameDateFile()); err == nil {
		var r gameDateRec
		if json.Unmarshal(b, &r) == nil {
			if t, err := time.Parse("2006-01-02", r.Date); err == nil && plausibleGameYear(t.Year()) {
				d = t
			}
		}
	}
	gameDateMu.Lock()
	gameDateNow, gameDateSeen = d, time.Time{}
	gameDateMu.Unlock()
}

func plausibleGameYear(y int) bool { return y > 1970 && y < 2100 }

// noteGameDate takes the date of a world snapshot. A new day is saved and everyone's age follows it.
func noteGameDate(s *Snapshot) {
	if s == nil || !plausibleGameYear(s.Clock.Yr) || s.Clock.Day < 1 || s.Clock.Day > 31 {
		return
	}
	d := time.Date(s.Clock.Yr, time.Month(month0(s.Clock.Mon)+1), s.Clock.Day, 0, 0, 0, 0, time.UTC)
	gameDateMu.Lock()
	steady := d.Equal(gameDateSeen)
	gameDateSeen = d
	if !steady || d.Equal(gameDateNow) {
		gameDateMu.Unlock()
		return
	}
	first := gameDateNow.IsZero()
	gameDateNow = d
	gameDateMu.Unlock()
	if first {
		if n := redateAdults(d); n > 0 {
			logf("ages: %d dates of birth moved to the game's year, their ages stay", n)
		}
	}
	b, _ := json.Marshal(gameDateRec{d.Format("2006-01-02")})
	_ = writeSave(gameDateFile(), b)
	if n := resyncAges(); n > 0 {
		logf("ages: %d corrected on the game's date, %s", n, d.Format("2006-01-02"))
	}
}

// redateAdults runs once, when a chain gets its first game date. Someone made an adult on the PC's clock can have a
// date of birth that says under 18 in the game's year (23 in 2026, born in 2003: 16 in 2019). Their age stays, and
// the date of birth moves to the year that gives it. Not for anyone who may really be under 18: a look or a quick
// bio that says so, or an age their family set. They follow their date of birth.
func redateAdults(today time.Time) (changed int) {
	npcMu.Lock()
	defer npcMu.Unlock()
	minor := func(age int) bool { return age > 0 && age < 18 }
	for _, n := range npcs {
		b, err := time.Parse("2006-01-02", strings.TrimSpace(npcDOB(*n)))
		if err != nil || n.Age < 18 || n.FamilyAgeLocked || ageOnDate(b.Format("2006-01-02"), today) >= 18 || b.AddDate(18, 0, 0).After(time.Now()) ||
			minor(n.Appearance.ApparentAge) || n.Quick != nil && minor(n.Quick.Age) {
			continue
		}
		age := personaAge(*n, n.Appearance) // an age the vision model saw comes first here too
		if age < 18 {
			continue
		}
		n.DOB = birthDateFor(age, b.Month(), b.Day()).Format("2006-01-02")
		syncAgeToDOB(n)
		changed++
	}
	return changed
}

// typedDOB: a date of birth someone typed counts as it is. When it says under 18 the age follows at once, also
// while no game date is known, so redateAdults never moves it.
func typedDOB(n *NPC, before string) {
	if npcDOB(*n) != before && underageByBirth(*n) {
		n.Age = max(1, ageOnDate(npcDOB(*n), gameDateOrStart()))
	}
}

// resyncAges: every age that doesn't fit its date of birth follows it. The store's own saver writes them.
func resyncAges() (changed int) {
	npcMu.Lock()
	defer npcMu.Unlock()
	for _, n := range npcs {
		if syncAgeToDOB(n) {
			changed++
		}
	}
	return changed
}

// gameDateOrStart: today in the game, or the start of its year while the date isn't known.
func gameDateOrStart() time.Time {
	if t := todayInGame(); !t.IsZero() {
		return t
	}
	return unknownGameDate
}

// birthDateFor: a date of birth on that day and month that makes them exactly this age today in the game (a
// birthday still to come this year would otherwise leave them a year short: an adult of 18 would be 17).
func birthDateFor(age int, month time.Month, day int) time.Time {
	now := gameDateOrStart()
	b := time.Date(now.Year()-age, month, day, 0, 0, 0, 0, time.UTC)
	if ageOnDate(b.Format("2006-01-02"), now) < age {
		b = b.AddDate(-1, 0, 0)
	}
	return b
}

// underageByBirth: their date of birth says they aren't 18 in the game (also one after today's game date).
func underageByBirth(n NPC) bool {
	dob := strings.TrimSpace(npcDOB(n))
	if _, err := time.Parse("2006-01-02", dob); err != nil {
		return false // no usable date: the other checks decide
	}
	return ageOnDate(dob, gameDateOrStart()) < 18
}
