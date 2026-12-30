package main

// (2.3.0) The right voice for who's speaking: one place decides whether a voice may be used for someone.
//
//   - Their sex comes from the game (the ped's own IS_PED_MALE, read every update) or their saved record (which was
//     made from it). A person nobody can resolve (no record, no ped) is UNKNOWN, never "female because the default
//     is false": they get no automatic voice at all, and the line is shown as a subtitle.
//   - Every voice is classified from what's actually known about it: the engines' built-in voice lists, the voice
//     catalogue (designed and library voices carry their sex), Windows' own voice attributes, Piper's speaker lists,
//     Pocket-TTS's voice names, and clones of the person's own game recording (their voice by construction). A voice
//     nobody can classify is never picked automatically.
//   - The voice a line is said in is checked against the speaker before it's used: a saved first voice, a stock
//     pick, a configured list, a clone, a designed voice. One that doesn't fit is rejected (the reason is kept for
//     the dashboard) and a verified voice of their sex is used instead.
//   - Lines made ahead are keyed by the engine, the person, their sex, the voice, the tone and the text.

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// verifiedSex: whether someone is a man, and where that comes from ("game": the live ped; "record": their saved
// record, made from the game's ped). ok false: unknown.
func verifiedSex(n NPC) (male bool, src string, ok bool) {
	if n.ID != "" && n.ID != "player" {
		if s := currentWorld(); s != nil {
			if p, found := s.ped(n.ID); found && p.Human && (n.Model == 0 || p.Model == 0 || p.Model == n.Model) {
				return p.Male, "game", true
			}
		}
	}
	if n.Key != "" { // a real record: made from a live ped (or a persona whose sex was set when it was made)
		return n.Male, "record", true
	}
	return false, "", false
}

// pocketSex: Pocket-TTS's stock voices by name (the voices it ships with; unclear names are left out).
var pocketSex = map[string]bool{"alba": false, "anna": false, "azelma": false, "cosette": false, "eponine": false, "eve": false,
	"fantine": false, "jane": false, "mary": false, "vera": false, "bill_boerst": true, "charles": true, "george": true,
	"jean": true, "javert": true, "marius": true, "michael": true, "paul": true, "peter_yearsley": true, "stuart_bell": true}

// voiceClass: "male", "female", "own" (cloned from the person's own game recording) or "" (unknown).
func voiceClass(engine, v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	sex := func(m bool) string { return map[bool]string{true: "male", false: "female"}[m] }
	in := func(l []string) bool {
		for _, x := range l {
			if x == v {
				return true
			}
		}
		return false
	}
	// designed, library and catalogue voices carry their sex
	dvMu.Lock()
	for _, d := range dvVoices {
		if d.VoiceID == v && (d.Provider == engine || engine == "") {
			dvMu.Unlock()
			return sex(d.Male)
		}
	}
	dvMu.Unlock()
	// a clone made from a recording of the game voice itself
	cloneMu.Lock()
	for k, id := range clones {
		if id == v && strings.HasPrefix(k, engine+"|") {
			cloneMu.Unlock()
			return "own"
		}
	}
	cloneMu.Unlock()
	switch engine {
	case "openai":
		if cl := customServerClass(v); cl != "" {
			return cl
		}
		switch {
		case strings.HasPrefix(v, "am_") || strings.HasPrefix(v, "bm_"):
			return "male"
		case strings.HasPrefix(v, "af_") || strings.HasPrefix(v, "bf_"):
			return "female"
		case in(openAIVoicesMale):
			return "male"
		case in(openAIVoicesFemale):
			return "female"
		}
	case "elevenlabs":
		if in(elevenMale) {
			return "male"
		}
		if in(elevenFemale) {
			return "female"
		}
	case "inworld":
		if in(inworldMale) {
			return "male"
		}
		if in(inworldFemale) {
			return "female"
		}
	case "fishaudio":
		return fishAudioVoiceClass(v)
	case "gemini":
		for _, g := range geminiVoices {
			if strings.EqualFold(g.Name, v) {
				return sex(g.Male)
			}
		}
	case "piper":
		model, sp, _ := strings.Cut(v, "#")
		if sp != "" {
			for _, byS := range l2Speakers {
				for m, l := range byS {
					for _, x := range l {
						if x == sp {
							return sex(m)
						}
					}
				}
			}
			return ""
		}
		name := piperModelName(model)
		if piperMaleModels[name] {
			return "male"
		}
		if piperFemaleModels[name] {
			return "female"
		}
	case "pockettts":
		return pocketClass(v)
	case "qwen3tts":
		if strings.HasPrefix(v, "qref:") {
			return "own" // their own reference recording, cloned locally
		}
		if pv, ok := strings.CutPrefix(v, "qpocket:"); ok {
			return pocketClass(pv)
		}
		return sapiClass(v) // no reference yet: a Windows voice
	case "windows", "":
		return sapiClass(v)
	}
	return ""
}

// customServerClass: an OpenAI-compatible voice server of your own (not OpenAI, not Kokoro) has no voice list ViceNet
// knows; there, your Male / Female voice lists are the mapping (a voice in both lists counts as neither).
func customServerClass(v string) string {
	c := C()
	if c.TTSProvider == "" || c.TTSProvider == "openai" || c.TTSProvider == "kokoro" {
		return ""
	}
	inM, inF := false, false
	for _, x := range c.MaleVoices {
		inM = inM || x == v
	}
	for _, x := range c.FemaleVoices {
		inF = inF || x == v
	}
	switch {
	case inM && !inF:
		return "male"
	case inF && !inM:
		return "female"
	}
	return ""
}

func pocketClass(v string) string {
	if rest, ok := strings.CutPrefix(v, "pref:"); ok {
		switch {
		case strings.HasPrefix(rest, "m:"):
			return "male"
		case strings.HasPrefix(rest, "f:"):
			return "female"
		}
		return ""
	}
	name := strings.TrimPrefix(v, "pvoice:")
	if m, ok := pocketSex[name]; ok {
		return map[bool]string{true: "male", false: "female"}[m]
	}
	return ""
}

// sapiClass: a Windows voice by the gender Windows itself reports for it ("Name@pitch=..." variants included).
func sapiClass(v string) string {
	base, _, _ := strings.Cut(v, "@")
	for _, x := range sapiInstalled() {
		if strings.EqualFold(x[0], base) {
			switch strings.ToLower(x[1]) {
			case "male":
				return "male"
			case "female":
				return "female"
			}
		}
	}
	return ""
}

// voiceFits: a voice may be used for someone of this sex.
func voiceFits(engine, v string, male bool) (bool, string) {
	switch cl := voiceClass(engine, v); cl {
	case "own":
		return true, ""
	case "male", "female":
		if (cl == "male") == male {
			return true, ""
		}
		return false, fmt.Sprintf("%s is a %s voice", v, cl)
	}
	return false, v + " can't be verified as a " + map[bool]string{true: "man's", false: "woman's"}[male] + " voice"
}

// verifiedPool: the engine's stock voices of this sex that are verified as such (lists that fall back to every
// voice when none of a sex is installed are filtered here).
func verifiedPool(engine string, male bool) []string {
	var out []string
	cands := defaultVoicePool(male)
	if c := C(); engine == "openai" && c.TTSProvider != "" && c.TTSProvider != "openai" && c.TTSProvider != "kokoro" {
		cands = map[bool][]string{true: c.MaleVoices, false: c.FemaleVoices}[male] // your own server's voices
	}
	for _, v := range cands {
		if ok, _ := voiceFits(engine, v, male); ok {
			out = append(out, v)
		}
	}
	return out
}

// stockVoice: a verified stock voice of their sex, the same one for them every time ("" if the engine has none).
func stockVoice(engine string, n NPC, male bool) string {
	pool := verifiedPool(engine, male)
	if len(pool) == 0 {
		return ""
	}
	return pool[seeded(firstNonEmpty(n.Key, n.Name, n.ID), "voice")%uint32(len(pool))]
}

// voiceRes: what the resolver decided for one line.
type voiceRes struct {
	Time     time.Time `json:"time"`
	Key      string    `json:"key"`
	Name     string    `json:"name"`
	Entity   string    `json:"entity,omitempty"`
	Model    int64     `json:"model,omitempty"`
	Gender   string    `json:"gender"` // male | female | unknown
	GenderBy string    `json:"gender_source,omitempty"`
	Engine   string    `json:"engine"`
	Voice    string    `json:"voice,omitempty"`
	Class    string    `json:"voice_class,omitempty"`
	Source   string    `json:"source"` // saved | override | bank | clone | designed | library | stock | engine | none
	Temp     bool      `json:"temporary,omitempty"`
	Rejected []string  `json:"rejected,omitempty"`
}

var (
	vdMu   sync.Mutex
	vdLast = map[string]voiceRes{}
)

func keepVoiceRes(r voiceRes) {
	vdMu.Lock()
	defer vdMu.Unlock()
	k := firstNonEmpty(r.Key, r.Entity, r.Name)
	vdLast[k] = r
	if len(vdLast) > 400 {
		var oldest string
		var ot time.Time
		for k2, v := range vdLast {
			if oldest == "" || v.Time.Before(ot) {
				oldest, ot = k2, v.Time
			}
		}
		delete(vdLast, oldest)
	}
}

// ResolveNPCVoice: the voice to say a line in for n, given the voice the engine-specific steps chose (candidate)
// and where it came from. Returns "" when no correct voice exists: the line is then shown, not voiced.
func ResolveNPCVoice(n NPC, candidate, source string, override bool) (string, voiceRes) {
	c := C()
	r := voiceRes{Time: time.Now(), Key: n.Key, Name: n.Name, Entity: n.ID, Model: n.Model, Engine: c.TTSEngine, Source: source}
	male, by, ok := verifiedSex(n)
	if !ok {
		r.Gender, r.Source = "unknown", "none"
		r.Rejected = append(r.Rejected, "who's speaking couldn't be resolved: no voice is guessed (subtitles only)")
		keepVoiceRes(r)
		return "", r
	}
	r.Gender, r.GenderBy = map[bool]string{true: "male", false: "female"}[male], by
	if override && candidate != "" { // a voice you set for them yourself
		r.Voice, r.Class, r.Source = candidate, voiceClass(c.TTSEngine, candidate), "override"
		keepVoiceRes(r)
		return candidate, r
	}
	if candidate != "" {
		if fits, why := voiceFits(c.TTSEngine, candidate, male); fits {
			r.Voice, r.Class = candidate, voiceClass(c.TTSEngine, candidate)
			keepVoiceRes(r)
			return candidate, r
		} else {
			r.Rejected = append(r.Rejected, source+": "+why)
		}
	}
	if v := stockVoice(c.TTSEngine, n, male); v != "" {
		r.Voice, r.Class, r.Source, r.Temp = v, voiceClass(c.TTSEngine, v), "stock", true
		keepVoiceRes(r)
		return v, r
	}
	r.Source = "none"
	r.Rejected = append(r.Rejected, "the "+c.TTSEngine+" engine has no verified "+r.Gender+" voice: subtitles only")
	keepVoiceRes(r)
	return "", r
}

var errNoVerifiedVoice = fmt.Errorf("no voice verified for who's speaking: the line is shown as a subtitle")

// voiceStale: the entity this line was made for is someone else now (GTA reuses entity references): a different
// model or sex on that entity, so the line isn't said by whoever stands there now.
func voiceStale(u *utterance) bool {
	if u == nil || u.npc == nil || u.id == "" || u.narrator {
		return false
	}
	s := currentWorld()
	if s == nil {
		return false
	}
	if u.npc.Persistent || u.npc.VNID != "" { // a kept person is matched by who they are, not the entity's model
		return false
	}
	p, ok := s.ped(u.id)
	if !ok || !p.Human {
		return false
	}
	if u.npc.Model != 0 && p.Model != 0 && p.Model != u.npc.Model {
		return true
	}
	if u.npc.Key != "" && p.Male != u.npc.Male {
		return true
	}
	return false
}

func webVoiceDiag(mux *http.ServeMux) {
	mux.HandleFunc("/api/v1/voice/diagnostics", func(w http.ResponseWriter, r *http.Request) {
		vdMu.Lock()
		out := make([]voiceRes, 0, len(vdLast))
		for _, v := range vdLast {
			out = append(out, v)
		}
		vdMu.Unlock()
		sort.Slice(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
		counts := map[string]int{}
		for _, v := range out {
			counts[v.Source]++
			if len(v.Rejected) > 0 {
				counts["rejected"]++
			}
		}
		writeJSON(w, map[string]any{"recent": out, "counts": counts})
	})
	// a check for someone with no bio yet: which voice their first line would get, nothing spoken or made
	mux.HandleFunc("/api/v1/voice/diagnostics/test", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		n := npcSnapshot(id)
		cand := voiceFor(n)
		v, res := ResolveNPCVoice(n, cand, "stock", hasVoiceOverride(n))
		writeJSON(w, map[string]any{"voice": v, "resolution": res, "has_bio": n.Bio != nil})
	})
}
