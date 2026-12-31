package main

// (2.5.5) The dashboard's System Prefixes API (Prompts → System Prefixes). Dashboard-only (/api/fw): mods get no
// write access to the player's instructions.

import (
	"net/http"
	"strings"
)

func webSystemPrefixes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/fw/prefixes", func(w http.ResponseWriter, r *http.Request) {
		c := storedConfig()
		prefMu.RLock()
		ro := prefReadOnly
		prefMu.RUnlock()
		writeJSON(w, map[string]any{"enabled": c.SystemPrefixesEnabled, "strict_vocabulary": c.StrictVocabularyEnabled, "max_tokens": c.SystemPrefixMaxTokens,
			"prefixes": listSystemPrefixes(), "revision": prefRev.Load(), "tasks": prefixTasks, "groups": prefixGroups, "read_only": ro,
			"templates": prefixTemplateNames()})
	})
	mux.HandleFunc("POST /api/fw/prefixes", func(w http.ResponseWriter, r *http.Request) {
		var p SystemPrefix
		if readJSON(r, &p) != nil {
			fail(w, 400, "bad request")
			return
		}
		out, err := createSystemPrefix(p)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		writeJSON(w, out)
	})
	mux.HandleFunc("PUT /api/fw/prefixes/{id}", func(w http.ResponseWriter, r *http.Request) {
		var p SystemPrefix
		if readJSON(r, &p) != nil {
			fail(w, 400, "bad request")
			return
		}
		id := r.PathValue("id")
		if !prefixIDRe.MatchString(id) {
			fail(w, 400, "bad id")
			return
		}
		out, err := updateSystemPrefix(id, p)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		writeJSON(w, out)
	})
	mux.HandleFunc("DELETE /api/fw/prefixes/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !prefixIDRe.MatchString(id) {
			fail(w, 400, "bad id")
			return
		}
		if err := deleteSystemPrefix(id); err != nil {
			fail(w, 400, err.Error())
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/fw/prefixes/reorder", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			IDs []string `json:"ids"`
		}
		if readJSON(r, &in) != nil {
			fail(w, 400, "bad request")
			return
		}
		if err := reorderSystemPrefixes(in.IDs); err != nil {
			fail(w, 400, err.Error())
			return
		}
		writeJSON(w, map[string]any{"prefixes": listSystemPrefixes()})
	})
	mux.HandleFunc("POST /api/fw/prefixes/preview", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Task string `json:"task"`
			NPC  string `json:"npc"`
			Role string `json:"role"`
		}
		if readJSON(r, &in) != nil {
			fail(w, 400, "bad request")
			return
		}
		if in.Task == "" {
			in.Task = "npc_dialogue"
		}
		if !containsStr(prefixTasks, in.Task) {
			fail(w, 400, "unknown task")
			return
		}
		writeJSON(w, previewSystemPrefixes(in.Task, in.NPC, in.Role))
	})
	mux.HandleFunc("GET /api/fw/prefixes/export", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="system_prefixes_export.json"`)
		writeJSON(w, exportSystemPrefixes())
	})
	mux.HandleFunc("POST /api/fw/prefixes/import", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Mode string       `json:"mode"`
			Data prefixExport `json:"data"`
		}
		if readJSON(r, &in) != nil {
			fail(w, 400, "bad request")
			return
		}
		n, err := importSystemPrefixes(in.Data, strings.ToLower(in.Mode))
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		writeJSON(w, map[string]any{"imported": n, "prefixes": listSystemPrefixes()})
	})
	mux.HandleFunc("POST /api/fw/prefixes/reload", func(w http.ResponseWriter, r *http.Request) {
		loadSystemPrefixes()
		writeJSON(w, map[string]any{"prefixes": listSystemPrefixes()})
	})
}

// prefixTemplateNames: the .prompt files under prompts/prefixes (never activated by being there).
func prefixTemplateNames() []string {
	var out []string
	for _, p := range promptList() {
		if strings.HasPrefix(p.Name, "prefixes/") {
			out = append(out, strings.TrimPrefix(p.Name, "prefixes/"))
		}
	}
	return out
}
