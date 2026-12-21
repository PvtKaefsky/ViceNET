package main

// lipsync.go (2.1.71): lip sync through the game's FaceEngine (issue #38's findings). ViceNet.asi hooks
// crExpressions::ProcessAll and writes the speaking ped's face controls into their animation frame; this side sends,
// per line, the loudness curve (jaw), a mouth shape per 40 ms step (lips: shut on M B P, lip to teeth on F V, round
// on O U...), the mood face for the line's tone, and the delay before the audio is really heard.

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"unicode"
)

var (
	faceHookMu  sync.Mutex
	faceHookOn  bool
	faceHookWhy string
	faceHookAsk bool
)

// sendFaceHook: asks ViceNet.asi for the FaceEngine hook (once per game session) when lip sync is on.
func sendFaceHook() {
	if !C().BoneLipsync {
		return
	}
	faceHookMu.Lock()
	ask := !faceHookOn
	faceHookAsk = true
	faceHookMu.Unlock()
	if ask {
		sendCmd("XPRHOOK")
	}
}

func onFaceHook(line []byte) {
	var m struct {
		On  bool   `json:"on"`
		Why string `json:"why"`
	}
	_ = json.Unmarshal(line, &m)
	faceHookMu.Lock()
	faceHookOn, faceHookWhy = m.On, m.Why
	faceHookMu.Unlock()
	if m.On {
		logf("lip sync: FaceEngine hook on (crExpressions::ProcessAll)")
	} else {
		logf("lip sync: FaceEngine hook not available (%s): the jaw bone moves instead", m.Why)
	}
}

func faceHookStatus() map[string]any {
	faceHookMu.Lock()
	defer faceHookMu.Unlock()
	return map[string]any{"on": faceHookOn, "why": faceHookWhy, "asked": faceHookAsk}
}

// Inworld's visemeSymbol -> ViceNet.asi's mouth shape code.
var visemeCode = map[string]byte{
	"aei": 'a', "o": 'o', "ee": 'e', "bmp": 'm', "fv": 'f', "qw": 'w', "r": 's', "l": 's', "th": 's',
	"chjsh": 'c', "cdgknstxyz": 's', "sil": '0', "": '0',
}

// letterShapes: a guess of a word's mouth shapes from its spelling (engines without visemes).
func letterShapes(w string) []byte {
	w = strings.ToLower(w)
	r := []rune(w)
	var out []byte
	for i := 0; i < len(r); i++ {
		c := r[i]
		if !unicode.IsLetter(c) {
			continue
		}
		nx := rune(0)
		if i+1 < len(r) {
			nx = r[i+1]
		}
		two := string([]rune{c, nx})
		switch two {
		case "th":
			out = append(out, 's')
			i++
			continue
		case "ch", "sh":
			out = append(out, 'c')
			i++
			continue
		case "ph":
			out = append(out, 'f')
			i++
			continue
		case "oo", "ou", "ew":
			out = append(out, 'w')
			i++
			continue
		case "ee", "ea", "ie":
			out = append(out, 'e')
			i++
			continue
		}
		switch c {
		case 'a', 'i':
			out = append(out, 'a')
		case 'e':
			if i == len(r)-1 && len(out) > 1 { // a silent final e
				continue
			}
			out = append(out, 'e')
		case 'o':
			out = append(out, 'o')
		case 'u':
			out = append(out, 'w')
		case 'y':
			if i == len(r)-1 {
				out = append(out, 'e')
			} else {
				out = append(out, 's')
			}
		case 'b', 'm', 'p':
			out = append(out, 'm')
		case 'f', 'v':
			out = append(out, 'f')
		case 'w', 'q':
			out = append(out, 'w')
		case 'j':
			out = append(out, 'c')
		case 'h':
			// breath: keeps the shape before it
		default:
			out = append(out, 's')
		}
	}
	return out
}

// mouthShapes: one shape code per step of the loudness curve (levels: 0-f per step, as jawEnvelope makes them).
// Word timing from the engine when there is any (with its visemes, or spelled-out shapes inside each word's time),
// otherwise the text's shapes spread over the steps where the voice is heard.
func mouthShapes(levels string, stepMs int, words []WordTime, text string) string {
	n := len(levels)
	if n == 0 || stepMs <= 0 {
		return ""
	}
	out := make([]byte, n)
	for i := range out {
		out[i] = '0'
	}
	voiced := func(i int) bool { return i >= 0 && i < n && levels[i] >= '2' }
	place := func(codes []byte, a, b int) { // codes spread evenly over steps a..b-1
		if len(codes) == 0 || b <= a {
			return
		}
		for k := a; k < b && k < n; k++ {
			if k < 0 {
				continue
			}
			out[k] = codes[(k-a)*len(codes)/(b-a)]
		}
	}
	if len(words) > 0 {
		for _, w := range words {
			a, b := int(w.Start*1000)/stepMs, int(w.End*1000+float64(stepMs)-1)/stepMs
			var codes []byte
			for _, v := range w.Visemes {
				if c, ok := visemeCode[strings.ToLower(v)]; ok {
					codes = append(codes, c)
				} else {
					codes = append(codes, 's')
				}
			}
			if len(codes) == 0 {
				codes = letterShapes(w.Text)
			}
			place(codes, a, b)
		}
		return string(out)
	}
	// no timing: the words' shapes over the voiced steps, in order
	var all []byte
	for _, w := range strings.Fields(text) {
		all = append(all, letterShapes(w)...)
	}
	var steps []int
	for i := 0; i < n; i++ {
		if voiced(i) {
			steps = append(steps, i)
		}
	}
	if len(all) == 0 || len(steps) == 0 {
		return string(out)
	}
	for j, i := range steps {
		out[i] = all[j*len(all)/len(steps)]
	}
	return string(out)
}

// moodFace: the face for a line's tone, 6 hex digits: eyelids, squint, inner brows up, brow furrow, cheeks, nose.
// ViceNet.asi blends it in with max/min, so the game's own blinks stay.
var moodFaces = map[string]string{
	"neutral": "000000", "bored": "600000", "tired": "800000", "annoyed": "040702", "angry": "060a04",
	"shouting": "050c06", "threatening": "080903", "suspicious": "060500", "sarcastic": "030230", "amused": "020060",
	"happy": "030080", "excited": "0040a0", "flirty": "240060", "nervous": "009300", "scared": "00c400", "sad": "30a200",
	"disgusted": "050609", "surprised": "00b000", "whispering": "000000", "drunk": "a20000", "confident": "020020",
	"pleading": "00b200",
}

func moodFace(tone string) string {
	if m, ok := moodFaces[toneOf(tone).Name]; ok {
		return m
	}
	return "000000"
}

// sendLipsync: the JAW command for one line.
func sendLipsync(id string, pcm *PCM, words []WordTime, text, tone string, viaVISE bool) {
	c := C()
	lv := jawEnvelope(pcm, 40)
	if lv == "" {
		return
	}
	sh := mouthShapes(lv, 40, words, text)
	if sh == "" {
		sh = "-"
	}
	delay := 0
	if viaVISE {
		delay = c.LipsyncDelayMs // VISE starts the WAV a little after it's asked to
	}
	str := c.LipsyncStrength
	if str <= 0 {
		str = 100
	}
	sendCmd("JAW", id, "40", lv, sh, moodFace(tone), itoa(delay), itoa(str))
}

func registerLipsync(mux interface {
	HandleFunc(string, func(http.ResponseWriter, *http.Request))
}) {
	mux.HandleFunc("GET /api/fw/facehook", func(w http.ResponseWriter, r *http.Request) { ok(w, faceHookStatus()) })
}
