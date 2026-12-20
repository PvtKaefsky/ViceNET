package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

type choice struct {
	key  string
	opts []string
	ok   func(string) bool
	def  any
}

// configChoices returns the select settings of the dashboard's Settings page that a save in another language can change.
func configChoices() []choice {
	tonesList := make([]string, 0, len(tones))
	for k := range tones {
		tonesList = append(tonesList, k)
	}
	sort.Strings(tonesList)
	strictness := []string{"chatty", "balanced", "strict"}
	return []choice{
		{"default_tone", tonesList, func(v string) bool { return normTone(v) != "" }, "neutral"},
		{"speaker_strictness", strictness, func(v string) bool { return slices.Contains(strictness, v) }, "balanced"},
	}
}

// pluginChoices returns the select settings of plugin p.
func pluginChoices(p *Plugin) []choice {
	var out []choice
	for _, s := range p.Settings {
		if s.Type == "select" {
			opts := s.Options
			out = append(out, choice{s.Key, opts, func(v string) bool { return slices.Contains(opts, v) }, s.Default})
		}
	}
	return out
}

func choiceNorm(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// choiceFix returns the option v stands for: v itself where it is one, otherwise the one option whose translation
// in the reviewed dictionary or in any language cache in i18n\ equals v, ignoring case and spaces. It reports false
// where v is no option and translates no option, or more than one.
func choiceFix(ch choice, v string) (string, bool) {
	if ch.ok(v) {
		return v, true
	}
	want := choiceNorm(v)
	found := map[string]bool{}
	for _, o := range ch.opts {
		if t, ok := forkRu[o]; ok && choiceNorm(t) == want {
			found[o] = true
		}
	}
	files, _ := filepath.Glob(filepath.Join(baseDir, "i18n", "*.json"))
	i18nMu.Lock()
	for _, f := range files {
		i18nLoadLocked(strings.TrimSuffix(filepath.Base(f), ".json"))
	}
	for _, d := range i18nDict {
		for _, o := range ch.opts {
			if t, ok := d[o]; ok && choiceNorm(t) == want {
				found[o] = true
			}
		}
	}
	i18nMu.Unlock()
	if len(found) != 1 {
		return "", false
	}
	for o := range found {
		return o, true
	}
	return "", false
}

// repairChoices puts each stored select setting of c that is a translation of exactly one option back to that
// option, and each that matches no option back to its default, with a ViceNet.log line. Empty values stay.
func repairChoices(c *Config) {
	fix := func(ch choice, v string, put func(any)) {
		if v == "" {
			return
		}
		if o, ok := choiceFix(ch, v); !ok {
			logf("settings: %s %q matches no option: back to %v", ch.key, v, ch.def)
			put(ch.def)
		} else if o != v {
			logf("settings: %s %q put back to %q", ch.key, v, o)
			put(o)
		}
	}
	cs := configChoices()
	fix(cs[0], c.DefaultTone, func(x any) { c.DefaultTone = x.(string) })
	fix(cs[1], c.SpeakerStrictness, func(x any) { c.SpeakerStrictness = x.(string) })
	for _, p := range plugins {
		st := c.Plugins[p.ID].Settings
		for _, ch := range pluginChoices(p) {
			if v, ok := st[ch.key].(string); ok {
				fix(ch, v, func(x any) { st[ch.key] = x })
			}
		}
	}
}

// fixSaved puts each select value in in, a save's JSON object, back to its option, and returns an error naming the
// first setting whose value matches no option. Keys match in any case, as JSON decoding into a struct matches them.
func fixSaved(chs []choice, in map[string]json.RawMessage) error {
	for k, raw := range in {
		for _, ch := range chs {
			var v string
			if !strings.EqualFold(k, ch.key) || json.Unmarshal(raw, &v) != nil || v == "" {
				continue
			}
			o, ok := choiceFix(ch, v)
			if !ok {
				return fmt.Errorf("%s: %q is not one of its options", ch.key, v)
			}
			in[k], _ = json.Marshal(o)
		}
	}
	return nil
}

// forkChoices repairs the select values of POST /api/settings and POST /api/fw/plugins/{id} before next stores them,
// and answers HTTP 400 naming the setting where one matches no option.
func forkChoices(next http.Handler) http.Handler {
	m := http.NewServeMux()
	m.Handle("/", next)
	m.HandleFunc("POST /api/settings", func(w http.ResponseWriter, r *http.Request) {
		choiceBody(w, r, next, func(in map[string]json.RawMessage) error { return fixSaved(configChoices(), in) })
	})
	m.HandleFunc("POST /api/fw/plugins/{id}", func(w http.ResponseWriter, r *http.Request) {
		p := pluginByID(r.PathValue("id"))
		choiceBody(w, r, next, func(in map[string]json.RawMessage) error {
			for k, raw := range in {
				var s map[string]json.RawMessage
				if p == nil || !strings.EqualFold(k, "settings") || json.Unmarshal(raw, &s) != nil {
					continue
				}
				if err := fixSaved(pluginChoices(p), s); err != nil {
					return err
				}
				in[k], _ = json.Marshal(s)
			}
			return nil
		})
	})
	return m
}

// choiceBody reads the first JSON value of r's body, as the handlers do, applies fix to it where it is an object, and
// passes the result to next without what follows it. A body whose first value is no JSON object passes unchanged.
func choiceBody(w http.ResponseWriter, r *http.Request, next http.Handler, fix func(map[string]json.RawMessage) error) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
	if err != nil {
		fail(w, 400, "bad request")
		return
	}
	var in map[string]json.RawMessage
	if json.NewDecoder(bytes.NewReader(b)).Decode(&in) == nil {
		if err := fix(in); err != nil {
			fail(w, 400, err.Error())
			return
		}
		b, _ = json.Marshal(in)
	}
	r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(b)), int64(len(b))
	r.Header.Del("Content-Length")
	next.ServeHTTP(w, r)
}
