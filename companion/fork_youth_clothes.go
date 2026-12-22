package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

var errYouthClothes = errors.New("refused: not for someone under 18")

const (
	youthUpper = 1 << iota
	youthLower
	youthOuter
)

var youthBody = map[string]int{
	"T-shirts & shirts": youthUpper, "Undershirts & tanks": youthUpper, "Sweatshirts": youthUpper, "Hoodies": youthUpper,
	"Overshirts (open)": youthOuter, "Jackets": youthOuter, "Vests": youthOuter,
	"Pants & jeans": youthLower, "Shorts": youthLower, "Skirts": youthLower, "Underwear": youthLower,
	"Dresses": youthUpper | youthLower, "Jumpsuits": youthUpper | youthLower,
}

var youthOffBody = map[string]bool{"Shoes": true, "Socks": true, "Hats & caps": true, "Helmets": true, "Headphones": true, "Glasses & face": true,
	"Masks": true, "Watches & bracelets": true, "Rings": true, "Necklaces": true, "Earrings": true, "Hand items": true, "Body armour": true}

var youthBareRe = regexp.MustCompile(`(?i)\b(bras?|bralettes?|bandeaus?|bustiers?|corsets?|bodices?|lingerie|bikinis?|swim\w*|trunks?|board shorts?|thongs?|g-?strings?|undies|panty|panties|briefs?|boxers?|underwear|towels?|tube tops?|fishnets?|negligees?|babydoll)\b`)

var youthItemRe = regexp.MustCompile(`^(?:[0-9A-Fa-f]{8}){1,2}$`)

// youthRefused reports why a clothing change may not be made to this body: an empty string for the player and for everyone
// pairedAgeOK accepts.
func youthRefused(pedID string) string {
	if s := currentWorld(); s != nil && s.Player.ID == pedID || pairedAgeOK(pedID) == "" {
		return ""
	}
	return errYouthClothes.Error()
}

// youthClothesOK returns errYouthClothes where the change adds underwear, swimwear, a towel, a bra or a bikini top to a person
// youthRefused refuses, takes off a piece that covers the upper or lower body and leaves that part uncovered, or names a piece
// other than by 8 or 16 hex digits. For such a person it also returns the pieces they wear before the change.
func youthClothesOK(pedID string, add, rm []string) (before []clothPiece, err error) {
	if youthRefused(pedID) == "" {
		return nil, nil
	}
	if slices.ContainsFunc(slices.Concat(add, rm), func(x string) bool { return !youthItemRe.MatchString(x) }) {
		return nil, errYouthClothes
	}
	items, err := listWorn(pedID)
	if err != nil {
		return nil, err
	}
	before = wornPieces(items)
	worn := map[string]string{}
	for _, p := range before {
		worn[p.ID] = p.Category
	}
	need, have := 0, 0
	for _, r := range rm {
		id := youthKit(r)
		if c, on := worn[id]; on {
			need |= youthParts(c)
			delete(worn, id)
		}
	}
	for _, a := range add {
		id := youthKit(a)
		it, known := clothItemByID(id)
		if _, on := worn[id]; on || !known {
			continue
		}
		if youthBare(it) {
			return nil, errYouthClothes
		}
		worn[id] = it.Category
	}
	for id, c := range worn {
		if it, known := clothItemByID(id); known && !youthBare(it) {
			have |= youthBody[c]
		}
	}
	if have&youthUpper != 0 {
		have |= youthOuter
	}
	if need&^have != 0 {
		return nil, errYouthClothes
	}
	return before, nil
}

// youthPutBack puts back on the pieces a person wore before a change, among those in lost, by 8 or 16 hex digits.
// It reports whether the game took them all.
func youthPutBack(pedID string, before []clothPiece, lost []string) bool {
	var back []string
	for _, p := range before {
		if slices.ContainsFunc(lost, func(x string) bool { return youthKit(x) == p.ID }) {
			back = append(back, p.Item)
		}
	}
	if len(back) == 0 {
		return true
	}
	req, ch := newReq()
	sendCmd("CLOTHSET", req, pedID, strings.Join(back, ","), "-")
	b, err := awaitReply(req, ch, 25*time.Second)
	var r struct {
		Ok  bool     `json:"ok"`
		Why string   `json:"why"`
		Bad []string `json:"bad"`
	}
	if err == nil {
		err = json.Unmarshal(b, &r)
	}
	if err != nil || !r.Ok || len(r.Bad) > 0 {
		docWrite("outfits", fmt.Sprintf("%s: the pieces %v weren't all put back: %v %s %v", npcName(pedID), back, err, r.Why, r.Bad))
		return false
	}
	return true
}

// youthLost returns the pieces a change the game answered may have cost the person: those it refused, and those taken off
// where it refused the change or a new piece.
func youthLost(ok bool, bad, add, rm []string) []string {
	refused := func(a string) bool {
		return slices.ContainsFunc(bad, func(b string) bool { return youthKit(a) == youthKit(b) })
	}
	if !ok || slices.ContainsFunc(add, refused) {
		return slices.Concat(bad, rm)
	}
	return bad
}

func youthKit(item string) string {
	item = strings.ToUpper(item)
	return item[max(0, len(item)-8):]
}

func youthParts(category string) int {
	if p, ok := youthBody[category]; ok || youthOffBody[category] {
		return p
	}
	return youthUpper | youthLower
}

func youthBare(it clothingItem) bool {
	switch it.Category {
	case "Underwear", "Swimwear", "Towels":
		return true
	}
	return !youthOffBody[it.Category] && youthBareRe.MatchString(it.Name+" "+it.MenuName+" "+strings.Join(splitCode(clothCodeName(it.ID)), " "))
}
