package main

// (2.2.59) Where food and drinks can really be had: the game's map groups them as Convenience Stores, Fast Food,
// Cafes & Takeout, Liquor Stores, Bars and Street Food. A job or hangout step about eating or drinking only uses a
// place of one of those six. The place list (locations.txt) has no map icons, so each place is put in one by its
// name and category (gas stations and corner shops: convenience; burgers, fried chicken, pizza slices: fast food;
// coffee, bakeries, juice, ice cream: cafes and takeout; wine and liquor shops; bars, taverns, lounges; hot dog
// and taco stands: street food). Sit-down restaurants have no icon in that menu, so they're not used for it. You
// can set any place's group (or "none") on the dashboard, and that always wins.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

var foodCats = []string{"Convenience Stores", "Fast Food", "Cafes & Takeout", "Liquor Stores", "Bars", "Street Food"}

var (
	foodBarRe    = regexp.MustCompile(`(?i)\b(bar|bars|tavern|pub|lounge|saloon|cocktail|tiki|brewing|brewery|taproom|speakeasy|nightclub|club)\b`)
	foodNotBarRe = regexp.MustCompile(`(?i)\b(raw bar|nail bar|juice bar|salad bar|sushi bar|candy bar|espresso bar|bar & grill|bar and grill)\b`)
	foodSportsRe = regexp.MustCompile(`(?i)\b(sports bar|piano bar|bar & grill|bar and grill|cocktail bar)\b`)
	foodLiquorRe = regexp.MustCompile(`(?i)\b(liquor|spirits|wines?|wine (warehouse|merchants?|bank|shop)|vineology|corked|bottle shop|package store)\b`)
	foodFastRe   = regexp.MustCompile(`(?i)\b(burger|cluckin'?|fried chicken|chicken|pizza|homeslice|grubbies|hot ?dogs?|wings|fries|drive[- ]?thru|taco bomb|milk king|meltdown|zoom)\b`)
	foodCafeRe   = regexp.MustCompile(`(?i)\b(caf[eé]|coffee|espresso|bean machine|bakery|bakeries|donuts?|holes|deli|juice|smoothie|ice cream|fro ?yo|frozen yogurt|pretzels?|waffles?|bread|brew coffee|grind|roasters|tea house|creamery|gelato)\b`)
	foodStreetRe = regexp.MustCompile(`(?i)\b(food truck|truck|cart|stand|shack|hot ?dog stand|taqueria|tacos?|falafel|pretzel cart|street food)\b`)
	foodConvRe   = regexp.MustCompile(`(?i)\b(24/7|convenience|mini ?mart|minimart|bodega|corner store|food store|market|grocer|grocery|supermarket|deli mart|loja|xero|ron|gas)\b`)
	foodNotRe    = regexp.MustCompile(`(?i)\b(seafood market|fish market|wholesale|vineyards?|winery|art|gallery|optician|antiques|hobbies|salon|sign|tattoo|cell center|money)\b`)
)

var (
	foodOvMu sync.Mutex
	foodOv   map[string]string // lower name -> category or "none"
)

func foodOvPath() string { return filepath.Join(baseDir, "food_places.json") }

func foodOverrides() map[string]string {
	foodOvMu.Lock()
	defer foodOvMu.Unlock()
	if foodOv == nil {
		foodOv = map[string]string{}
		if b, err := os.ReadFile(foodOvPath()); err == nil {
			_ = json.Unmarshal(b, &foodOv)
		}
	}
	out := make(map[string]string, len(foodOv))
	for k, v := range foodOv {
		out[k] = v
	}
	return out
}

func setFoodOverride(name, cat string) {
	foodOverrides()
	foodOvMu.Lock()
	k := strings.ToLower(strings.TrimSpace(name))
	if cat == "" || cat == "auto" {
		delete(foodOv, k)
	} else {
		foodOv[k] = cat
	}
	b, _ := json.MarshalIndent(foodOv, "", "  ")
	foodOvMu.Unlock()
	_ = os.WriteFile(foodOvPath(), b, 0o644)
}

// foodDrinkCatAuto: the group by name and category alone ("" = no food or drinks there).
func foodDrinkCatAuto(p Place) string {
	n := p.Name
	switch p.Category {
	case "Gas Stations":
		return "Convenience Stores"
	case "Food & Drink", "Nightlife", "Shops", "Entertainment & Leisure", "Hotels & Motels", "Businesses & Other":
	default:
		return ""
	}
	if foodNotRe.MatchString(n) && !foodBarRe.MatchString(n) {
		return ""
	}
	switch {
	case foodSportsRe.MatchString(n):
		return "Bars"
	case foodBarRe.MatchString(n) && !foodNotBarRe.MatchString(n):
		return "Bars"
	case foodLiquorRe.MatchString(n):
		return "Liquor Stores"
	case foodFastRe.MatchString(n):
		return "Fast Food"
	case foodCafeRe.MatchString(n):
		return "Cafes & Takeout"
	case foodStreetRe.MatchString(n):
		return "Street Food"
	case p.Category == "Shops" && foodConvRe.MatchString(n):
		return "Convenience Stores"
	}
	return ""
}

// foodDrinkCat: the place's food-and-drink group (the dashboard's choice wins), "" for none.
func foodDrinkCat(p Place) string {
	if c, ok := foodOverrides()[strings.ToLower(p.Name)]; ok {
		if c == "none" {
			return ""
		}
		return c
	}
	return foodDrinkCatAuto(p)
}

// foodPlacesView: every place that sells food or drinks, or could (for the dashboard).
func foodPlacesView() []map[string]any {
	ov := foodOverrides()
	var out []map[string]any
	seen := map[string]bool{}
	for _, p := range places {
		k := strings.ToLower(p.Name)
		if seen[k] || p.Name == "" {
			continue
		}
		auto := foodDrinkCatAuto(p)
		o, has := ov[k]
		if auto == "" && !has && p.Category != "Food & Drink" {
			continue
		}
		seen[k] = true
		out = append(out, map[string]any{"name": p.Name, "category": p.Category, "district": firstNonEmpty(p.District, p.Area), "auto": auto, "override": o, "group": foodDrinkCat(p)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["name"].(string) < out[j]["name"].(string) })
	return out
}
