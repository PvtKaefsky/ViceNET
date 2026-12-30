package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strings"
)

// The way into a repair shop stays as it was learned: the first good one is kept, instead of every later repair writing it anew. It opens again when
// they couldn't get in along it, or by your word: /shop forget (the nearest one, or its name). /shop: what is known.

const (
	wayAgain   = "again: " // before a shop's name in workshop_doors.json: known and used, but the next way you drive in replaces it
	wayEnough  = 15.0      // m: a shorter one is kept only until there is a longer one
	forgetNear = 80.0
)

// not in repairShops, since nobody has seen them serve a car: a repair there is the proof. Then, and only then, it's one more shop with a way in.
var maybeShopRe = regexp.MustCompile(`(?i)\bqwick-fix\b|\bauto ?(care|body|repairs?|shop|center)\b|\b(repair|body) (& |and )?(shop|salvage)\b`)

func ptsLen(p [][3]float64) float64 {
	l := 0.0
	for i := 1; i < len(p); i++ {
		l += math.Hypot(p[i][0]-p[i-1][0], p[i][1]-p[i-1][1])
	}
	return l
}

// wayLocked: known, and not to be written over. wayMu held, loaded.
func wayLocked(name string) bool {
	_, again := shopWays[wayAgain+name]
	return !again && ptsLen(shopWays[name]) >= wayEnough
}

// maybeShopAt: a shop by its name only, where none of the sure ones is.
func maybeShopAt(x, y, m float64) (Place, bool) {
	var best Place
	for _, p := range places {
		if d := math.Hypot(p.X-x, p.Y-y); d < m && maybeShopRe.MatchString(p.Name) && !notAShopRe.MatchString(p.Name) {
			best, m = p, d
		}
	}
	return best, best.Name != ""
}

// cleanWay: from after the last bit driven in reverse: backing up to try again isn't part of the way in.
func cleanWay(w []wayPt) []wayPt {
	for i := len(w) - 1; i > 0; i-- {
		h := w[i].H * math.Pi / 180
		if (w[i].X-w[i-1].X)*-math.Sin(h)+(w[i].Y-w[i-1].Y)*math.Cos(h) < 0 {
			return w[i:]
		}
	}
	return w
}

// saveShopWays: wayMu held.
func saveShopWays() error {
	out, err := json.MarshalIndent(shopWays, "", " ")
	if err == nil {
		if err = os.WriteFile(shopWaysFile()+".tmp", out, 0o644); err == nil {
			err = os.Rename(shopWaysFile()+".tmp", shopWaysFile())
		}
	}
	if err != nil {
		logf("workshop: the ways into the shops not saved: %v", err)
	}
	return err
}

// wayFailed: they couldn't get in along it. Still used (the gate may just have been shut), but the next one you drive replaces it.
func wayFailed(name string) {
	wayMu.Lock()
	defer wayMu.Unlock()
	loadShopWays()
	if len(shopWays[name]) > 1 && wayLocked(name) {
		shopWays[wayAgain+name] = [][3]float64{}
		_ = saveShopWays()
		docWrite("ride", "the way into "+name+" didn't work: the next time you drive in there it's learned anew")
	}
}

func knownShops() (out []string) {
	for k, w := range shopWays {
		if len(w) > 1 && !strings.HasPrefix(k, wayAgain) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return
}

// shopCommand: "/shop", "/shop forget", "/shop forget downtown", typed. say: what comes on the screen.
func shopCommand(text string, x, y float64) (say string, is bool) {
	f := strings.Fields(strings.ToLower(text))
	if len(f) == 0 || f[0] != "/shop" && f[0] != "/shops" {
		return "", false
	}
	wayMu.Lock()
	defer wayMu.Unlock()
	loadShopWays()
	known := knownShops()
	if len(f) == 1 || f[1] != "forget" {
		if len(known) == 0 {
			return "No way into a repair shop known yet. Drive in once and have the car repaired or resprayed.", true
		}
		return "Ways in known: " + strings.Join(known, ", ") + ". /shop forget <name>: learn it anew.", true
	}
	want, hit := strings.Join(f[2:], " "), []string{}
	if want == "" {
		best := forgetNear
		for _, k := range known {
			w := shopWays[k]
			if d := math.Hypot(w[len(w)-1][0]-x, w[len(w)-1][1]-y); d < best {
				best, hit = d, []string{k}
			}
		}
	} else {
		for _, k := range known {
			if strings.Contains(strings.ToLower(k), want) {
				hit = append(hit, k)
			}
		}
	}
	switch len(hit) {
	case 0:
		return "No known shop " + map[bool]string{true: "near you", false: "called \"" + want + "\""}[want == ""] + ". /shop: the ones known.", true
	case 1:
	default:
		return "Which one: " + strings.Join(hit, ", ") + "?", true
	}
	delete(shopWays, hit[0])
	delete(shopWays, wayAgain+hit[0])
	if saveShopWays() != nil {
		return hit[0] + " is forgotten until the game is closed: the file couldn't be written.", true
	}
	docWrite("ride", "the way into "+hit[0]+" is forgotten: your word")
	return fmt.Sprintf("The way into %s is forgotten. Drive in once more to teach it.", hit[0]), true
}
