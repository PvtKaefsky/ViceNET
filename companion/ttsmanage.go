package main

// ttsmanage.go (2.1.68): managing the local voice engines' installs from the dashboard: uninstall, reinstall,
// update the packages, add or remove Qwen3-TTS streaming, and download or delete each downloaded model
// (Qwen3-TTS's light 0.6B and full 1.7B).

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// pinnedPkgs: tokenizers 1.0 removed Tokenizer.get_vocab_size, which Pocket-TTS 4.0.1 calls when it loads
// ("'tokenizers.Tokenizer' object has no attribute 'get_vocab_size'"). Held below 1.0 in every install and update.
var pinnedPkgs = []string{"tokenizers<1"}

func dirSize(p string) int64 {
	var n int64
	_ = filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if i, e := d.Info(); e == nil {
				n += i.Size()
			}
		}
		return nil
	})
	return n
}

// hfModels: the models in an engine's own Hugging Face folder, with their sizes.
func hfModels(dir string) []map[string]any {
	hub := filepath.Join(dir, "hf", "hub")
	ents, _ := os.ReadDir(hub)
	var out []map[string]any
	for _, e := range ents {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "models--") {
			continue
		}
		id := strings.Replace(strings.TrimPrefix(e.Name(), "models--"), "--", "/", 1)
		out = append(out, map[string]any{"id": id, "bytes": dirSize(filepath.Join(hub, e.Name()))})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["id"].(string) < out[j]["id"].(string) })
	return out
}

func hfModelDir(dir, id string) string {
	return filepath.Join(dir, "hf", "hub", "models--"+strings.ReplaceAll(id, "/", "--"))
}

var (
	mgMu    sync.Mutex
	mgSizes = map[string]map[string]any{}
	mgAt    = map[string]time.Time{}
	mgJob   = map[string]string{} // engine -> what it's doing ("" when idle)
	mgMsg   = map[string]string{}
	mgErr   = map[string]string{}
)

// manageStatus: sizes are measured at most every 20 s (several GB of files).
func manageStatus(engine string) map[string]any {
	dir := qwenDir()
	if engine == "pocket" {
		dir = pocketDir()
	}
	mgMu.Lock()
	sz, at := mgSizes[engine], mgAt[engine]
	job, msg, er := mgJob[engine], mgMsg[engine], mgErr[engine]
	mgMu.Unlock()
	if sz == nil || time.Since(at) > 20*time.Second {
		sz = map[string]any{"total": dirSize(dir), "packages": dirSize(filepath.Join(dir, "venv")),
			"models": hfModels(dir), "cache": dirSize(filepath.Join(dir, "uv-cache"))}
		mgMu.Lock()
		mgSizes[engine], mgAt[engine] = sz, time.Now()
		mgMu.Unlock()
	}
	out := map[string]any{"dir": dir, "job": job, "msg": msg, "error": er, "sizes": sz, "exists": fileExists(dir)}
	if engine == "qwen" {
		out["stream_ok"] = fileExists(filepath.Join(dir, "stream.ok"))
		out["stream_failed"] = fileExists(filepath.Join(dir, "stream.failed"))
		out["model"] = qwenModelID()
		out["variants"] = []map[string]any{
			{"key": "0.6B", "label": "Light (0.6B)", "id": "Qwen/Qwen3-TTS-12Hz-0.6B-Base", "downloaded": fileExists(hfModelDir(dir, "Qwen/Qwen3-TTS-12Hz-0.6B-Base"))},
			{"key": "1.7B", "label": "Full (1.7B)", "id": "Qwen/Qwen3-TTS-12Hz-1.7B-Base", "downloaded": fileExists(hfModelDir(dir, "Qwen/Qwen3-TTS-12Hz-1.7B-Base"))},
		}
	} else {
		out["removed"] = fileExists(pocketRemovedMark())
	}
	return out
}

func pocketRemovedMark() string { return filepath.Join(baseDir, "pockettts-uninstalled.txt") }

// mgRun: one job per engine at a time, in the background, with the engine's server stopped and held off.
func mgRun(engine, what string, f func() (string, error)) error {
	if !runtimeIsWindows {
		return errors.New("this is for Windows")
	}
	mgMu.Lock()
	if mgJob[engine] != "" {
		mgMu.Unlock()
		return errors.New("busy: " + mgJob[engine])
	}
	mgJob[engine], mgMsg[engine], mgErr[engine] = what, "", ""
	mgMu.Unlock()
	hold := func(on bool) {
		if engine == "qwen" {
			qwMu.Lock()
			qwInstalling = on
			if !on {
				qwFails, qwErr = 0, ""
			}
			qwMu.Unlock()
			if on {
				stopQwen()
			}
		} else {
			ptMu.Lock()
			ptInstalling = on
			if !on {
				ptFails = 0
			}
			ptMu.Unlock()
			if on {
				stopPocket()
			}
		}
	}
	hold(true)
	go func() {
		time.Sleep(1500 * time.Millisecond) // the server's files are let go before anything is deleted
		msg, err := f()
		hold(false)
		mgMu.Lock()
		mgJob[engine], mgMsg[engine] = "", msg
		if err != nil {
			mgErr[engine] = err.Error()
		}
		delete(mgAt, engine)
		mgMu.Unlock()
		if err != nil {
			logf("%s: %s: %v", engine, what, err)
		} else {
			logf("%s: %s", engine, msg)
		}
		qwenSetProgress("", 0, 0)
		pocketSetProgress("", 0, 0)
	}()
	return nil
}

// removeAll: deleted, retried for a few seconds (Windows keeps files locked a moment after a process ends).
func removeAll(p string) error {
	var err error
	for i := 0; i < 6; i++ {
		if err = os.RemoveAll(p); err == nil {
			return nil
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf("couldn't delete %s (still in use?): %v", p, err)
}

// clearExcept: everything in dir deleted but the named entries.
func clearExcept(dir string, keep ...string) error {
	ents, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	k := map[string]bool{}
	for _, n := range keep {
		k[n] = true
	}
	for _, e := range ents {
		if !k[e.Name()] {
			if err := removeAll(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

func uvPip(engine string, args ...string) (string, error) {
	dir, uv, py := qwenDir(), qwenUV(), qwenPython()
	if engine == "pocket" {
		dir, uv, py = pocketDir(), pocketUV(), pocketPython()
	}
	if !fileExists(uv) || !fileExists(py) {
		return "", errors.New("not installed")
	}
	cmd := exec.Command(uv, append([]string{"pip"}, append(args[:1:1], append([]string{"--python", py}, args[1:]...)...)...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "UV_PYTHON_INSTALL_DIR="+filepath.Join(dir, "python"), "UV_CACHE_DIR="+filepath.Join(dir, "uv-cache"), "UV_LINK_MODE=copy")
	if engine == "pocket" {
		cmd.Env = append(cmd.Env, pocketEnv(dir)...)
	}
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if lf, e := os.OpenFile(filepath.Join(dir, "install.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); e == nil {
		fmt.Fprintf(lf, "\n> uv pip %s\n%s\n", strings.Join(args, " "), out)
		lf.Close()
	}
	if err != nil {
		return string(out), fmt.Errorf("%v: %s", err, truncate(lastLines(string(out), 4), 500))
	}
	return string(out), nil
}

func manageAction(engine, action, model string, keepModels bool) error {
	switch engine + "/" + action {
	case "qwen/uninstall":
		return mgRun("qwen", "Uninstalling Qwen3-TTS", func() (string, error) {
			if keepModels {
				if err := clearExcept(qwenDir(), "hf"); err != nil {
					return "", err
				}
				return "Qwen3-TTS uninstalled (the downloaded models were kept)", nil
			}
			if err := removeAll(qwenDir()); err != nil {
				return "", err
			}
			return "Qwen3-TTS uninstalled", nil
		})
	case "qwen/reinstall":
		// a clean reinstall: the packages go; uv, its Python, the download cache and the models stay (no re-download)
		if err := mgRun("qwen", "Removing the old Qwen3-TTS packages", func() (string, error) {
			for _, n := range []string{"venv", "installed.ok", "stream.ok", "stream.failed"} {
				if err := removeAll(filepath.Join(qwenDir(), n)); err != nil {
					return "", err
				}
			}
			qwStreamTried = false
			return "Old packages removed; installing again", nil
		}); err != nil {
			return err
		}
		go func() {
			for mgBusy("qwen") {
				time.Sleep(time.Second)
			}
			if mgError("qwen") == "" {
				_ = installQwen()
			}
		}()
		return nil
	case "qwen/update":
		return mgRun("qwen", "Updating the Qwen3-TTS packages", func() (string, error) {
			qwenSetProgress("Updating the Qwen3-TTS packages", 0, 0)
			pk := []string{"install", "--upgrade", "qwen-tts", "soundfile", "numpy", "transformers==4.57.3", "huggingface-hub<1", "tokenizers<1"}
			if fileExists(filepath.Join(qwenDir(), "stream.ok")) {
				pk = append(pk, "faster-qwen3-tts==0.3.2") // (2.1.69) later releases break qwen-tts (qwenStreamPkgs)
			}
			if _, err := uvPip("qwen", pk...); err != nil {
				return "", err
			}
			return "Qwen3-TTS packages updated", nil
		})
	case "qwen/stream_add":
		_ = os.Remove(filepath.Join(qwenDir(), "stream.failed"))
		qwStreamTried = false
		updateConfig(func(c *Config) { c.Qwen3TTSStream = true })
		if qwenInstalled() {
			qwenAddStreaming()
		}
		return nil
	case "qwen/stream_remove":
		updateConfig(func(c *Config) { c.Qwen3TTSStream = false }) // or it'd be added again
		return mgRun("qwen", "Removing streaming", func() (string, error) {
			if _, err := uvPip("qwen", "uninstall", "faster-qwen3-tts"); err != nil {
				return "", err
			}
			_ = os.Remove(filepath.Join(qwenDir(), "stream.ok"))
			return "Streaming removed (lines are made whole)", nil
		})
	case "qwen/model_download":
		id := qwenVariantID(model)
		if id == "" {
			return errors.New("unknown model")
		}
		return mgRun("qwen", "Downloading "+id, func() (string, error) {
			qwenSetProgress("Downloading "+id+" (a few GB)", 0, 0)
			cmd := exec.Command(qwenPython(), "-c", "import sys;from huggingface_hub import snapshot_download;snapshot_download(sys.argv[1]);print('ok')", id)
			cmd.Dir = qwenDir()
			cmd.Env = append(os.Environ(), "HF_HOME="+filepath.Join(qwenDir(), "hf"), "PYTHONIOENCODING=utf-8")
			hideWindow(cmd)
			out, err := cmd.CombinedOutput()
			if err != nil {
				return "", fmt.Errorf("%v: %s", err, truncate(lastLines(string(out), 4), 400))
			}
			return id + " downloaded", nil
		})
	case "qwen/model_delete":
		id := qwenVariantID(model)
		if id == "" {
			return errors.New("unknown model")
		}
		return mgRun("qwen", "Deleting "+id, func() (string, error) {
			if err := removeAll(hfModelDir(qwenDir(), id)); err != nil {
				return "", err
			}
			if id == qwenModelID() {
				return id + " deleted (it's the model in use: it downloads again when Qwen3-TTS next starts)", nil
			}
			return id + " deleted", nil
		})
	case "pocket/uninstall":
		return mgRun("pocket", "Uninstalling Pocket-TTS", func() (string, error) {
			var err error
			if keepModels {
				err = clearExcept(pocketDir(), "hf")
			} else {
				err = removeAll(pocketDir())
			}
			if err != nil {
				return "", err
			}
			_ = os.WriteFile(pocketRemovedMark(), []byte("Pocket-TTS was uninstalled from the dashboard; it isn't set up again by itself until you press Set up.\n"), 0o644)
			ptMu.Lock()
			ptErr = ""
			ptMu.Unlock()
			return "Pocket-TTS uninstalled", nil
		})
	case "pocket/reinstall":
		if err := mgRun("pocket", "Removing the old Pocket-TTS packages", func() (string, error) {
			for _, n := range []string{"venv", "installed.ok", "soundfile.ok"} {
				if err := removeAll(filepath.Join(pocketDir(), n)); err != nil {
					return "", err
				}
			}
			return "Old packages removed; setting up again", nil
		}); err != nil {
			return err
		}
		go func() {
			for mgBusy("pocket") {
				time.Sleep(time.Second)
			}
			if mgError("pocket") == "" {
				_ = installPocket()
			}
		}()
		return nil
	case "pocket/update":
		return mgRun("pocket", "Updating the Pocket-TTS packages", func() (string, error) {
			pocketSetProgress("Updating the Pocket-TTS packages", 0, 0)
			if _, err := uvPip("pocket", append([]string{"install", "--upgrade", "--torch-backend", "cpu", "pocket-tts", "numpy", "soundfile"}, pinnedPkgs...)...); err != nil {
				return "", err
			}
			return "Pocket-TTS packages updated", nil
		})
	case "pocket/models_delete":
		return mgRun("pocket", "Deleting Pocket-TTS's downloaded models", func() (string, error) {
			if err := removeAll(filepath.Join(pocketDir(), "hf")); err != nil {
				return "", err
			}
			return "Pocket-TTS's models deleted (they download again when it next starts)", nil
		})
	}
	return errors.New("unknown action")
}

func qwenVariantID(m string) string {
	switch {
	case strings.Contains(m, "1.7"):
		return "Qwen/Qwen3-TTS-12Hz-1.7B-Base"
	case strings.Contains(m, "0.6"):
		return "Qwen/Qwen3-TTS-12Hz-0.6B-Base"
	}
	return ""
}

func mgBusy(e string) bool    { mgMu.Lock(); defer mgMu.Unlock(); return mgJob[e] != "" }
func mgError(e string) string { mgMu.Lock(); defer mgMu.Unlock(); return mgErr[e] }

func registerTTSManage(mux *http.ServeMux) {
	registerLipsync(mux) // (2.1.71)
	webOutfits(mux)      // (2.1.74)
	mux.HandleFunc("GET /api/fw/ttsmanage/{engine}", func(w http.ResponseWriter, r *http.Request) {
		e := r.PathValue("engine")
		if e != "qwen" && e != "pocket" {
			fail(w, 404, "unknown engine")
			return
		}
		ok(w, manageStatus(e))
	})
	mux.HandleFunc("POST /api/fw/ttsmanage/{engine}", func(w http.ResponseWriter, r *http.Request) {
		e := r.PathValue("engine")
		var in struct {
			Action, Model string
			KeepModels    bool `json:"keep_models"`
		}
		if (e != "qwen" && e != "pocket") || readJSON(r, &in) != nil {
			fail(w, 400, "bad request")
			return
		}
		if err := manageAction(e, in.Action, in.Model, in.KeepModels); err != nil {
			fail(w, 409, err.Error())
			return
		}
		ok(w, manageStatus(e))
	})
}
