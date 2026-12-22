package main

import (
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	schedRetry        = 10 * time.Minute
	outfitUnseenRetry = 10 * time.Minute
)

var (
	schedFailed   = map[string]time.Time{}
	errNoPosition = errors.New("no position known")
	outfitUnseen  = map[int64]time.Time{}
)

func init() {
	carColorRGB["deep red"] = [3]int{125, 12, 18}
	carColorRGB["faded red"] = [3]int{150, 65, 60}
	jobKinds = append([]jobKindDef{
		{"", []string{"reporter", "bodybuilder"}},
		{"office", []string{"adjuster", "customer support", "tech support"}},
		{"beach", []string{"lifeguard"}},
	}, jobKinds...)
	whole := []string{"cop", "tow", "actor", "intern", "legal"}
	for i := range mannerArchs {
		words := strings.Split(mannerArchs[i].re.String(), "|")
		for j, w := range words {
			if slices.Contains(whole, w) {
				words[j] = `\b` + w + `(s|ing)?\b`
			}
		}
		mannerArchs[i].re = regexp.MustCompile(strings.Join(words, "|"))
	}
}

// hasWholeWord reports whether lower-case text s holds one of the words, or its plural in s, as a whole word.
func hasWholeWord(s string, words ...string) bool {
	return slices.ContainsFunc(words, func(w string) bool {
		w = strings.TrimSpace(w)
		return wordIndex(s, w) >= 0 || wordIndex(s, w+"s") >= 0
	})
}

// closestPlace returns the place closest to the point among those keep accepts, or nil.
func closestPlace(x, y float64, keep func(p Place) bool) []Place {
	best, dist := -1, math.Inf(1)
	for i := range places {
		if d := math.Hypot(places[i].X-x, places[i].Y-y); d < dist && (keep == nil || keep(places[i])) {
			best, dist = i, d
		}
	}
	if best < 0 {
		return nil
	}
	return []Place{places[best]}
}

// schedNoteFailure starts the wait before a person's usual day is asked for again.
// A person whose position is not known had no request made and gets no wait.
func schedNoteFailure(key string, err error) {
	if errors.Is(err, errNoPosition) {
		return
	}
	pedMu.Lock()
	schedFailed[key] = time.Now()
	pedMu.Unlock()
}

// goneVoices returns the ids the account no longer holds after deleteAccountVoices reported errs.
// A voice the account answered HTTP 404 for is gone, and leaves the designed voices too.
func goneVoices(provider string, ids, errs []string) map[string]bool {
	gone := map[string]bool{}
	for _, id := range ids {
		gone[id] = true
	}
	missing := map[string]bool{}
	for _, e := range errs {
		id, msg, _ := strings.Cut(e, ": ")
		if strings.HasPrefix(msg, "HTTP 404") {
			missing[id] = true
		} else {
			delete(gone, id)
		}
	}
	if len(missing) == 0 {
		return gone
	}
	dvMu.Lock()
	defer dvMu.Unlock()
	loadDesigned()
	dvVoices = slices.DeleteFunc(dvVoices, func(v DesignedVoice) bool { return v.Provider == provider && missing[v.VoiceID] })
	for k, a := range dvAssign {
		if missing[a.VoiceID] && strings.HasPrefix(k, provider+"|") {
			delete(dvAssign, k)
		}
	}
	saveDesignedLocked()
	return gone
}

// fightHealthLeft returns the share of the starting health hp0 that hp leaves, where 100 is dead.
// A starting health of 100 or less is measured from 0.
func fightHealthLeft(hp, hp0 int) float64 {
	if hp0 > 100 {
		hp, hp0 = max(hp-100, 0), hp0-100
	}
	return float64(hp) / float64(hp0)
}

// noteOutfitUnseen starts the wait before the vision model is asked again about the player's outfit key.
func noteOutfitUnseen(key int64) {
	plOutfitMu.Lock()
	outfitUnseen[key] = time.Now()
	plOutfitMu.Unlock()
}

// recordLiveCar stores how a person's car looks in the game and writes it to the looks log.
func recordLiveCar(key string, lk carLook) {
	noteLiveCar(key, lk)
	if c := npcSnapshot(key).Car; c != nil {
		docWrite("looks", npcName(key)+": their car in the game: "+c.LiveColor)
	}
}
