package main

import (
	"math"
	"regexp"
	"strings"
	"sync"
	"time"
)

// (2.2.62) Drinking in the game: what raises someone's drunkness. Only these:
//   - a drink handed to them (the game's hand-over, item_handed): they drink it (the plugin finishes it for them)
//   - an alcoholic drink in their hand (the game's food and drink items): sipped over about two minutes, the
//     whole drink once
//   - the game's drinking scenarios (a beer at the bar, a bottle on the street), per minute while they're at it
// The time of their last drink is kept: they sober up only after a while without one.

var (
	drinkMu   sync.Mutex
	drinkLast = map[string]time.Time{} // NPC key -> their last drink
	drinkHeld = map[string]*heldDrink{}
)

type heldDrink struct {
	name  string
	added float64
	at    time.Time
}

// the game's drink names (Portuguese as the files have them, and the English they're turned into)
var (
	alcoholRe    = regexp.MustCompile(`(?i)\b(cervejas?|beers?|lager|pilsner|pisswasser|logger|patriot|barracho|lavazas|pindayho|steamboat|stronzo|dignity|pride brew|dreich|champanhe|champagne|vinho|wine|chardonnay|merlot|bordeaux|montrachet|ros[eé]|tinto|crimson harlot|guzzelle|u[ií]sque|whiske?y|scotch|vodca|vodka|tequila|rum|gim|gin|conhaque|cognac|brandy|daiquiri|mojito|margarita|mart[ií]ni|mai tai|mimosa|bloody mary|hurricane|old fashioned|pi[nñ]a colada|mudslide|rum runner|rosita|snowbird|spritz|lagoa azul|blue lagoon|coquetel|cocktail|shots?|dose)\b`)
	notAlcoholRe = regexp.MustCompile(`(?i)\broot ?beer\b`)
	spiritRe     = regexp.MustCompile(`(?i)\b(dose|shots?|u[ií]sque|whiske?y|scotch|vodca|vodka|tequila|conhaque|cognac|brandy)\b`)
	mixedRe      = regexp.MustCompile(`(?i)\b(daiquiri|mojito|margarita|mart[ií]ni|mai tai|bloody mary|hurricane|old fashioned|pi[nñ]a colada|mudslide|rum runner|rosita|snowbird|spritz|lagoa azul|blue lagoon|coquetel|cocktail|com vodca|com ecola|t[oô]nica)\b`)
)

// isAlcohol: a drink's name is an alcoholic one.
func isAlcohol(name string) bool {
	return name != "" && alcoholRe.MatchString(name) && !notAlcoholRe.MatchString(name)
}

// drinkStrength: how much one of them adds (the "one drink" setting for a beer or a glass of wine).
func drinkStrength(name string, base float64) float64 {
	switch {
	case spiritRe.MatchString(name) && !mixedRe.MatchString(name):
		return base * 1.5
	case mixedRe.MatchString(name):
		return base * 1.33
	}
	return base
}

func drinkNoted(key string) {
	drinkMu.Lock()
	drinkLast[key] = time.Now()
	drinkMu.Unlock()
}

// drunkFromEvent: a drink handed to someone by the player.
func drunkFromEvent(e Event) {
	if e.Type != "item_handed" || e.Originator != "player" || e.Target == "" || !pluginEnabled("drunk") {
		return
	}
	item, _ := e.Data["item"].(string)
	if !isAlcohol(item) {
		return
	}
	n := npcSnapshot(e.Target)
	if n.Key == "" || n.Deceased {
		return
	}
	pl := pluginByID("drunk")
	st := drinkStrength(item, pl.num("drink"))
	drinkMu.Lock()
	drinkHeld[n.Key] = &heldDrink{name: item, added: st, at: time.Now()} // the same drink in their hand doesn't count again
	drinkLast[n.Key] = time.Now()
	drinkMu.Unlock()
	if v, err := drunkChange(n, st, false); err == nil {
		docWrite("drunk", n.Name+" drank the "+item+" you handed them: "+drunkWord(v))
	}
}

// drunkDrinkTick: drinks in hand and the game's drinking scenarios, for everyone ViceNet keeps who's around.
func drunkDrinkTick(p *Plugin, el time.Duration) {
	s := currentWorld()
	if s == nil {
		return
	}
	base := p.num("drink")
	rate := p.num("scenario_rate")
	for _, ped := range s.Peds {
		if ped.Dead || !ped.Human {
			continue
		}
		n := npcSnapshot(ped.ID)
		if n.Key == "" || n.Deceased {
			continue
		}
		held := ""
		if ped.Wpn != 0 {
			if f := foodName(uint32(ped.Wpn)); isAlcohol(f) {
				held = f
			}
		}
		add := 0.0
		if held != "" {
			st := drinkStrength(held, base)
			drinkMu.Lock()
			h := drinkHeld[n.Key]
			if h == nil || h.name != held || time.Since(h.at) > 15*time.Minute {
				h = &heldDrink{name: held, at: time.Now()}
				drinkHeld[n.Key] = h
			}
			if h.added < st { // sipped: the whole drink over about two minutes, once
				add = math.Min(st-h.added, st*el.Seconds()/120)
				h.added += add
			}
			drinkLast[n.Key] = time.Now()
			drinkMu.Unlock()
		} else if sc := strings.ToLower(scenarioName(ped.Scnt)); sc != "" && (strings.Contains(sc, "drink") || strings.Contains(sc, "beer") || strings.Contains(sc, "drunk")) && !strings.Contains(sc, "coffee") {
			add = rate * el.Minutes()
			drinkNoted(n.Key)
		}
		if add > 0 {
			before := metaNum(n.Key, drunkField)
			if v, err := drunkChange(n, add, false); err == nil && drunkWord(v) != drunkWord(before) {
				docWrite("drunk", n.Name+" has been drinking ("+firstNonEmpty(held, "at it in the game")+"): "+drunkWord(v))
			}
		}
	}
}
