package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
)

// ViceNet's settings inside the game (2.0.28), on VISE 0.4's UI kit: a purple Settings page in the game's own look,
// on the shared Mods page (F10 / LB + RB) as "ViceNet". ViceNet.asi gives the Luau side the rows (SETMODEL); a
// change made there comes back as {"t":"setchg"} and is saved like a change on the dashboard. The dashboard has
// every setting; the game page has the ones you'd change while playing. Without VISE's UI kit (scripts\lib\
// ui_kit.luau, VISE 0.4+) nothing shows and nothing else changes.

type gsRow struct {
	Key, Tab, Kind, Label, Desc string
	Options                     []string // choice: the values; labels in OptLabels
	OptLabels                   []string
	Min, Max, Step              float64
}

var gsRows = []gsRow{
	{Key: "ai_on", Tab: "Talk", Kind: "toggle", Label: "AI On", Desc: "Off: ViceNet makes no AI calls at all (talk, texts, Game Master, voices). Your people stay; nothing is lost."},
	{Key: "subtitles", Tab: "Talk", Kind: "toggle", Label: "Subtitles", Desc: "Show what NPCs say."},
	{Key: "subtitle_mode", Tab: "Talk", Kind: "choice", Label: "Where Lines Show", Desc: "Overhead: above the head when close and on screen, at the bottom otherwise.",
		Options: []string{"overhead", "bottom", "npc", "off"}, OptLabels: []string{"Overhead", "Bottom", "NPCs Only", "Off"}},
	{Key: "subs_offscreen_bottom", Tab: "Talk", Kind: "toggle", Label: "Off-Screen Lines At Bottom", Desc: "On: when the person speaking is off screen, their line shows at the bottom. Off: it isn't shown."},
	{Key: "nearby_radius", Tab: "Talk", Kind: "slider", Label: "Nearby Radius (m)", Desc: "Only NPCs this close talk and hear you.", Min: 6, Max: 40, Step: 1},
	{Key: "game_master", Tab: "Talk", Kind: "toggle", Label: "Game Master", Desc: "NPC-to-NPC scenes and follower check-ins."},
	{Key: "narration_spoken", Tab: "Talk", Kind: "toggle", Label: "Spoken Narration", Desc: "The narrator reads narration aloud."},
	{Key: "volume", Tab: "Talk", Kind: "slider", Label: "Voice Volume", Desc: "AI voices' loudness.", Min: 0, Max: 2, Step: 0.1},

	{Key: "formation", Tab: "Companions", Kind: "choice", Label: "Formation", Desc: "How everyone following you walks with you.",
		Options: []string{"loose", "line", "column", "wedge", "circle"}, OptLabels: []string{"Loose", "Line", "Column", "Wedge", "Circle"}},
	{Key: "formation_spacing", Tab: "Companions", Kind: "slider", Label: "Spacing (m)", Desc: "Metres between companions.", Min: 0.5, Max: 6, Step: 0.5},
	{Key: "companion_pace", Tab: "Companions", Kind: "choice", Label: "Pace", Desc: "Your pace, or always walk / run / sprint.",
		Options: []string{"auto", "walk", "run", "sprint"}, OptLabels: []string{"Your Pace", "Walk", "Run", "Sprint"}},
	{Key: "companion_menu", Tab: "Companions", Kind: "toggle", Label: "Companion menu", Desc: "Companion beside the game's Greet and Taunt when you focus on a companion: give an item, give or take a weapon, hold hands, two-person animations."},
	{Key: "interact_menu", Tab: "Companions", Kind: "toggle", Label: "Interact menu", Desc: "Interact in the same place on everybody else: give an item, and two-person animations. A hug, a kiss or a touch is asked for, and they answer."},
	{Key: "focus_names", Tab: "Companions", Kind: "toggle", Label: "Names in the focus menu", Desc: "Under Greet and Taunt, the name ViceNet has for them instead of the game's own word (Dancer)."},
	{Key: "npc_manage", Tab: "Companions", Kind: "toggle", Label: "Manage companions", Desc: "Manage in the corner menu when you stand right next to a companion: fix follow, fix combat, wait, follow in car or on foot, give gun, remove."},
	{Key: "companion_icon", Tab: "Companions", Kind: "choice", Label: "Companion Map Icon", Desc: "The icon companions get on the map.",
		Options: []string{"location", "objective", "dot"}, OptLabels: []string{"Location", "Objective", "Small Dot"}},

	{Key: "meetup_blips", Tab: "World", Kind: "toggle", Label: "Meetup Map Icons", Desc: "An icon on every planned meetup, gone an hour after."},
	{Key: "workplace_blips", Tab: "World", Kind: "toggle", Label: "Workplace Map Icons", Desc: "A blue icon on every place you have people working at."},
	{Key: "takeover_cars", Tab: "World", Kind: "toggle", Label: "Visitors From Traffic", Desc: "A visitor's car takes the place of a traffic car out of sight."},
	{Key: "stealth", Tab: "World", Kind: "toggle", Label: "Sneaking Hides You", Desc: "While crouched, NPCs only know you're there once they see you."},
	{Key: "native_prompt", Tab: "World", Kind: "toggle", Label: "TALK Prompt", Desc: "The game's TALK prompt on the person you face."},
	{Key: "key_npc_talk", Tab: "World", Kind: "choice", Label: "Talk Key", Desc: "The key that talks to the person you face. F uses the game's TALK prompt; any other key talks to them straight away (no game prompt shown).",
		Options: []string{"70", "69", "71", "72", "84", "89", "85", "74", "75", "66", "78", "90", "88", "67", "86"}, OptLabels: []string{"F", "E", "G", "H", "T", "Y", "U", "J", "K", "B", "N", "Z", "X", "C", "V"}},
	{Key: "talk_prompt_mode", Tab: "World", Kind: "choice", Label: "TALK Does", Desc: "Open the text box with them picked, or pick them for voice chat.",
		Options: []string{"textbox", "voice"}, OptLabels: []string{"Open Text Box", "Voice Chat"}},
	{Key: "conversations_only", Tab: "World", Kind: "toggle", Label: "Conversations Only", Desc: "Every event system off (reactions, narration, street events, texts, jobs, walk-ins); talking stays."},
	{Key: "game_phone", Tab: "World", Kind: "toggle", Label: "Phone In The Game Phone", Desc: "The ViceNet app opens inside the game's phone."},
	{Key: "bone_lipsync", Tab: "World", Kind: "toggle", Label: "Face Lip Sync", Desc: "Mouths move with the AI voice (the game's FaceEngine: jaw, lip shapes, mood face)."},
}

var (
	gsMu      sync.Mutex
	gsLastSig string
)

// gsModel: the rows with their current values, one line each (fields 0x1F, options 0x1E, rows 0x1D).
func gsModel() string {
	b, _ := json.Marshal(storedConfig()) // (2.5.5) as saved
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	var rows []string
	for _, r := range gsRows {
		r = gsLocal(r)
		val := ""
		switch v := m[r.Key].(type) {
		case bool:
			val = map[bool]string{true: "1", false: "0"}[v]
		case float64:
			val = strconv.FormatFloat(v, 'f', -1, 64)
		case string:
			val = v
		}
		if r.Key == "subtitle_mode" && (val == "" || val == "native") {
			val = "overhead"
		}
		f := []string{r.Key, r.Tab, r.Kind, r.Label, val, strings.Join(r.Options, "\x1E"), strings.Join(r.OptLabels, "\x1E"),
			fmt.Sprint(r.Min), fmt.Sprint(r.Max), fmt.Sprint(r.Step), r.Desc}
		for i := range f {
			f[i] = strings.Map(func(c rune) rune {
				if c == '\t' || c == '\n' || c == '\r' {
					return ' '
				}
				return c
			}, f[i])
		}
		rows = append(rows, strings.Join(f, "\x1F"))
	}
	return strings.Join(rows, "\x1D")
}

// sendGameSettingsPage: the page's rows to the game (only when something changed).
func sendGameSettingsPage(force bool) {
	m := gsModel()
	gsMu.Lock()
	same := m == gsLastSig && !force
	gsLastSig = m
	gsMu.Unlock()
	if !same {
		sendCmd("APPSET", m)
	}
}

// gameSettingChanged: a row changed on the game's ViceNet page.
func gameSettingChanged(k, val string) {
	c := struct{ K, V string }{k, val}
	var row *gsRow
	for i := range gsRows {
		if gsRows[i].Key == c.K {
			row = &gsRows[i]
		}
	}
	if row == nil {
		logf("in-game page: no setting %q (ignored)", c.K)
		return
	}
	var v any
	switch {
	case row.Key == "key_npc_talk": // (2.1.36) a key code (the options are numbers)
		n, err := strconv.Atoi(c.V)
		if err != nil || n <= 0 || n > 255 {
			return
		}
		v = n
	case row.Kind == "toggle":
		v = c.V == "1" || c.V == "true"
	case row.Kind == "slider":
		f, err := strconv.ParseFloat(c.V, 64)
		if err != nil {
			return
		}
		if f < row.Min {
			f = row.Min
		}
		if f > row.Max {
			f = row.Max
		}
		v = f
	default:
		ok := false
		for _, o := range row.Options {
			if o == c.V {
				ok = true
			}
		}
		if !ok {
			return
		}
		v = c.V
	}
	b, _ := json.Marshal(map[string]any{c.K: v})
	updateConfig(func(cf *Config) { _ = json.Unmarshal(b, cf) })
	logf("setting from the game's ViceNet page: %s = %v", c.K, v)
	switch c.K {
	case "formation", "formation_spacing", "companion_pace", "companions_fight", "keep_passenger_seat", "companion_catch_up_m", "companions_draw_guns", "companion_combat_nav", "back_guns":
		sendFormation()
	case "ai_on": // (2.0.89)
		if C().AIOn {
			uiToast("ViceNet AI on")
		} // (2.2.29) switched off: no message in the game (story missions stay clean)
	}
	sendGameSettings()
	gsMu.Lock()
	gsLastSig = gsModel() // the page already shows it
	gsMu.Unlock()
}
