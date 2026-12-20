package main

import (
	"errors"
	"fmt"
	"math/rand"
	"regexp"
	"strings"
)

// (2.1.76) Dressing in a style: "something fancy", "something sexy", "formal and black", "beach clothes". The
// style picks a whole look (for a woman or a man: a dress and heels, or a blazer, shirt, trousers and dress
// shoes…); each piece of it is found with the same matcher as WearClothes, in the colours asked for, with any
// other words ("leather", "satin") as preferences. Their current outfit comes off (underwear, socks and
// jewelry stay unless the look has its own), the look goes on. All or nothing: if a piece the look needs
// can't be found for them, the next look for that style is tried, and if none fits nothing changes.

type clothLook [][]string // slots; each slot: alternatives tried in order; a slot starting "?" is optional

var outfitStyleWords = map[string][]string{
	"fancy":    {"fancy", "elegant", "classy", "dressy", "upscale", "glam", "glamorous", "gala", "chic", "date", "dinner", "nice", "expensive", "luxury", "rich"},
	"formal":   {"formal", "wedding", "funeral", "suit", "suited", "tuxedo", "black-tie", "smart", "court"},
	"sexy":     {"sexy", "hot", "revealing", "slutty", "seductive", "skimpy", "provocative", "naughty", "spicy", "risque", "flirty", "thot"},
	"club":     {"club", "clubbing", "party", "partying", "night", "nightclub", "rave", "going"},
	"casual":   {"casual", "chill", "relaxed", "everyday", "normal", "regular", "simple", "basic", "plain"},
	"sporty":   {"sporty", "gym", "workout", "athletic", "jog", "jogging", "run", "running", "exercise", "training", "yoga", "fitness"},
	"beach":    {"beach", "swim", "swimming", "pool", "swimwear", "tan", "tanning", "boat"},
	"business": {"business", "work", "office", "professional", "interview", "meeting", "job"},
	"street":   {"street", "gangster", "gangsta", "hood", "thug", "tough", "streetwear", "hip-hop", "hiphop", "baggy", "drip"},
	"lounge":   {"lounge", "comfy", "comfortable", "cozy", "sleep", "pajamas", "pyjamas", "lazy", "home"},
	"warm":     {"warm", "cold", "winter", "rain", "rainy", "chilly"},
	"biker":    {"biker", "rocker", "punk", "edgy", "leather"},
	"country":  {"country", "cowboy", "cowgirl", "western", "rodeo", "redneck"},
}

var outfitStyleLooks = map[string]map[bool][]clothLook{ // style -> male? -> looks
	"fancy": {
		false: {{{"cocktaildress", "satin dress", "bodycon dress", "dress"}, {"heel"}, {"?necklace"}, {"?earring"}},
			{{"satin blouse", "blouse", "bustier"}, {"pencilskirt", "fitted skirt"}, {"heel"}, {"?earring"}}},
		true: {{{"blazer"}, {"dressshirt", "shirt"}, {"dresspant", "chino"}, {"dressshoe", "loafer"}, {"?watch"}},
			{{"cuban shirt", "dressshirt"}, {"dresspant", "chino"}, {"loafer", "dressshoe"}, {"?chain"}}},
	},
	"formal": {
		false: {{{"maxidress", "satin dress", "cocktaildress", "dress"}, {"heel"}, {"?earring"}},
			{{"blazer"}, {"blouse", "shirt"}, {"dresspant", "pencilskirt"}, {"heel"}}},
		true: {{{"blazer"}, {"dressshirt", "shirt"}, {"dresspant"}, {"dressshoe"}, {"?watch"}}},
	},
	"sexy": {
		false: {{{"minidress", "bodycon dress", "strapless dress", "backless dress"}, {"stiletto", "heel"}},
			{{"bustier", "corset", "bandeau", "croptop"}, {"miniskirt", "hotpant"}, {"heel", "kneeboot"}},
			{{"croptop", "bandeau"}, {"legging", "slim jeans"}, {"heel"}}},
		true: {{{"cuban shirt", "hawaiian"}, {"slim jeans", "jean"}, {"loafer", "boot"}, {"?chain"}},
			{{"tanktop"}, {"slim jeans", "jean"}, {"sneaker", "boot"}, {"?chain"}}},
	},
	"club": {
		false: {{{"minidress", "sequin dress", "satin dress"}, {"heel"}, {"?earring"}},
			{{"croptop", "bustier"}, {"miniskirt", "leather pant"}, {"heel", "kneeboot"}}},
		true: {{{"cuban shirt", "shirt"}, {"slim jeans", "jean"}, {"loafer", "sneaker"}, {"?chain"}}},
	},
	"casual": {
		false: {{{"tshirt", "tanktop"}, {"jean", "short"}, {"sneaker"}}, {{"croptop", "tanktop"}, {"cutoff", "jean"}, {"sandal", "sneaker"}}},
		true:  {{{"tshirt"}, {"jean", "chino"}, {"sneaker"}}, {{"tshirt", "tanktop"}, {"short", "short cargo"}, {"sneaker", "slide"}}},
	},
	"sporty": {
		false: {{{"sportsbra", "sport tank"}, {"legging", "sport short"}, {"sneaker", "running trainer"}}},
		true:  {{{"sport tank", "sport tshirt", "tanktop"}, {"sport short", "trackpant", "jogger"}, {"sneaker", "running trainer"}}},
	},
	"beach": {
		false: {{{"bikinitop"}, {"bikinibtm"}, {"flipflop", "sandal"}, {"?sunglass"}}, {{"swimsuit"}, {"flipflop", "sandal"}, {"?sunhat"}}},
		true:  {{{"swimshort", "trunk"}, {"flipflop", "slide"}, {"?sunglass"}}},
	},
	"business": {
		false: {{{"blazer"}, {"blouse", "shirt"}, {"pencilskirt", "dresspant"}, {"heel", "loafer"}}},
		true:  {{{"dressshirt", "shirt"}, {"dresspant", "chino"}, {"loafer", "dressshoe"}, {"?blazer"}, {"?watch"}}},
	},
	"street": {
		false: {{{"hoodie", "croptop"}, {"cargo", "baggy jeans", "jogger"}, {"sneaker"}, {"?cap"}}},
		true:  {{{"hoodie", "tshirt"}, {"baggy jeans", "cargo", "jogger"}, {"sneaker"}, {"?cap"}, {"?chain"}}},
	},
	"lounge": {
		false: {{{"sweatshirt", "hoodie"}, {"jogger", "sweatpant", "legging"}, {"slide", "slipper"}}},
		true:  {{{"sweatshirt", "hoodie"}, {"jogger", "sweatpant"}, {"slide", "slipper"}}},
	},
	"warm": {
		false: {{{"jacket", "coat"}, {"jean", "legging"}, {"boot"}}},
		true:  {{{"jacket", "coat"}, {"hoodie", "sweatshirt", "tshirt"}, {"jean", "cargo"}, {"boot"}}},
	},
	"biker": {
		false: {{{"leatherjacket"}, {"tanktop", "croptop"}, {"leather pant", "jean"}, {"boot"}}},
		true:  {{{"leatherjacket"}, {"tshirt", "tanktop"}, {"jean"}, {"boot"}}},
	},
	"country": {
		false: {{{"flannel", "croptop"}, {"cutoff", "jean"}, {"boot"}, {"?cowboyhat"}}},
		true:  {{{"flannel", "shirt"}, {"jean"}, {"boot"}, {"?cowboyhat"}}},
	},
}

var outfitStyleWordRe = regexp.MustCompile(`[a-z\-]+`)

// readOutfitStyle: the style asked for, the colours, and other words to prefer ("satin", "leather").
func readOutfitStyle(desc string) (style string, colours []string, extra []string) {
	for _, w := range outfitStyleWordRe.FindAllString(strings.ToLower(desc), -1) {
		if style == "" {
			for st, l := range outfitStyleWords {
				for _, x := range l {
					if x == w {
						style = st
					}
				}
			}
			if style != "" {
				continue
			}
		}
		if colourFamily(w) != "" {
			colours = append(colours, w)
		} else if !cmStop[w] && len(w) > 3 && clothKinds[cmStem(w)].cats == nil && outfitStyleOf(w) == "" {
			switch w {
			case "something", "clothes", "outfit", "dressed", "look", "style", "more", "less", "really", "very", "kind", "sort", "stuff", "everything", "all", "from":
			default:
				extra = append(extra, w)
			}
		}
	}
	if style == "" && len(colours) > 0 && strings.Contains(strings.ToLower(desc), "all") {
		style = "casual"
	}
	return
}

func outfitStyleOf(w string) string {
	for st, l := range outfitStyleWords {
		for _, x := range l {
			if x == w {
				return st
			}
		}
	}
	return ""
}

// lookFor: the pieces of a whole look in that style for them ("" error when none can be put together).
func lookFor(desc string, male bool) (style string, picks []clothingItem, err error) {
	style, colours, extra := readOutfitStyle(desc)
	if style == "" {
		return "", nil, errors.New("no style in that (fancy, formal, sexy, club, casual, sporty, beach, business, street, lounge, warm, biker or country)")
	}
	looks := append([]clothLook(nil), outfitStyleLooks[style][male]...)
	rand.Shuffle(len(looks), func(i, j int) { looks[i], looks[j] = looks[j], looks[i] })
	pref := strings.Join(extra, " ")
	col := strings.Join(colours, " ")
	for _, look := range looks {
		picks = picks[:0]
		skip := map[string]bool{}
		ok := true
		for _, slot := range look {
			found := false
			for _, alt := range slot {
				optional := strings.HasPrefix(alt, "?")
				alt = strings.TrimPrefix(alt, "?")
				q := alt
				// the colour goes on every piece of the look (accessories only when it's "all black")
				if col != "" && (!optional || strings.Contains(strings.ToLower(desc), "all ")) {
					q = col + " " + q
				}
				if pref != "" {
					q += " " + pref
				}
				if it, ok2 := findCloth(q, male, skip); ok2 {
					picks = append(picks, it)
					skip[it.ID] = true
					found = true
					break
				}
				if optional {
					found = true
					break
				}
			}
			if !found {
				ok = false
				break
			}
		}
		if ok && len(picks) > 0 {
			return style, picks, nil
		}
	}
	return style, nil, fmt.Errorf("no %s look could be put together for a %s from the game's clothes", style, map[bool]string{true: "man", false: "woman"}[male])
}

// dressInStyle: their outfit comes off and the look goes on (underwear, socks and jewelry stay unless replaced).
func dressInStyle(who, desc string) (string, error) {
	pid := clothPedID(who)
	items, err := listWorn(pid)
	if err != nil {
		return "", err
	}
	cur := wornPieces(items)
	rememberOriginal(pid, cur)
	_, picks, err := lookFor(desc, pedIsMale(pid))
	if err != nil {
		return "", err
	}
	keepCats := map[string]bool{"Underwear": true, "Socks": true, "Watches & bracelets": true, "Rings": true, "Earrings": true, "Necklaces": true, "Glasses & face": true}
	newCats := map[string]bool{}
	var add, names []string
	for _, it := range picks {
		add = append(add, it.ID)
		names = append(names, clothingName(it.ID))
		for c := range conflicts(it.Category) {
			newCats[c] = true
		}
	}
	var rm []string
	for _, p := range cur {
		if !keepCats[p.Category] || newCats[p.Category] {
			rm = append(rm, p.ID)
		}
	}
	if err := clothSet(pid, add, rm); err != nil {
		return "", err
	}
	go afterChange(who, pid, true)
	return strings.Join(names, ", "), nil
}
