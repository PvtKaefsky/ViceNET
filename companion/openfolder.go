package main

// (2.2.51) The dashboard's "open in File Explorer" buttons: the actions and triggers YAML folders, or one YAML file
// in them (selected). Only those folders: nothing else on the PC can be opened this way.

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

func openFolderPath(what, name string) (string, bool, error) {
	var dir string
	switch what {
	case "actions":
		dir = actionsDir()
	case "triggers":
		dir = triggersDir()
	case "saves":
		dir = chainDir()
	case "logs": // (2.5.14) the session logs (Documents\GTA VI Mods\ViceNet-logs)
		dir = docLogDir()
		if dir == "" {
			return "", false, errors.New("the session log folder couldn't be made")
		}
		if name = strings.TrimSpace(name); name != "" {
			if strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
				return "", false, errors.New("a file name only")
			}
			if p := filepath.Join(dir, name); fileExists(p) {
				return p, true, nil
			}
		}
		return dir, false, nil
	case "program": // (2.5.14) ViceNet's own folder: ViceNet.log (and vise.log two folders up, under VISE)
		dir = baseDir
		if name == "ViceNet.log" && fileExists(filepath.Join(dir, name)) {
			return filepath.Join(dir, name), true, nil
		}
		if name == "vise.log" {
			if p := filepath.Join(baseDir, "..", "..", "vise.log"); fileExists(p) {
				return filepath.Clean(p), true, nil
			}
		}
		return dir, false, nil
	default:
		return "", false, errors.New("unknown folder")
	}
	_ = os.MkdirAll(dir, 0o755)
	if name = strings.TrimSpace(name); name != "" {
		if strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
			return "", false, errors.New("a file name only")
		}
		if !strings.HasSuffix(strings.ToLower(name), ".yaml") {
			name += ".yaml"
		}
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err == nil {
			return p, true, nil
		}
	}
	return dir, false, nil
}

// docLogDir: the session log folder (the one in use, else where it would be).
func docLogDir() string {
	docMu.Lock()
	d := docDir
	docMu.Unlock()
	return d
}

// logFiles (2.5.14): the log files there are, newest first: this session's and earlier ones, ViceNet.log and vise.log.
func logFiles() []map[string]any {
	var out []map[string]any
	add := func(where, name, path, what string) {
		st, err := os.Stat(path)
		if err != nil || st.IsDir() {
			return
		}
		out = append(out, map[string]any{"where": where, "name": name, "path": path, "size": st.Size(), "modified": st.ModTime(), "what": what})
	}
	add("program", "ViceNet.log", filepath.Join(baseDir, "ViceNet.log"), "ViceNet.exe's own log (this run)")
	add("program", "vise.log", filepath.Clean(filepath.Join(baseDir, "..", "..", "vise.log")), "VISE's log: ViceNet.asi's lines (the game side)")
	if d := docLogDir(); d != "" {
		ents, _ := os.ReadDir(d)
		var names []string
		for _, e := range ents {
			n := e.Name()
			if !e.IsDir() && strings.HasPrefix(n, "session-") && (strings.HasSuffix(n, ".log") || strings.HasSuffix(n, ".jsonl") || strings.HasSuffix(n, ".json")) {
				names = append(names, n)
			}
		}
		sort.Sort(sort.Reverse(sort.StringSlice(names)))
		for _, n := range names {
			what := "session log: everything, readable"
			switch {
			case strings.HasSuffix(n, "-dialogue.log"):
				what = "who said what"
			case strings.HasSuffix(n, "-ai.jsonl"):
				what = "every AI call in full"
			case strings.HasSuffix(n, "-config.json"):
				what = "the settings at start (keys removed)"
			}
			add("logs", n, filepath.Join(d, n), what)
		}
	}
	return out
}

func apiOpenFolder(h func(string, func(http.ResponseWriter, *http.Request))) {
	h("GET /api/v1/logs", func(w http.ResponseWriter, r *http.Request) { // (2.5.14)
		ok(w, map[string]any{"folder": docLogDir(), "program_folder": baseDir, "session": docSession, "files": logFiles()})
	})
	// (2.5.14) one of those files, to read in the browser (the last 2 MB of a big one) or download (?download=1)
	h("GET /api/v1/logs/file", func(w http.ResponseWriter, r *http.Request) {
		where, name := r.URL.Query().Get("where"), r.URL.Query().Get("name")
		var path string
		for _, f := range logFiles() {
			if f["where"] == where && f["name"] == name {
				path, _ = f["path"].(string)
			}
		}
		if path == "" {
			fail(w, 404, "no such log file")
			return
		}
		f, err := os.Open(path)
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		defer f.Close()
		if r.URL.Query().Get("download") != "" {
			w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = io.Copy(w, f)
			return
		}
		if st, err := f.Stat(); err == nil && st.Size() > 2<<20 {
			_, _ = f.Seek(-2<<20, io.SeekEnd)
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.Copy(w, f)
	})
	h("POST /api/v1/open-folder", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ What, Name string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		p, file, err := openFolderPath(in.What, in.Name)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		if runtime.GOOS != "windows" {
			fail(w, 400, "File Explorer is only on Windows: the folder is "+p)
			return
		}
		args := []string{p}
		if file {
			args = []string{"/select," + p}
		}
		if err := exec.Command("explorer.exe", args...).Start(); err != nil {
			fail(w, 500, err.Error())
			return
		}
		ok(w, map[string]any{"opened": p})
	})
}
