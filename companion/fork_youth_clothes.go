package main

import (
	"errors"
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

// youthBornUnder18 reports whether a birth date in the record or the bio makes a person under 18 today or on the game's date, taken as the start of the game's year while it is not known. A date in another form than YYYY-MM-DD counts as one.
func youthBornUnder18(n NPC) bool {
	born := []string{n.DOB}
	if n.Bio != nil {
		born = append(born, n.Bio.DateOfBirth)
	}
	return slices.ContainsFunc(born, func(d string) bool {
		d = strings.TrimSpace(d)
		t, err := time.Parse("2006-01-02", d)
		adult := t.AddDate(18, 0, 0)
		return d != "" && (err != nil || adult.After(time.Now()) || adult.After(gameDateOrStart()))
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
// other than by 8 or 16 hex digits.
func youthClothesOK(pedID string, add, rm []string) error {
	if youthRefused(pedID) == "" {
		return nil
	}
	if slices.ContainsFunc(slices.Concat(add, rm), func(x string) bool { return !youthItemRe.MatchString(x) }) {
		return errYouthClothes
	}
	items, err := listWorn(pedID)
	if err != nil {
		return err
	}
	worn := map[string]string{}
	for _, p := range wornPieces(items) {
		worn[p.ID] = p.Category
	}
	need := 0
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
			return errYouthClothes
		}
		worn[id] = it.Category
	}
	if need&^youthCover(worn) != 0 {
		return errYouthClothes
	}
	return nil
}

// youthCover returns the body parts that the worn pieces, kit to category, cover without counting underwear and the like.
func youthCover(worn map[string]string) int {
	have := 0
	for id, c := range worn {
		if it, known := clothItemByID(id); known && !youthBare(it) {
			have |= youthBody[c]
		}
	}
	if have&youthUpper != 0 {
		have |= youthOuter
	}
	return have
}

// youthGone returns the clothes in before that are no longer in now where a person youthRefused refuses lost a covered
// body part with them, and nothing otherwise.
func youthGone(pedID string, before, now []string) []string {
	if youthRefused(pedID) == "" {
		return nil
	}
	worn := map[string]string{}
	for _, p := range wornPieces(now) {
		worn[p.ID] = p.Category
	}
	need, gone := 0, []clothPiece{}
	for _, p := range wornPieces(before) {
		if _, on := worn[p.ID]; !on {
			need |= youthParts(p.Category)
			gone = append(gone, p)
		}
	}
	if need&^youthCover(worn) == 0 {
		return nil
	}
	return pieceItems(gone)
}

// youthKeepCover reads what the person wears and, through restoreMissing, puts back what youthGone finds missing from tx.Before,
// or all of tx.Before where they can't be read.
func youthKeepCover(pedID string, tx *outfitTxRec) {
	if youthRefused(pedID) == "" {
		return
	}
	now, err := readWornSettled(pedID, 0)
	back := youthGone(pedID, tx.Before, now)
	if err != nil {
		back = tx.Before
	}
	restoreMissing(pedID, tx, now, back, nil)
}

// youthStyle returns errYouthClothes where a clothing request for a person under 18 names the sexy style or one of its words.
// Hot weather and hot pink are no such words.
func youthStyle(pedID string, asked ...string) error {
	if youthStyleRe.MatchString(youthHotRe.ReplaceAllString(strings.Join(asked, ", "), " ")) && youthRefused(pedID) != "" {
		return errYouthClothes
	}
	return nil
}

// youthInWorkOutfit reports whether an employee may be said to be in their work outfit: true for everyone youthRefused
// accepts, and for the others only where the last reading of what they wear holds every piece the outfit names.
func youthInWorkOutfit(e Employee) bool {
	if youthRefused(e.Key) == "" {
		return true
	}
	wornMu.Lock()
	on := ", " + strings.Join(worn[wornKey(e.Key)].Names, ", ") + ", "
	wornMu.Unlock()
	names := workOutfitPieces(e)
	return len(names) > 0 && !slices.ContainsFunc(names, func(name string) bool { return !strings.Contains(on, ", "+name+", ") })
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
