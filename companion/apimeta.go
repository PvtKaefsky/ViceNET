package main

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// (2.1.28) A mod's own data on a person, through the API, with where it came from:
//
//	POST /api/v1/actors/{id}/meta  {"key": "loyalty", "value": 72, "description": "...", "prompt": true}
//	     (the mod: "mod" in the body, else the X-ViceNet-Mod header). The field is "<mod>.<key>": defined on first
//	     use (its type from the value), noted on the Plugin Hub under that mod, and shown on the NPC's page with
//	     the mod's name and when it was set. "value": null removes it. "prompt": true also puts it in the person's
//	     own prompt as "<key>: <value> (from <mod>)".
//	GET  /api/v1/actors/{id}/meta  every field on them, each with its source

var modKeyRe = regexp.MustCompile(`[^a-z0-9_]+`)

func modFieldPlugin(mod string) string {
	p := strings.Trim(modKeyRe.ReplaceAllString(strings.ToLower(mod), "_"), "_")
	if p == "" {
		p = "api"
	}
	return p
}

func apiActorMeta(h func(string, func(http.ResponseWriter, *http.Request))) {
	h("POST /api/v1/actors/{id}/meta", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Mod         string `json:"mod"`
			Key         string `json:"key"`
			Value       any    `json:"value"`
			Description string `json:"description"`
			Prompt      bool   `json:"prompt"`
		}
		if readJSON(r, &in) != nil || strings.TrimSpace(in.Key) == "" {
			fail(w, 400, "key is required")
			return
		}
		mod := modName(r, in.Mod)
		noteMod(mod)
		plugin := modFieldPlugin(mod)
		key := strings.Trim(modKeyRe.ReplaceAllString(strings.ToLower(in.Key), "_"), "_")
		full := plugin + "." + key
		id := r.PathValue("id")
		if _, ok := metaDefOf(full); !ok {
			typ := "text"
			switch in.Value.(type) {
			case float64:
				typ = "number"
			case bool:
				typ = "bool"
			}
			d := MetaDef{Plugin: plugin, Key: key, Type: typ, Description: in.Description, Source: mod}
			if typ == "number" {
				d.Min, d.Max = -1e9, 1e9
			}
			if err := metaDefine(d); err != nil {
				fail(w, 400, err.Error())
				return
			}
		}
		v, err := metaSet(id, full, in.Value, true)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		n := npcSnapshot(id)
		withNPC(n.Key, func(x *NPC) {
			if x.MetaBy == nil {
				x.MetaBy = map[string]string{}
			}
			if in.Value == nil {
				delete(x.MetaBy, full)
				delete(x.MetaBy, full+"#prompt")
				return
			}
			x.MetaBy[full] = mod + " · " + time.Now().Format("Jan 2 15:04")
			if in.Prompt {
				x.MetaBy[full+"#prompt"] = "1"
			} else {
				delete(x.MetaBy, full+"#prompt")
			}
		})
		ok(w, map[string]any{"field": full, "value": v, "source": mod})
	})
	h("GET /api/v1/actors/{id}/meta", func(w http.ResponseWriter, r *http.Request) {
		ok(w, metaOf(r.PathValue("id")))
	})
}

// modMetaNotes: fields mods asked to have in the person's own prompt.
func modMetaNotes(n NPC) []string {
	var out []string
	for k := range n.MetaBy {
		if !strings.HasSuffix(k, "#prompt") {
			continue
		}
		full := strings.TrimSuffix(k, "#prompt")
		val, ok := n.Meta[full]
		if !ok {
			continue
		}
		src := n.MetaBy[full]
		if i := strings.Index(src, " · "); i > 0 {
			src = src[:i]
		}
		key := full[strings.Index(full, ".")+1:]
		out = append(out, strings.ReplaceAll(key, "_", " ")+": "+strings.TrimSpace(strings.ReplaceAll(fmt.Sprint(val), "\n", " "))+" (from "+src+")")
	}
	return out
}
