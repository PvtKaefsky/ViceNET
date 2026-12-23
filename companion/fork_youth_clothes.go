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

var errYouthClothes = errors.New("refused: not for someone under 18 or of an age not known yet")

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

var (
	youthStyleRe = regexp.MustCompile(`(?i)(?:^|\PL)(?:` + strings.Join(outfitStyleWords["sexy"], "|") + `|hott(?:er|est)|sex\pL*|slut\pL*|seduc\pL*|reveal\pL*|skimp\pL*|provocat\pL*|naught\pL*|risqu\pL*|flirt\pL*|erotic\pL*|hotpants?|сексуал\pL*|сексапил\pL*|секси|соблазнител\pL*|откровен\pL*|разврат\pL*|вызывающ\pL*|эротич\pL*|пошл(?:ый|ая|ое|ые|ого|ую|ой|ому|ым|ом|ых|ыми)|пошловат\pL*)(?:\PL|$)`)
	youthHotRe   = regexp.MustCompile(`(?i)\bhot(?:ter|test)?[- ](?:pink|weather|days?|nights?|afternoons?|summers?|climates?|sun|outside)\b`)
)

var youthItemRe = regexp.MustCompile(`^(?:[0-9A-Fa-f]{8}){1,2}$`)

// youthRefused reports why a clothing change may not be made to this body: an empty string for the player and for everyone
// pairedAgeOK accepts whose birth date does not make them under 18 and whose age is recorded.
func youthRefused(pedID string) string {
	if s := currentWorld(); pedID == "" || pedID == "player" || s != nil && s.Player.ID == pedID {
		return ""
	}
	if pairedAgeOK(pedID) == "" {
		if n := npcSnapshot(pedID); !youthBornUnder18(n) && youthAgeKnown(n) {
			return ""
		}
	}
	return errYouthClothes.Error()
}

// youthBornUnder18 reports whether a birth date in the record or the bio makes a person under 18 today. A date in another form than YYYY-MM-DD counts as one.
func youthBornUnder18(n NPC) bool {
	born := []string{n.DOB}
	if n.Bio != nil {
		born = append(born, n.Bio.DateOfBirth)
	}
	return slices.ContainsFunc(born, func(d string) bool {
		d = strings.TrimSpace(d)
		t, err := time.Parse("2006-01-02", d)
		return d != "" && (err != nil || t.AddDate(18, 0, 0).After(time.Now()))
	})
}

// youthAgeKnown reports whether a person's age is recorded: a bio or the model gives it, or the age ViceNet guessed stands
// because no quick bio can come and change it. A home or a schedule stored before the quick bio is written is no quick bio.
func youthAgeKnown(n NPC) bool {
	if n.Quick != nil && n.Quick.Age > 0 {
		return true
	}
	if _, _, _, banded := ageBand(n); banded || n.Age <= 0 {
		return banded
	}
	return n.Bio != nil || n.Quick != nil && !n.Quick.Made.IsZero() || n.Persistent || !C().QuickBios || !roleUsable("meta")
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

// youthStyle returns errYouthClothes where a clothing request for a person under 18 names the sexy style or one of its words.
// Hot weather and hot pink are no such words.
func youthStyle(pedID string, asked ...string) error {
	if youthStyleRe.MatchString(youthHotRe.ReplaceAllString(strings.Join(asked, ", "), " ")) && youthRefused(pedID) != "" {
		return errYouthClothes
	}
	return nil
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

// youthInWorkOutfit reports whether an employee may be said to be in their work outfit: true for everyone youthRefused
// accepts, and for the others only where the last reading of what they wear holds every piece the outfit names.
func youthInWorkOutfit(e Employee) bool {
	if youthRefused(e.Key) == "" {
		return true
	}
	wornMu.Lock()
	on := worn[wornKey(e.Key)].Names
	wornMu.Unlock()
	names := workOutfitPieces(e)
	return len(names) > 0 && !slices.ContainsFunc(names, func(name string) bool { return !slices.Contains(on, name) })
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
