package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// leadTrace is one invented name that a story lead's data was saved under. first is its first name, "" where that is not
// to be replaced on its own.
type leadTrace struct {
	key, name, old, first   string
	lines, own, others, etc int
}

const beforeLeadNames = ".before-lead-names"

// full returns s with the lead's name in place of the invented one and, where that was there, of its first name.
func (t *leadTrace) full(s string) string {
	if out := replaceWord(s, t.old, t.name); out != s {
		return t.bare(out)
	}
	return s
}

// bare returns s with the lead's first name in place of the invented one.
func (t *leadTrace) bare(s string) string {
	if t.first == "" {
		return s
	}
	to, _, _ := strings.Cut(t.name, " ")
	return replaceWord(s, t.first, to)
}

// repairLeadTraces gives what was saved under a story lead's invented name the lead's name again. It runs once the
// people and the memories of the save chain are loaded, and does nothing where no such name is left. The memories tell
// which name was invented, so they change only after the other files are written. Nothing changes unless a copy of each
// file from before is kept.
func repairLeadTraces() {
	traces := leadTraces()
	if len(traces) == 0 {
		return
	}
	copies, err := keepBeforeLeadNames()
	if err == nil {
		err = retracePeople(traces)
	}
	if err == nil {
		err = retraceHearts(traces)
	}
	if err != nil {
		logf("story leads: an invented name stays in the save and is tried again at the next load: %v", err)
		return
	}
	retraceMemories(traces)
	for _, t := range traces {
		logf("%s: what was saved as %s has the right name again (%d history lines and %d memories of their own, %d memories of others, %d other places). The files from before the first repair are kept as %s",
			t.name, t.old, t.lines, t.own, t.others, t.etc, strings.Join(copies, ", "))
	}
}

// keepBeforeLeadNames copies the files of the save chain that name people, each beside itself, and returns the names of
// the copies. A copy that exists stays as it is. Where one cannot be made, those just made are removed.
func keepBeforeLeadNames() ([]string, error) {
	var copies, made []string
	for _, path := range []string{npcStorePath(), hrtFile(), memFile()} {
		to := path + beforeLeadNames
		_, err := os.Lstat(to)
		if errors.Is(err, fs.ErrNotExist) {
			var b []byte
			if b, err = storeRead(path); errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err == nil {
				storeMu.Lock()
				err = storePut(to, b)
				storeMu.Unlock()
				made = append(made, to)
			}
		}
		if err != nil {
			for _, f := range made {
				_ = os.Remove(f)
			}
			return nil, err
		}
		copies = append(copies, filepath.Base(to))
	}
	return copies, nil
}

// leadTraces finds the invented names that nobody else has.
func leadTraces() []*leadTrace {
	player := playerName()
	npcMu.Lock()
	defer npcMu.Unlock()
	memMu.Lock()
	defer memMu.Unlock()
	var out []*leadTrace
	for _, n := range npcs {
		name := leadNameOf(n)
		if name == "" {
			continue
		}
		var taken map[string]bool
		seen := map[string]bool{}
		for _, m := range memories[n.Key] {
			if m == nil || seen[m.ActorName] {
				continue
			}
			seen[m.ActorName] = true
			if !inventedFor(name, m.ActorName) {
				continue
			}
			if taken == nil {
				taken = namesBeside(n, player)
			}
			if taken[m.ActorName] {
				continue
			}
			t := &leadTrace{key: n.Key, name: name, old: m.ActorName}
			if first, _, _ := strings.Cut(m.ActorName, " "); !taken[first] && !saysWord(n, strings.ToLower(first)) {
				t.first = first
			}
			out = append(out, t)
		}
	}
	return out
}

// inventedFor reports whether saved is a full name in Latin letters that has no word in common with a lead's name.
func inventedFor(name, saved string) bool {
	words := strings.Fields(saved)
	return len(words) > 1 && !strings.ContainsFunc(saved, func(r rune) bool { return unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) }) &&
		!slices.ContainsFunc(strings.Fields(name), func(w string) bool { return slices.Contains(words, w) })
}

// namesBeside returns the full and first names of the player and of everyone but n. The caller holds npcMu and memMu.
func namesBeside(n *NPC, player string) map[string]bool {
	out := map[string]bool{}
	add := func(names ...string) {
		for _, s := range names {
			first, _, _ := strings.Cut(s, " ")
			out[s], out[first] = true, true
		}
	}
	add(player)
	for _, o := range npcs {
		if o == n {
			continue
		}
		add(o.Name, o.fullName(), o.PrevName, o.GameName, o.Nickname)
		if o.Bio != nil {
			add(o.Bio.FullName)
		}
	}
	for key, l := range memories {
		for _, m := range l {
			if key != n.Key && m != nil {
				add(m.ActorName)
			}
		}
	}
	return out
}

// ownTexts returns what n said, remembers, thought and wrote. The slices are copied first, because copies of the person
// share them.
func ownTexts(n *NPC) []*string {
	n.History, n.Memories = slices.Clone(n.History), slices.Clone(n.Memories)
	n.Thoughts, n.Diary, n.Together = slices.Clone(n.Thoughts), slices.Clone(n.Diary), slices.Clone(n.Together)
	var out []*string
	for i := range n.History {
		out = append(out, &n.History[i].Text)
	}
	for i := range n.Memories {
		out = append(out, &n.Memories[i])
	}
	for i := range n.Thoughts {
		out = append(out, &n.Thoughts[i].Text, &n.Thoughts[i].Said)
	}
	for i := range n.Diary {
		out = append(out, &n.Diary[i].Text)
	}
	for i := range n.Together {
		out = append(out, &n.Together[i].Text)
	}
	return out
}

// saysWord reports whether w stands in n's own texts or memories. The caller holds npcMu and memMu.
func saysWord(n *NPC, w string) bool {
	return slices.ContainsFunc(ownTexts(n), func(s *string) bool { return replaceWord(*s, w, "") != *s }) ||
		slices.ContainsFunc(memories[n.Key], func(m *Memory) bool { return m != nil && replaceWord(m.Content, w, "") != m.Content })
}

func retracePeople(traces []*leadTrace) error {
	npcMu.Lock()
	for _, t := range traces {
		for _, n := range npcs {
			if n.Key == t.key {
				for _, l := range n.History {
					if l.Speaker == t.old {
						t.lines++
					}
				}
			}
			voice := n.FirstVoice
			n.FirstVoice = ""
			eachText(reflect.ValueOf(n).Elem(), func(s string) string {
				out := t.full(s)
				if out != s {
					t.etc++
				}
				return out
			})
			n.FirstVoice = voice
			if n.Key == t.key {
				for _, s := range ownTexts(n) {
					if out := t.bare(*s); out != *s {
						*s = out
						t.etc++
					}
				}
			}
		}
		t.etc -= t.lines
	}
	b, err := json.Marshal(npcs)
	npcMu.Unlock()
	return storeWrite(npcStorePath(), b, err)
}

func retraceHearts(traces []*leadTrace) error {
	hrtMu.Lock()
	defer hrtMu.Unlock()
	hrtLoad()
	for _, t := range traces {
		fix := func(s *string) {
			if out := t.full(*s); out != *s {
				*s = out
				t.etc++
			}
		}
		for _, p := range hrt.Pairs {
			fix(&p.AName)
			fix(&p.BName)
			fix(&p.HowMet)
		}
		for i := range hrt.Log {
			fix(&hrt.Log[i])
		}
	}
	b, err := json.MarshalIndent(hrt, "", " ")
	return storeWrite(hrtFile(), b, err)
}

func retraceMemories(traces []*leadTrace) {
	memMu.Lock()
	defer memMu.Unlock()
	for _, t := range traces {
		for key, l := range memories {
			for i, m := range l {
				if m == nil {
					continue
				}
				c := *m
				c.Actors = slices.Clone(m.Actors)
				c.ActorName, c.Content, c.Location = t.full(m.ActorName), t.full(m.Content), t.full(m.Location)
				for j, a := range c.Actors {
					c.Actors[j] = t.full(a)
				}
				if key == t.key {
					c.Content = t.bare(c.Content)
				}
				if c.ActorName == m.ActorName && c.Content == m.Content && c.Location == m.Location && slices.Equal(c.Actors, m.Actors) {
					continue
				}
				if key == t.key {
					t.own++
				} else {
					t.others++
				}
				if c.Content = t.bare(c.Content); c.Content != m.Content {
					c.EmbedModel = ""
					reembedLocal(&c)
				}
				l[i], memDirty = &c, true
			}
		}
	}
}

// eachText puts f's answer in place of every text that v, which can be set, holds in exported fields, lists, maps and
// what it points to. Lists and pointed-to values are replaced by changed copies. It reports whether anything changed.
func eachText(v reflect.Value, f func(string) string) bool {
	changed := false
	switch v.Kind() {
	case reflect.String:
		if s := f(v.String()); s != v.String() {
			v.SetString(s)
			return true
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Field(i).CanSet() && eachText(v.Field(i), f) {
				changed = true
			}
		}
	case reflect.Pointer:
		if v.IsNil() {
			return false
		}
		c := reflect.New(v.Type().Elem())
		c.Elem().Set(v.Elem())
		if changed = eachText(c.Elem(), f); changed {
			v.Set(c)
		}
	case reflect.Slice:
		c := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		reflect.Copy(c, v)
		for i := range c.Len() {
			if eachText(c.Index(i), f) {
				changed = true
			}
		}
		if changed {
			v.Set(c)
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			c := reflect.New(v.Type().Elem()).Elem()
			c.Set(v.MapIndex(k))
			if eachText(c, f) {
				v.SetMapIndex(k, c)
				changed = true
			}
		}
	}
	return changed
}

// replaceWord puts with in place of each old in s that stands as a whole word.
func replaceWord(s, old, with string) string {
	inWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '_' }
	var b strings.Builder
	last := 0
	for from := 0; old != ""; {
		i := strings.Index(s[from:], old)
		if i < 0 {
			break
		}
		i += from
		from = i + len(old)
		before, _ := utf8.DecodeLastRuneInString(s[:i])
		after, _ := utf8.DecodeRuneInString(s[from:])
		if !inWord(before) && !inWord(after) {
			b.WriteString(s[last:i] + with)
			last = from
		}
	}
	return b.String() + s[last:]
}
