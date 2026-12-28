package main

// (2.2.61) OmniSight's structured frame. One vision request per screenshot now returns everything that took up to
// three before (the scene description, the scene inventory and the object at the centre): the place, the people
// and what they're doing and wearing, vehicles, objects and goods with readable prices, signs, hazards and the
// centre object. The model describes pixels; who is who comes from the game (omniperception.go), never from the
// picture. A partly broken answer keeps the parts that parse; nothing is asked again until the next screenshot.

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

type OFScene struct {
	Type      string `json:"type,omitempty"`
	Desc      string `json:"desc,omitempty"`
	Condition string `json:"cond,omitempty"`
	Lighting  string `json:"light,omitempty"`
}

type OFPerson struct {
	Ref      string     `json:"ref"`
	Box      [4]float64 `json:"box"`
	Activity string     `json:"act,omitempty"`
	Clothing []string   `json:"wear,omitempty"`
	Cond     string     `json:"cond,omitempty"`
	Holding  []string   `json:"hold,omitempty"`
	// filled locally
	Entity     string `json:"entity,omitempty"`     // the game ped it was matched to ("" = unbound)
	EntityName string `json:"entityName,omitempty"` // their name, for the dashboard
	Bind       string `json:"bind,omitempty"`       // how: projection | none | ambiguous | no_camera
}

type OFVehicle struct {
	Ref    string     `json:"ref"`
	Box    [4]float64 `json:"box"`
	Type   string     `json:"type,omitempty"`
	Color  string     `json:"color,omitempty"`
	Cond   string     `json:"cond,omitempty"`
	Entity string     `json:"entity,omitempty"`
}

type OFObject struct {
	Name  string `json:"name"`
	Use   string `json:"use,omitempty"`
	Price string `json:"price,omitempty"`
	Pos   string `json:"pos,omitempty"`
}

// OmniFrame: one screenshot's observations, with what ViceNet itself knew when it was taken.
type OmniFrame struct {
	ID       int         `json:"frameId"`
	Scene    OFScene     `json:"scene"`
	People   []OFPerson  `json:"people"`
	Vehicles []OFVehicle `json:"vehicles"`
	Objects  []OFObject  `json:"objects"`
	Signs    []string    `json:"signs"`
	Hazards  []string    `json:"hazards"`
	Center   string      `json:"center,omitempty"`
	// local metadata (never asked of the model)
	CapturedAt time.Time  `json:"capturedAt"`
	AnsweredAt time.Time  `json:"answeredAt"`
	Chain      string     `json:"saveChain"`
	Player     [3]float64 `json:"player"` // x, y, z
	Interior   int64      `json:"interior"`
	Place      string     `json:"place"`
	Model      string     `json:"model,omitempty"`
	Reason     string     `json:"reason"`  // scheduled | forced
	Invalid    []string   `json:"invalid"` // sections dropped
	Structured bool       `json:"structured"`
	LookMK     string     `json:"-"`
	cap        omniCapture
}

var ofSceneTypes = map[string]bool{"restaurant": true, "bar": true, "nightclub": true, "cafe": true, "beach": true, "pool": true, "office": true, "retail": true,
	"shop": true, "garage": true, "street": true, "residential": true, "park": true, "gas_station": true, "hotel": true, "gym": true, "parking": true,
	"warehouse": true, "industrial": true, "marina": true, "interior": true, "luxury_interior": true, "other": true}

var ofUses = map[string]bool{"buy": true, "rent": true, "use": true, "sit": true, "drive": true, "open": true, "read": true, "none": true}

// omniFramePrompt: the one prompt. Compact on purpose: the input budget stays below the old scene prompt with its
// "described a moment ago" text (no previous description, no previous picture).
func omniFramePrompt(place string, indoors bool, tm, weather string) string {
	where := place + map[bool]string{true: ", interior", false: ", exterior"}[indoors]
	if tm != "" {
		where += ", " + tm
	}
	if !indoors && weather != "" {
		where += ", " + weather
	}
	return renderPrompt("omnisight_frame", map[string]any{"Where": where})
}

var ofJSONRe = regexp.MustCompile(`(?s)\{.*\}`)

func clipS(s string, n int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if len([]rune(s)) > n {
		s = string([]rune(s)[:n])
	}
	return s
}

func clipL(l []string, n, each int) []string {
	var out []string
	for _, x := range l {
		if x = clipS(x, each); x != "" && len(out) < n {
			out = append(out, x)
		}
	}
	return out
}

func okBox(b [4]float64) bool {
	for _, v := range b {
		if v < 0 || v > 1.0001 {
			return false
		}
	}
	return b[2] > b[0] && b[3] > b[1] && (b[2]-b[0])*(b[3]-b[1]) > 0.0004
}

// parseOmniFrame: the model's answer, validated section by section. Not JSON at all: the text is the scene
// description (an older prompt or a model that ignores the format still works as before).
func parseOmniFrame(out string) OmniFrame {
	var f OmniFrame
	m := ofJSONRe.FindString(out)
	var raw map[string]json.RawMessage
	if m == "" || json.Unmarshal([]byte(m), &raw) != nil {
		f.Scene.Desc = clipS(out, 900)
		f.Invalid = append(f.Invalid, "not JSON: kept as the description")
		return f
	}
	f.Structured = true
	if v, ok := raw["scene"]; ok {
		var sc OFScene
		if json.Unmarshal(v, &sc) == nil {
			sc.Type = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(sc.Type), " ", "_"))
			if !ofSceneTypes[sc.Type] {
				sc.Type = "other"
			}
			sc.Desc, sc.Condition, sc.Lighting = clipS(sc.Desc, 600), clipS(sc.Condition, 40), clipS(sc.Lighting, 20)
			f.Scene = sc
		} else {
			var s string
			if json.Unmarshal(v, &s) == nil {
				f.Scene.Desc = clipS(s, 600)
			} else {
				f.Invalid = append(f.Invalid, "scene")
			}
		}
	}
	if v, ok := raw["people"]; ok {
		var l []OFPerson
		if json.Unmarshal(v, &l) == nil {
			for _, p := range l {
				if !okBox(p.Box) || len(f.People) >= 8 {
					continue
				}
				p.Ref = fmt.Sprintf("p%d", len(f.People)+1)
				p.Activity, p.Cond = clipS(p.Activity, 80), clipS(p.Cond, 60)
				p.Clothing, p.Holding = clipL(p.Clothing, 6, 40), clipL(p.Holding, 3, 40)
				p.Entity, p.Bind = "", ""
				f.People = append(f.People, p)
			}
		} else {
			f.Invalid = append(f.Invalid, "people")
		}
	}
	if v, ok := raw["vehicles"]; ok {
		var l []OFVehicle
		if json.Unmarshal(v, &l) == nil {
			for _, x := range l {
				if !okBox(x.Box) || len(f.Vehicles) >= 6 {
					continue
				}
				x.Ref = fmt.Sprintf("v%d", len(f.Vehicles)+1)
				x.Type, x.Color, x.Cond, x.Entity = clipS(x.Type, 30), clipS(x.Color, 30), clipS(x.Cond, 60), ""
				f.Vehicles = append(f.Vehicles, x)
			}
		} else {
			f.Invalid = append(f.Invalid, "vehicles")
		}
	}
	if v, ok := raw["objects"]; ok {
		var l []OFObject
		if json.Unmarshal(v, &l) == nil {
			for _, o := range l {
				o.Name = clipS(o.Name, 40)
				if o.Name == "" || len(f.Objects) >= 30 {
					continue
				}
				o.Use = strings.ToLower(strings.TrimSpace(o.Use))
				if !ofUses[o.Use] {
					o.Use = ""
				}
				o.Price, o.Pos = clipS(o.Price, 24), clipS(o.Pos, 40)
				f.Objects = append(f.Objects, o)
			}
		} else {
			f.Invalid = append(f.Invalid, "objects")
		}
	}
	for _, k := range []string{"signs", "hazards"} {
		if v, ok := raw[k]; ok {
			var l []string
			if json.Unmarshal(v, &l) != nil {
				f.Invalid = append(f.Invalid, k)
				continue
			}
			if k == "signs" {
				f.Signs = clipL(l, 12, 80)
			} else {
				f.Hazards = clipL(l, 5, 80)
			}
		}
	}
	if v, ok := raw["center"]; ok {
		var s string
		if json.Unmarshal(v, &s) == nil {
			f.Center = strings.ToLower(clipS(s, 40))
		} else {
			var o struct {
				Name string `json:"name"`
			}
			if json.Unmarshal(v, &o) == nil {
				f.Center = strings.ToLower(clipS(o.Name, 40))
			} else {
				f.Invalid = append(f.Invalid, "center")
			}
		}
	}
	return f
}

// ingestFrameInventory: the frame's objects and signs go into the scene inventory of that spot (what
// inventoryScene's own request used to do), merged with what was listed there before.
func ingestFrameInventory(f OmniFrame) int {
	if len(f.Objects) == 0 && len(f.Signs) == 0 {
		return 0
	}
	key := spotKey(f.Player[0], f.Player[1], f.Interior)
	invMu.Lock()
	defer invMu.Unlock()
	inv := invs[key]
	if inv == nil {
		inv = &sceneInv{}
		invs[key] = inv
	}
	have := map[string]int{}
	for i, it := range inv.Items {
		have[strings.ToLower(it.Name)] = i
	}
	for _, o := range f.Objects {
		if i, ok := have[strings.ToLower(o.Name)]; ok {
			if o.Price != "" {
				inv.Items[i].Price = o.Price
			}
			continue
		}
		if len(inv.Items) < 60 {
			have[strings.ToLower(o.Name)] = len(inv.Items)
			inv.Items = append(inv.Items, SceneItem{Name: o.Name, What: o.Pos, Use: o.Use, Price: o.Price})
		}
	}
	for _, sg := range f.Signs {
		if !containsStr(inv.Signs, sg) && len(inv.Signs) < 20 {
			inv.Signs = append(inv.Signs, sg)
		}
	}
	inv.At, inv.Place = time.Now(), f.Place
	return len(inv.Items)
}

var ofCenterJunk = regexp.MustCompile(`(?i)^(unknown|none|nothing|person|man|woman|people|vehicle|car|ground|road|floor|wall|sky|building)$`)

// frameCenterName: the centre object, kept for the model the camera was on when the picture was taken, only if
// the game still says the camera is on that same object (learnObject as before; no second request).
func frameCenterName(f OmniFrame) {
	if f.Center == "" || f.LookMK == "" || ofCenterJunk.MatchString(f.Center) {
		return
	}
	if s := currentWorld(); s != nil && s.Player.Look != nil && s.Player.Look.MK == f.LookMK && s.Player.Look.T == 3 {
		learnObject(f.LookMK, f.Center)
	}
}
