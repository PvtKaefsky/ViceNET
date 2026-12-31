package main

import (
	"sort"
	"strings"
	"sync"
	"time"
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

var foldAccents = strings.NewReplacer(
	"à", "a", "â", "a", "ã", "a", "ä", "a", "å", "a", "ç", "c", "è", "e", "ê", "e", "ë", "e", "ì", "i", "î", "i", "ï", "i",
	"ò", "o", "ô", "o", "õ", "o", "ö", "o", "ø", "o", "ù", "u", "û", "u", "ü", "u", "ý", "y", "ß", "ss", "æ", "ae",
	"À", "A", "Á", "A", "Â", "A", "Ã", "A", "Ä", "A", "Å", "A", "Ç", "C", "È", "E", "É", "E", "Ê", "E", "Ë", "E",
	"Ì", "I", "Í", "I", "Î", "I", "Ï", "I", "Ñ", "N", "Ò", "O", "Ó", "O", "Ô", "O", "Õ", "O", "Ö", "O", "Ø", "O",
	"Ù", "U", "Ú", "U", "Û", "U", "Ü", "U", "Ý", "Y", "Æ", "Ae")

// focusNameText: a name as the game can draw it and the command can carry it ("" if there is none).
func focusNameText(name string) string {
	name = asciiOnly(foldAccents.Replace(name))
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
		if name := focusNameText(n.Name); name != "" {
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
