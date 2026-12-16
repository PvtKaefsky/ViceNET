package main

import (
	"net/http"
	"sort"
	"strings"
)

// (2.1.28) One page per mod on the Plugin Hub: everything it added to ViceNet through the API (actions with their
// YAML and when they're offered, triggers with their YAML and how often they fired, template decorators, event
// types with their fields, the fields it keeps on people), with ways to try each one (run an action on someone,
// fire a test event for a trigger).

func apiModDetail(key string) map[string]any {
	key = strings.ToLower(key)
	var view *apiModView
	for _, v := range apiModsList() {
		if v.Key == key {
			v := v
			view = &v
			break
		}
	}
	if view == nil {
		return nil
	}
	is := func(src string) bool {
		return strings.EqualFold(modOfSource(src), view.Name) || strings.EqualFold(modOfSource(src), key)
	}
	var acts []map[string]any
	regMu.RLock()
	var aDefs []*ActionDef
	for _, a := range registry {
		if is(a.Source) {
			aDefs = append(aDefs, a)
		}
	}
	regMu.RUnlock()
	for _, a := range aDefs {
		acts = append(acts, map[string]any{"name": a.Name, "category": a.Category, "description": a.Description, "params": a.Params, "effect": a.Effect,
			"when": a.When, "enabled": actionEnabled(a.Name), "yaml": yamlEncode(a.File), "source": a.Source})
	}
	var trigs []map[string]any
	trigMu.Lock()
	for _, t := range triggers {
		if is(t.Source) {
			ev := ""
			if m, ok := t.RawCriteria.(map[string]any); ok {
				ev, _ = m["eventType"].(string)
			}
			trigs = append(trigs, map[string]any{"name": t.Name, "description": t.Description, "enabled": t.Enabled, "audience": t.Audience,
				"response": t.Response, "fired": t.Fired, "last_fired": t.LastFired, "last_error": t.LastError, "event_type": ev, "yaml": yamlEncode(t)})
		}
	}
	trigMu.Unlock()
	var decos []map[string]any
	decoMu.RLock()
	for _, d := range decorators {
		if is(d.Source) {
			decos = append(decos, map[string]any{"name": d.Name, "description": d.Description, "args": d.Args, "returns": d.Returns, "example": d.Example})
		}
	}
	decoMu.RUnlock()
	var schs []map[string]any
	schemaMu.RLock()
	for _, s := range schemas {
		if is(s.Source) {
			schs = append(schs, map[string]any{"type": s.Type, "name": s.DisplayName, "description": s.Description, "fields": s.Fields, "ephemeral": s.IsEphemeral})
		}
	}
	schemaMu.RUnlock()
	var fields []MetaDef
	metaMu.Lock()
	for _, d := range metaDefs {
		if strings.EqualFold(d.Source, view.Name) || d.Plugin == modFieldPlugin(view.Name) {
			fields = append(fields, d)
		}
	}
	metaMu.Unlock()
	sort.Slice(acts, func(i, j int) bool { return acts[i]["name"].(string) < acts[j]["name"].(string) })
	sort.Slice(trigs, func(i, j int) bool { return trigs[i]["name"].(string) < trigs[j]["name"].(string) })
	return map[string]any{"mod": view, "actions": acts, "triggers": trigs, "decorators": decos, "schemas": schs, "fields": fields}
}

func webAPIModPage(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/fw/apimods/{key}", func(w http.ResponseWriter, r *http.Request) {
		d := apiModDetail(r.PathValue("key"))
		if d == nil {
			fail(w, 404, "no such mod")
			return
		}
		ok(w, d)
	})
}
