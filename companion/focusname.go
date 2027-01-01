package main

import (
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

// The name in the game's focus menu. Under Greet / Taunt the game writes its own word for a person it has
// no name for ("DANCER", "LOCALS"); ViceNet.asi puts the name ViceNet has for them there instead
// (plugin/src/focusname.h). This tells it who has a name (FNAMES) and who is in the middle of the screen
// (FNLOOK). The setting is "focus_names".

const (
	focusNamesMax   = 32 // as FN_MAX in focusname.h
	focusNamesReach = 30.0
	focusNameLen    = 40
)

var (
	fnMu       sync.Mutex
	fnSent     string
	fnSentLook string
	fnSentAt   time.Time
)

// focusNamesReset: a fresh ViceNet.asi knows nothing of all this.
func focusNamesReset() {
	fnMu.Lock()
	fnSent, fnSentLook, fnSentAt = "", "", time.Time{}
	fnMu.Unlock()
}

// foldLetters: the plain letters for each Latin letter with a mark, and the few that are letters of their own.
var foldLetters = map[string]string{
	"'":  "\u02bb\u02bc",
	"A":  "ÀÁÂÃÄÅĀĂĄǍǞǠǺȀȂȦḀẠẢẤẦẨẪẬẮẰẲẴẶ",
	"a":  "àáâãäåāăąǎǟǡǻȁȃȧḁạảấầẩẫậắằẳẵặ",
	"Ae": "Æ",
	"ae": "æ",
	"B":  "ḂḄḆ",
	"b":  "ḃḅḇ",
	"C":  "ÇĆĈĊČḈ",
	"c":  "çćĉċčḉ",
	"D":  "ÐĎĐḊḌḎḐḒ",
	"d":  "ðďđḋḍḏḑḓ",
	"E":  "ÈÉÊËĒĔĖĘĚƏȄȆȨḔḖḘḚḜẸẺẼẾỀỂỄỆ",
	"e":  "èéêëēĕėęěȅȇȩḕḗḙḛḝẹẻẽếềểễệə",
	"F":  "Ḟ",
	"f":  "ḟ",
	"G":  "ĜĞĠĢǦǴḠ",
	"g":  "ĝğġģǧǵḡ",
	"H":  "ĤĦȞḢḤḦḨḪ",
	"h":  "ĥħȟḣḥḧḩḫẖ",
	"I":  "ÌÍÎÏĨĪĬĮİǏȈȊḬḮỈỊ",
	"i":  "ìíîïĩīĭįıǐȉȋḭḯỉị",
	"J":  "Ĵ",
	"j":  "ĵǰ",
	"K":  "ĶǨḰḲḴ",
	"k":  "ķǩḱḳḵ",
	"L":  "ĹĻĽŁḶḸḺḼ",
	"l":  "ĺļľłḷḹḻḽ",
	"M":  "ḾṀṂ",
	"m":  "ḿṁṃ",
	"N":  "ÑŃŅŇŊǸṄṆṈṊ",
	"n":  "ñńņňŋǹṅṇṉṋ",
	"O":  "ÒÓÔÕÖØŌŎŐƠǑǪǬȌȎȪȬȮȰṌṎṐṒỌỎỐỒỔỖỘỚỜỞỠỢ",
	"o":  "òóôõöøōŏőơǒǫǭȍȏȫȭȯȱṍṏṑṓọỏốồổỗộớờởỡợ",
	"Oe": "Œ",
	"oe": "œ",
	"P":  "ṔṖ",
	"p":  "ṕṗ",
	"R":  "ŔŖŘȐȒṘṚṜṞ",
	"r":  "ŕŗřȑȓṙṛṝṟ",
	"S":  "ŚŜŞŠȘṠṢṤṦṨ",
	"s":  "śŝşšșṡṣṥṧṩ",
	"SS": "ẞ",
	"ss": "ß",
	"T":  "ŢŤŦȚṪṬṮṰ",
	"t":  "ţťŧțṫṭṯṱẗ",
	"Th": "Þ",
	"th": "þ",
	"U":  "ÙÚÛÜŨŪŬŮŰŲƯǓǕǗǙǛȔȖṲṴṶṸṺỤỦỨỪỬỮỰ",
	"u":  "ùúûüũūŭůűųưǔǖǘǚǜȕȗṳṵṷṹṻụủứừửữự",
	"V":  "ṼṾ",
	"v":  "ṽṿ",
	"W":  "ŴẀẂẄẆẈ",
	"w":  "ŵẁẃẅẇẉẘ",
	"X":  "ẊẌ",
	"x":  "ẋẍ",
	"Y":  "ÝŶŸȲẎỲỴỶỸ",
	"y":  "ýÿŷȳẏẙỳỵỷỹ",
	"Z":  "ŹŻŽẐẒẔ",
	"z":  "źżžẑẓẕ",
}

var foldAccents = func() *strings.Replacer {
	var l []string
	for plain, marked := range foldLetters {
		for _, r := range marked {
			l = append(l, string(r), plain)
		}
	}
	return strings.NewReplacer(l...)
}()

// focusNameText: a name as the game can draw it and the command can carry it ("" if there is none). A name
// with letters that have no plain form here (Cyrillic, Chinese ...) is none: better the game's word than half a name.
func focusNameText(name string) string {
	name = foldAccents.Replace(name)
	if strings.ContainsFunc(name, func(r rune) bool { return r > unicode.MaxASCII && unicode.IsLetter(r) }) {
		return ""
	}
	name = asciiOnly(name)
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune("|=~<>", r) { // the command's own marks, and the game's text codes
			return ' '
		}
		return r
	}, name)
	name = strings.Join(strings.Fields(name), " ")
	if strings.EqualFold(name, "someone") {
		return ""
	}
	if len(name) > focusNameLen {
		name = strings.TrimSpace(name[:focusNameLen])
	}
	return name
}

// focusNames: "id=name|id=name" for the nearest people who have one, the game's own persistent people
// (PC) included, but nobody the story needs. Only reads: nobody gets a name because of this.
func focusNames(s *Snapshot) string {
	if s == nil {
		return ""
	}
	type near struct {
		id string
		d  float64
	}
	var l []near
	for _, p := range s.Peds {
		if !p.Human || p.Prot || p.ID == "" || p.ID == noID {
			continue
		}
		if d := dist(p.X, p.Y, p.Z, s.Player.X, s.Player.Y, s.Player.Z); d <= focusNamesReach {
			l = append(l, near{p.ID, d})
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].d < l[j].d })
	var out []string
	npcMu.Lock()
	for _, p := range l {
		n := lookup(p.id)
		if n == nil {
			continue
		}
		if name := forkFocusName(n.Name, p.id, s); name != "" {
			if out = append(out, p.id+"="+name); len(out) == focusNamesMax {
				break
			}
		}
	}
	npcMu.Unlock()
	sort.Strings(out) // the same people in any order: nothing new to send
	return strings.Join(out, "|")
}

// syncFocusNames: with every snapshot; sent when it changes, and every 10 s.
func syncFocusNames(s *Snapshot) {
	nuiMu.Lock()
	labels := nuiLabels
	nuiMu.Unlock()
	names, look := "", noID
	if labels && C().FocusNames {
		if names = focusNames(s); names != "" {
			if id := lookingAt(s); id != "" {
				look = id
			}
		}
	}
	fnMu.Lock()
	again := names != "" && time.Since(fnSentAt) > 10*time.Second
	sendNames := names != fnSent || again
	sendLook := (look != fnSentLook && (fnSentLook != "" || look != noID)) || again
	fnSent, fnSentLook = names, look
	if sendNames {
		fnSentAt = time.Now()
	}
	fnMu.Unlock()
	if sendNames {
		sendCmd("FNAMES", names)
	}
	if sendLook {
		sendCmd("FNLOOK", look)
	}
}
