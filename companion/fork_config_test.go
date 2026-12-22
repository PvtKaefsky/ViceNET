package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const engKey = "sk-real-1234567890"

func engConfig(t *testing.T) (string, []byte) {
	t.Helper()
	dir := t.TempDir()
	oldCfg, oldPath := cfg, cfgPath
	t.Cleanup(func() {
		cfgSaveMu.Lock()
		defer cfgSaveMu.Unlock()
		cfgMu.Lock()
		defer cfgMu.Unlock()
		cfg, cfgPath, cfgDamaged = oldCfg, oldPath, nil
	})
	loadConfig(dir)
	updateConfig(func(c *Config) {
		c.Language = "ru"
		c.WhisperPort = 9191
		for i := range c.Providers {
			if c.Providers[i].ID == "openrouter" {
				c.Providers[i].APIKey = engKey
			}
		}
	})
	return dir, engRead(t, dir, "config.json")
}

func engRead(t *testing.T, dir, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func engWrite(t *testing.T, dir, name string, b []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func engKept(t *testing.T, dir string, want ...[]byte) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "config.bad*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range want {
		found := false
		for _, f := range files {
			b, err := os.ReadFile(f)
			found = found || err == nil && bytes.Equal(b, w)
		}
		if !found {
			t.Errorf("no copy of the %d damaged bytes among %v", len(w), files)
		}
	}
	if len(files) != len(want) {
		t.Errorf("kept %v, want %d files", files, len(want))
	}
}

func engLoaded(t *testing.T, lang, key string) {
	t.Helper()
	p, _ := providerByID("openrouter")
	if got := C().Language; got != lang || p.APIKey != key {
		t.Errorf("language %q, key %q, want %q, %q", got, p.APIKey, lang, key)
	}
}

func Test_ENG_4_BOMKeepsSettings(t *testing.T) {
	dir, good := engConfig(t)
	engWrite(t, dir, "config.json", append([]byte("\xef\xbb\xbf"), good...))
	if err := os.Remove(filepath.Join(dir, "config.json.bak")); err != nil {
		t.Fatal(err)
	}
	loadConfig(dir)
	engLoaded(t, "ru", engKey)
	if got := engRead(t, dir, "config.json"); !bytes.Equal(got, good) {
		t.Error("settings differ from the file")
	}
	engKept(t, dir)
}

func Test_ENG_5_DamagedFileFallsBackToBackup(t *testing.T) {
	for name, damage := range map[string]func([]byte) []byte{
		"truncated":        func(b []byte) []byte { return b[:len(b)/2] },
		"zero bytes":       func(b []byte) []byte { return make([]byte, len(b)) },
		"null":             func([]byte) []byte { return []byte("null") },
		"list":             func([]byte) []byte { return []byte("[]") },
		"trailing garbage": func(b []byte) []byte { return append(bytes.Clone(b), "}}"...) },
	} {
		t.Run(name, func(t *testing.T) {
			dir, good := engConfig(t)
			bad := damage(good)
			engWrite(t, dir, "config.json", bad)
			loadConfig(dir)
			engLoaded(t, "ru", engKey)
			for _, f := range []string{"config.json", "config.json.bak"} {
				if !bytes.Contains(engRead(t, dir, f), []byte(engKey)) {
					t.Errorf("no key in %s", f)
				}
			}
			if !bytes.Equal(engRead(t, dir, "config.bad.json"), bad) {
				t.Error("config.bad.json is not the damaged file")
			}
			engKept(t, dir, bad)
		})
	}
}

func Test_ENG_5_MissingOrEmptyFileUsesBackup(t *testing.T) {
	for _, empty := range []bool{true, false} {
		dir, _ := engConfig(t)
		if empty {
			engWrite(t, dir, "config.json", nil)
		} else if err := os.Remove(filepath.Join(dir, "config.json")); err != nil {
			t.Fatal(err)
		}
		loadConfig(dir)
		engLoaded(t, "ru", engKey)
		engKept(t, dir)
	}
}

func Test_ENG_6_WrongTypeLosesOnlyItself(t *testing.T) {
	dir, good := engConfig(t)
	bad := bytes.Replace(good, []byte(`"whisper_port": 9191`), []byte(`"whisper_port": "9191"`), 1)
	if bytes.Equal(bad, good) {
		t.Fatal("whisper_port not found")
	}
	engWrite(t, dir, "config.json", bad)
	loadConfig(dir)
	engLoaded(t, "ru", engKey)
	want := bytes.Replace(good, []byte(`"whisper_port": 9191`), []byte(`"whisper_port": 8178`), 1)
	if !bytes.Equal(engRead(t, dir, "config.json"), want) {
		t.Error("another setting changed")
	}
	engKept(t, dir, bad, good)
}

func Test_ENG_6_NullMapsDoNotStopTheStart(t *testing.T) {
	dir, _ := engConfig(t)
	engWrite(t, dir, "config.json", []byte(`{"language":"ru","roles":null,"actions":null}`))
	loadConfig(dir)
	if c := C(); c.Language != "ru" || len(c.Roles) == 0 || len(c.Actions) == 0 {
		t.Errorf("language %q, %d roles, %d actions", c.Language, len(c.Roles), len(c.Actions))
	}
}

func Test_ENG_7_BothDamagedAreKept(t *testing.T) {
	dir, good := engConfig(t)
	bad, badBak := good[:len(good)/2], good[:len(good)/3]
	engWrite(t, dir, "config.json", bad)
	engWrite(t, dir, "config.json.bak", badBak)
	loadConfig(dir)
	engLoaded(t, defaultConfig().Language, "")
	engKept(t, dir, bad, badBak)

	again := []byte("{")
	engWrite(t, dir, "config.json", again)
	loadConfig(dir)
	engKept(t, dir, bad, badBak, again)
}

func Test_ENG_7_NothingIsOverwrittenWithoutACopy(t *testing.T) {
	dir, good := engConfig(t)
	bad := good[:len(good)/2]
	engWrite(t, dir, "config.json", bad)
	engWrite(t, dir, "config.json.bak", bad)
	if err := os.Symlink(filepath.Join(dir, "missing", "x"), filepath.Join(dir, "config.bad.json")); err != nil {
		t.Skip(err)
	}
	loadConfig(dir)
	for _, f := range []string{"config.json", "config.json.bak"} {
		if !bytes.Equal(engRead(t, dir, f), bad) {
			t.Errorf("%s was overwritten", f)
		}
	}
	saveConfig()
	engKept(t, dir, bad, bad)
	if json.Unmarshal(engRead(t, dir, "config.json"), &Config{}) != nil {
		t.Error("settings not saved once the copies exist")
	}
}

func Test_ENG_7_UnreadableFileIsMovedAside(t *testing.T) {
	dir, _ := engConfig(t)
	p := filepath.Join(dir, "config.json")
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(p, 0o700); err != nil {
		t.Fatal(err)
	}
	loadConfig(dir)
	engLoaded(t, "ru", engKey)
	if st, err := os.Stat(filepath.Join(dir, "config.bad.json")); err != nil || !st.IsDir() {
		t.Errorf("not moved aside: %v", err)
	}
	if !bytes.Contains(engRead(t, dir, "config.json"), []byte(engKey)) {
		t.Error("settings not saved")
	}
}

func Test_ENG_8_ParallelSavesLeaveBothFilesWhole(t *testing.T) {
	dir, _ := engConfig(t)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 10 {
				cfgMu.Lock()
				cfg.GeminiTTSStyle = strings.Repeat("x", i*4096)
				cfgMu.Unlock()
				saveConfig()
			}
		}()
	}
	wg.Wait()
	want, err := json.MarshalIndent(C(), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"config.json", "config.json.bak"} {
		if !bytes.Equal(engRead(t, dir, f), want) {
			t.Errorf("%s is not the last save", f)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json.tmp")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("config.json.tmp left behind: %v", err)
	}
}

func Test_ENG_5_RefusedRenameUpdatesTheBackup(t *testing.T) {
	dir, _ := engConfig(t)
	p := filepath.Join(dir, "config.json")
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(p, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	updateConfig(func(c *Config) { c.Language = "fr" })
	var saved Config
	if err := json.Unmarshal(engRead(t, dir, "config.json.bak"), &saved); err != nil || saved.Language != "fr" {
		t.Errorf("config.json.bak: language %q, %v", saved.Language, err)
	}
}

func Test_SPCH_16_StoredVolumeOfZeroIsKept(t *testing.T) {
	dir, good := engConfig(t)
	for _, tc := range []struct {
		name, value string
		want        float64
	}{
		{"muted", "0", 0},
		{"set", "0.7", 0.7},
		{"below zero", "-1", 1.3},
		{"wrong type", `"loud"`, 1.3},
		{"missing", "", 1.3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var m map[string]json.RawMessage
			if err := json.Unmarshal(good, &m); err != nil {
				t.Fatal(err)
			}
			delete(m, "volume")
			if tc.value != "" {
				m["volume"] = json.RawMessage(tc.value)
			}
			b, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			engWrite(t, dir, "config.json", b)
			loadConfig(dir)
			if got := C().Volume; got != tc.want {
				t.Errorf("volume %v, want %v", got, tc.want)
			}
		})
	}
}
