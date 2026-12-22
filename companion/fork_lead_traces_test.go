package main

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	luciaWas = "Nina Whitaker"
	jasonWas = "Sanjay Mehta"
	anaKey   = "vn:vn-0001"
)

var traced = []struct{ key, hash, name, old, counts string }{
	{luciaKey, luciaHash, "Lucia Caminos", luciaWas, "2 history lines and 2 memories of their own, 2 memories of others, 10 other places"},
	{jasonKey, jasonHash, "Jason Duval", jasonWas, "2 history lines and 2 memories of their own, 2 memories of others, 5 other places"},
}

func setMemories(key string, l ...*Memory) {
	locked(&memMu, func() {
		for i, m := range l {
			m.ID, m.Actor = int64(len(memories)*100+i+1), key
		}
		memories[key] = l
		memDirty = true
	})()
}

// addLoadedFriend adds Ana the way a load leaves a record.
func addLoadedFriend() {
	withNPC(addPersistentFriend("vn-0001"), func(n *NPC) {
		n.Despawned = true
		ensureIdentity(n)
	})
}

// tracedSave fills the current save with leads who have their own name again and with what names them as before.
func tracedSave() {
	now := time.Now().UTC().Truncate(time.Second)
	line := func(who, text string) Line { return Line{Time: now, Speaker: who, Text: text} }
	addLoadedFriend()
	var about []*Memory
	for _, l := range traced {
		n := leadPerson(l.key, l.hash)
		n.First, n.Last, _ = strings.Cut(l.name, " ")
		n.FirstVoice, n.Meta = "clone|"+l.old, map[string]any{"mod.friend": "mod|" + l.old}
		n.History = []Line{line("Tess", "Hey."), line(l.old, "Call me "+l.old+"."), line(l.old, "Let's go."), line(l.name, "Sure.")}
		n.Memories = []string{"We talked at the pier.", l.old + "’s day at the beach."}
		n.Thoughts = []Thought{{Time: now, Text: "They call me " + l.old + ".", To: "Tess"}}
		addPerson(n)
		setMemories(l.key,
			&Memory{ActorName: l.old, Content: "The pier at night.", Actors: []string{"Tess"}},
			&Memory{ActorName: l.old, Content: l.old + " won the race.", Actors: []string{l.old}, Location: l.old + "'s place"},
			&Memory{ActorName: l.name, Content: "Coffee with Ana."})
		about = append(about, &Memory{ActorName: "Ana Ruiz", Content: "I met “" + l.old + "” at the bar."},
			&Memory{ActorName: "Ana Ruiz", Content: "A quiet evening.", Actors: []string{"Tess", l.old}},
			&Memory{ActorName: "Ana Ruiz", Content: "Mrs. " + l.old + "son sang."})
	}
	setMemories(anaKey, about...)
	withNPC(anaKey, func(n *NPC) {
		n.PersistReason = "knows " + luciaWas + " (acquaintance)"
		n.History = []Line{line(luciaWas, "Hi, Ana.")}
		n.KnownDeaths = []string{jasonWas + ": shot, yesterday"}
		n.Nicknames = map[string]Nick{luciaKey: {Name: "boss", Who: luciaWas}}
		n.Bio = &Bio{Source: "ai", FullName: "Ana Ruiz", Relationships: "A friend of " + luciaWas + "."}
	})
	locked(&hrtMu, func() {
		hrtLoad()
		hrt.Pairs[luciaKey+"|"+anaKey] = &hrtPair{A: luciaKey, B: anaKey, AName: luciaWas, BName: "Ana Ruiz", Status: "ex", HowMet: "Ana bumped into " + luciaWas + "."}
		hrt.Pairs[anaKey+"|"+jasonKey] = &hrtPair{A: anaKey, B: jasonKey, AName: "Ana Ruiz", BName: jasonWas, Status: "ex"}
		hrt.Log = []string{"10:00  " + luciaWas + " & Ana Ruiz: exes"}
		hrtSave()
	})()
}

func tracedFiles() []string { return []string{npcStorePath(), memFile(), hrtFile()} }

func saveTraced(t *testing.T) (out []string) {
	t.Helper()
	locked(&storeSaveMu, func() {
		writeNPCStore(npcStorePath())
		writeMemories(memFile())
	})()
	locked(&hrtMu, hrtSave)()
	for _, f := range tracedFiles() {
		out = append(out, readFile(t, f))
	}
	return out
}

func rightNames(s string) string {
	const kept = "\x00"
	for _, l := range traced {
		for _, keep := range []string{"clone|" + l.old, "mod|" + l.old, l.old + "son"} {
			s = strings.ReplaceAll(s, keep, strings.ReplaceAll(keep, l.old, kept))
		}
		s = strings.ReplaceAll(s, l.old, l.name)
		s = strings.ReplaceAll(s, kept, l.old)
	}
	return s
}

func sameSave(t *testing.T, what string, got, want []string) {
	t.Helper()
	for i, f := range tracedFiles() {
		if got[i] != want[i] {
			t.Errorf("%s: %s\n got %s\nwant %s", what, f, got[i], want[i])
		}
	}
}

func traceLog() (out []string) {
	logMu.Lock()
	defer logMu.Unlock()
	for _, l := range logTail {
		if strings.Contains(l, "has the right name again") {
			out = append(out, l)
		}
	}
	return out
}

func clearLog() { locked(&logMu, func() { logTail = nil })() }

func Test_LEAD_7_InventedNameIsReplaced(t *testing.T) {
	withChain(t, "lead7")
	tracedSave()
	before := saveTraced(t)
	want := make([]string, len(before))
	for i, s := range before {
		if want[i] = rightNames(s); want[i] == s {
			t.Fatalf("nothing to replace in %s", s)
		}
	}
	clearLog()
	reload(t, "lead7")
	sameSave(t, "first load", saveTraced(t), want)
	lines := traceLog()
	for _, l := range traced {
		if !slices.ContainsFunc(lines, func(s string) bool {
			return strings.Contains(s, l.name) && strings.Contains(s, l.old) && strings.Contains(s, l.counts)
		}) {
			t.Errorf("no such line for %s in %q", l.name, lines)
		}
	}
	clearLog()
	reload(t, "lead7")
	sameSave(t, "second load", saveTraced(t), want)
	if lines := traceLog(); len(lines) != 0 {
		t.Errorf("the second load says %q", lines)
	}
}

func Test_LEAD_7_ChangedMemoryIsFoundByTheRightName(t *testing.T) {
	withChain(t, "lead7-found")
	addPerson(leadPerson(luciaKey, luciaHash))
	text := luciaWas + " won the race."
	remote := []float32{1, 2, 3}
	setMemories(luciaKey, &Memory{ActorName: luciaWas, Content: text, Embedding: localEmbed(text), EmbedModel: "local-hash-384"},
		&Memory{ActorName: luciaWas, Content: text, Embedding: remote, EmbedModel: "remote"},
		&Memory{ActorName: luciaWas, Content: "The pier.", Embedding: remote, EmbedModel: "remote"})
	repairLeadTraces()
	locked(&memMu, func() {
		m := memories[luciaKey]
		if !slices.Equal(m[0].Embedding, localEmbed("Lucia Caminos won the race.")) {
			t.Error("the vector is still that of the invented name")
		}
		if m[1].EmbedModel != "" || !slices.Equal(m[1].Embedding, remote) {
			t.Errorf("a remote vector is not asked for again: %q, %v", m[1].EmbedModel, m[1].Embedding)
		}
		if m[2].EmbedModel != "remote" {
			t.Error("an unchanged text gets a new vector")
		}
	})()
}

func Test_LEAD_7_OtherSaveStays(t *testing.T) {
	const plain, renamed = "lead7-plain", "lead7-renamed"
	withChain(t, plain)
	addPerson(leadPerson(luciaKey, luciaHash))
	addLoadedFriend()
	setMemories(luciaKey, &Memory{ActorName: "Lucia Caminos", Content: "A film with " + luciaWas + "."})
	setMemories(anaKey, &Memory{ActorName: "Ana Ruiz", Content: luciaWas + " sang."})
	want := saveTraced(t)
	if err := switchChain(renamed); err != nil {
		t.Fatal(err)
	}
	tracedSave()
	reload(t, renamed)
	if err := switchChain(plain); err != nil {
		t.Fatal(err)
	}
	sameSave(t, "the save without an invented name", saveTraced(t), want)
}

func Test_LEAD_8_NameOfSomeoneElseStays(t *testing.T) {
	stranger := func(change func(n *NPC)) func(*testing.T) {
		return func(*testing.T) {
			n := &NPC{Key: "vn:vn-0002", VNID: "vn-0002", Persistent: true, Name: "Bo Lind", First: "Bo", Last: "Lind"}
			change(n)
			addPerson(n)
		}
	}
	for name, add := range map[string]func(*testing.T){
		"name":          stranger(func(n *NPC) { n.Name, n.First, n.Last = luciaWas, "Nina", "Whitaker" }),
		"name parts":    stranger(func(n *NPC) { n.Name, n.First, n.Last, n.Persistent = "Nina", "Nina", "Whitaker", false }),
		"biography":     stranger(func(n *NPC) { n.Bio = &Bio{Source: "edited", FullName: luciaWas} }),
		"previous name": stranger(func(n *NPC) { n.PrevName = luciaWas }),
		"game name":     stranger(func(n *NPC) { n.GameName = luciaWas }),
		"nickname":      stranger(func(n *NPC) { n.Nickname = luciaWas }),
		"memories": func(*testing.T) {
			setMemories("gone", &Memory{ActorName: luciaWas, Content: "The bar."})
		},
		"player": func(t *testing.T) {
			old := C().PlayerName
			updateConfig(func(c *Config) { c.PlayerName = luciaWas })
			t.Cleanup(func() { updateConfig(func(c *Config) { c.PlayerName = old }) })
		},
	} {
		t.Run(name, func(t *testing.T) {
			withChain(t, "lead8-"+strings.ReplaceAll(name, " ", "-"))
			addPerson(leadPerson(luciaKey, luciaHash))
			setMemories(luciaKey, &Memory{ActorName: luciaWas, Content: "The pier with " + luciaWas + "."})
			add(t)
			want := saveTraced(t)
			repairLeadTraces()
			sameSave(t, name, saveTraced(t), want)
		})
	}
}

func Test_LEAD_9_OwnNameIsNotInvented(t *testing.T) {
	withChain(t, "lead9")
	addPerson(leadPerson(luciaKey, luciaHash))
	var l []*Memory
	for _, s := range []string{"Lucia", "Lucia M. Caminos", "Лусия Каминос", "", "Nina"} {
		l = append(l, &Memory{ActorName: s, Content: s + " and Lucia at the pier, Nina too."})
	}
	setMemories(luciaKey, l...)
	want := saveTraced(t)
	repairLeadTraces()
	sameSave(t, "own names", saveTraced(t), want)
}

func Test_LEAD_10_MemoriesChangeLast(t *testing.T) {
	for name, path := range map[string]func() string{"npcs": npcStorePath, "hearts": hrtFile} {
		t.Run(name, func(t *testing.T) {
			withChain(t, "lead10-"+name)
			tracedSave()
			before := saveTraced(t)
			clearLog()
			fullDisk(t, path())
			loadMemories()
			if got := readFile(t, path()); !strings.Contains(got, luciaWas) {
				t.Fatalf("the disk was not full: %s", got)
			}
			if !logHas("tried again at the next load", "no space left") || len(traceLog()) != 0 {
				t.Error("the log does not say so")
			}
			saveMemories()
			if got := readFile(t, memFile()); got != before[1] {
				t.Errorf("the memories changed: %s", got)
			}
			loadMemories()
			for i, f := range tracedFiles() {
				if f == memFile() {
					saveMemories()
				}
				if got := readFile(t, f); got != rightNames(before[i]) {
					t.Errorf("%s is not finished: %s", f, got)
				}
			}
		})
	}
	t.Run("stopped before the memories", func(t *testing.T) {
		withChain(t, "lead10-stopped")
		tracedSave()
		before := saveTraced(t)
		loadMemories()
		if err := os.WriteFile(memFile(), []byte(before[1]), 0o644); err != nil {
			t.Fatal(err)
		}
		loadMemories()
		if got := saveTraced(t); got[1] != rightNames(before[1]) {
			t.Errorf("not finished: %s", got[1])
		}
	})
}

func Test_LEAD_11_FirstNameAlone(t *testing.T) {
	word := ""
	for name, tc := range map[string]struct {
		change   func(n *NPC)
		replaced bool
	}{
		"nobody else has it": {func(*NPC) {}, true},
		"another person has it": {func(*NPC) {
			addPerson(&NPC{Key: "vn:vn-0002", VNID: "vn-0002", Persistent: true, Name: "Nina Ortega", First: "Nina", Last: "Ortega"})
		}, false},
		"it is an ordinary word there":       {func(n *NPC) { n.Memories = append(n.Memories, "The nina sailed.") }, false},
		"it is an ordinary word in a memory": {func(*NPC) { word = "The nina sailed." }, false},
	} {
		t.Run(name, func(t *testing.T) {
			withChain(t, "lead11-"+strings.ReplaceAll(name, " ", "-"))
			word = ""
			n := leadPerson(luciaKey, luciaHash)
			n.History = []Line{{Speaker: luciaWas, Text: "I'm Nina."}}
			n.Memories = []string{"Nina's day."}
			n.Thoughts = []Thought{{Text: "Nina, wake up.", Said: "Nina is up."}}
			n.Diary = []DiaryEntry{{Text: "Dear Nina,"}}
			n.Together = []Line{{Speaker: "Tess", Text: "Nina danced."}}
			tc.change(n)
			addPerson(n)
			friend := addPersistentFriend("vn-0001")
			withNPC(friend, func(n *NPC) { n.Memories = []string{"Nina danced.", luciaWas + " danced, and Nina sang."} })
			setMemories(luciaKey, &Memory{ActorName: luciaWas, Content: "Nina sang. Ninas don't."},
				&Memory{ActorName: "Lucia Caminos", Content: "I'm Nina."},
				&Memory{ActorName: "Lucia Caminos", Content: word})
			setMemories(friend, &Memory{ActorName: "Ana Ruiz", Content: "Nina sang.", Actors: []string{luciaWas}},
				&Memory{ActorName: "Ana Ruiz", Content: "Nina sang."})
			repairLeadTraces()
			first := "Nina"
			if tc.replaced {
				first = "Lucia"
			}
			got, other := npcSnapshot(luciaKey), npcSnapshot(friend)
			var own, about []string
			locked(&memMu, func() {
				for _, m := range memories[luciaKey] {
					own = append(own, m.Content)
				}
				for _, m := range memories[friend] {
					about = append(about, m.Content)
				}
			})()
			for _, p := range [][2]string{
				{got.History[0].Text, "I'm " + first + "."}, {got.History[0].Speaker, "Lucia Caminos"}, {got.Memories[0], first + "'s day."},
				{got.Thoughts[0].Text, first + ", wake up."}, {got.Thoughts[0].Said, first + " is up."}, {got.Diary[0].Text, "Dear " + first + ","},
				{got.Together[0].Text, first + " danced."}, {own[0], first + " sang. Ninas don't."}, {own[1], "I'm " + first + "."},
				{other.Memories[0], "Nina danced."}, {other.Memories[1], "Lucia Caminos danced, and " + first + " sang."},
				{about[0], first + " sang."}, {about[1], "Nina sang."},
			} {
				if p[0] != p[1] {
					t.Errorf("got %q, want %q", p[0], p[1])
				}
			}
			if b, err := json.Marshal(got); err != nil || strings.Contains(string(b), luciaWas) {
				t.Errorf("the full name is still there: %s, %v", b, err)
			}
		})
	}
}

func sameCopies(t *testing.T, want []string) {
	t.Helper()
	for i, f := range tracedFiles() {
		if got := readFile(t, f+".before-lead-names"); got != want[i] {
			t.Errorf("the copy of %s\n got %s\nwant %s", f, got, want[i])
		}
	}
}

func Test_LEAD_12_FilesFromBeforeAreKept(t *testing.T) {
	const one, two = "lead12-one", "lead12-two"
	withChain(t, one)
	tracedSave()
	before := saveTraced(t)
	clearLog()
	reload(t, one)
	sameCopies(t, before)
	for _, l := range traceLog() {
		for _, f := range []string{"npcs.json", "plugin_hearts.json", "memories.json"} {
			if !strings.Contains(l, f+".before-lead-names") {
				t.Errorf("no copy of %s in %q", f, l)
			}
		}
	}
	setMemories(jasonKey, &Memory{ActorName: jasonWas, Content: "A later day."})
	saveTraced(t)
	reload(t, one)
	sameCopies(t, before)
	if got := saveTraced(t)[1]; strings.Contains(got, jasonWas+`"`) {
		t.Errorf("a copy that exists stops the repair: %s", got)
	}

	if err := switchChain(two); err != nil {
		t.Fatal(err)
	}
	tracedSave()
	withNPC(luciaKey, func(n *NPC) { n.Memories = append(n.Memories, "Another save.") })
	other := saveTraced(t)
	reload(t, two)
	sameCopies(t, other)
	if err := switchChain(one); err != nil {
		t.Fatal(err)
	}
	sameCopies(t, before)
}

func Test_LEAD_12_NothingChangesWithoutACopy(t *testing.T) {
	for name, path := range map[string]func() string{"npcs": npcStorePath, "hearts": hrtFile, "memories": memFile} {
		t.Run(name, func(t *testing.T) {
			withChain(t, "lead12-"+name)
			tracedSave()
			before := saveTraced(t)
			clearLog()
			fullDisk(t, path()+".before-lead-names")
			loadMemories()
			if !logHas("tried again at the next load", "no space left") || len(traceLog()) != 0 {
				t.Error("the log does not say so")
			}
			sameSave(t, "without a copy", saveTraced(t), before)
			withNPC(luciaKey, func(n *NPC) { n.Memories = append(n.Memories, "A later day with "+luciaWas+".") })
			before = saveTraced(t)
			loadMemories()
			sameCopies(t, before)
			for i, got := range saveTraced(t) {
				if got != rightNames(before[i]) {
					t.Errorf("not finished: %s", got)
				}
			}
		})
	}
}
