package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// snapChain: a save chain of its own for the test, nothing of it loaded.
func snapChain(t *testing.T, name string) string {
	t.Helper()
	was := C().SaveChain
	setCfg(t, func(c *Config) { c.SaveChain = name })
	t.Cleanup(func() { setCfg(t, func(c *Config) { c.SaveChain = was }) })
	dir := chainDir()
	if !strings.Contains(dir, name) {
		t.Fatalf("chain folder %s", dir)
	}
	_ = os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func setCfg(t *testing.T, f func(*Config)) {
	t.Helper()
	cfgMu.Lock()
	n := *cfg
	f(&n)
	cfg = &n
	cfgMu.Unlock()
}

func peopleJSON(persistent, ambient int) string {
	m := map[string]any{}
	for i := 0; i < persistent; i++ {
		m[fmt.Sprint("p", i)] = map[string]any{"persistent": true, "vn_id": fmt.Sprintf("vn-%04d", i)}
	}
	for i := 0; i < ambient; i++ {
		m[fmt.Sprint("a", i)] = map[string]any{"persistent": true}
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func put(t *testing.T, dir, name, s string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func text(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func mustSnap(t *testing.T, dir, kind string) snapInfo {
	t.Helper()
	in, err := makeSnapshot(dir, kind, "")
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Millisecond) // names are by the millisecond
	return in
}

func TestDamagedSaveComesBackFromSnapshot(t *testing.T) {
	dir := snapChain(t, "snapdamaged")
	good := peopleJSON(3, 2)
	put(t, dir, "npcs.json", good)
	put(t, dir, "phone.json", `{"a":1}`)
	in := mustSnap(t, dir, snapAuto)
	if in.People != 5 || in.Persistent != 3 || len(in.Files) != 2 {
		t.Fatalf("counts %+v", in)
	}
	for _, bad := range []string{strings.Repeat("\x00", 500), good[:len(good)-4], "", "  \n"} {
		put(t, dir, "npcs.json", bad)
		b, err := readSave(npcStorePath())
		if err != nil || string(b) != good || text(t, dir, "npcs.json") != good {
			t.Fatalf("%q: %q %v", bad, b, err)
		}
		time.Sleep(3 * time.Millisecond)
	}
	if l, _ := filepath.Glob(filepath.Join(dir, "npcs.json.damaged-*")); len(l) != 4 {
		t.Fatalf("the damaged files aren't all kept: %v", l)
	}
}

func TestDamagedSaveWithoutSnapshot(t *testing.T) {
	dir := snapChain(t, "snapnone")
	put(t, dir, "relationships.json", "\x00\x00\x00")
	if _, err := readSave(relFile()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if l, _ := filepath.Glob(filepath.Join(dir, "relationships.json.damaged-*")); len(l) != 1 {
		t.Fatal("the damaged file is gone")
	}
	if _, err := readSave(filepath.Join(dir, "never.json")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestFailedWriteKeepsTheOldFile(t *testing.T) {
	dir := snapChain(t, "snapwrite")
	p := filepath.Join(dir, "phone.json")
	put(t, dir, "phone.json", `{"old":1}`)
	if err := os.Mkdir(p+".tmp", 0o755); err != nil { // the temporary file can't be made
		t.Fatal(err)
	}
	if writeSave(p, []byte(`{"new":1}`)) == nil || text(t, dir, "phone.json") != `{"old":1}` {
		t.Fatal("the old file is gone")
	}
	_ = os.Remove(p + ".tmp")
	f, err := os.Open(p) // someone reads it for a moment
	if err != nil {
		t.Fatal(err)
	}
	go func() { time.Sleep(120 * time.Millisecond); f.Close() }()
	if err := writeSave(p, []byte(`{"new":1}`)); err != nil || text(t, dir, "phone.json") != `{"new":1}` {
		t.Fatal(err)
	}
	if _, err := os.Stat(p + ".tmp"); err == nil {
		t.Fatal("temporary file left")
	}
}

func TestMemoriesStayDirtyWhenNotWritten(t *testing.T) {
	dir := snapChain(t, "snapmem")
	memMu.Lock()
	was := memDirty
	memDirty = true
	memMu.Unlock()
	defer func() { memMu.Lock(); memDirty = was; memMu.Unlock() }()
	_ = os.Mkdir(filepath.Join(dir, "memories.json.tmp"), 0o755)
	saveMemories()
	memMu.Lock()
	d := memDirty
	memMu.Unlock()
	if !d {
		t.Fatal("a failed write counts as saved")
	}
	_ = os.Remove(filepath.Join(dir, "memories.json.tmp"))
	saveMemories()
	if !goodSave([]byte(text(t, dir, "memories.json"))) {
		t.Fatal("not written the second time")
	}
}

func TestBadSnapshotNeverReplacesGood(t *testing.T) {
	dir := snapChain(t, "snapbad")
	put(t, dir, "npcs.json", peopleJSON(4, 0))
	for i := 0; i < snapKeep; i++ {
		mustSnap(t, dir, snapAuto)
	}
	before := fmt.Sprint(listSnapshots(dir))
	put(t, dir, "npcs.json", "\x00\x00")
	if _, err := makeSnapshot(dir, snapAuto, ""); err == nil {
		t.Fatal("a damaged people file made a snapshot")
	}
	if fmt.Sprint(listSnapshots(dir)) != before {
		t.Fatal("the good ones changed")
	}
	es, _ := os.ReadDir(snapDir(dir))
	if len(es) != snapKeep {
		t.Fatalf("something was left behind: %d", len(es))
	}
	// the newest one is cut off on the disk: the one before is used
	l := listSnapshots(dir)
	p := filepath.Join(snapDir(dir), l[0].ID)
	b, _ := os.ReadFile(p)
	_ = os.WriteFile(p, bytes.Repeat([]byte{0}, len(b)), 0o644)
	got, at := snapshotCopy(filepath.Join(dir, "npcs.json"))
	if string(got) != peopleJSON(4, 0) || !at.Equal(l[1].At) {
		t.Fatal("the damaged snapshot was used, or none")
	}
}

func TestSnapshotRetention(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	var l []snapInfo
	now := t0
	add := func(kind string, persistent int) {
		l = append([]snapInfo{{ID: fmt.Sprint(now.UnixNano()), At: now, Kind: kind, Persistent: persistent}}, l...)
		keep := keepSnapshots(l, now, "")
		var n []snapInfo
		for _, s := range l {
			if keep[s.ID] {
				n = append(n, s)
			}
		}
		l = n
		if len(l) > snapKeep || !l[0].At.Equal(now) {
			t.Fatalf("%d kept", len(l))
		}
	}
	ages := func() (a []time.Duration) {
		for _, s := range l {
			a = append(a, now.Sub(s.At))
		}
		return
	}
	for d := 0; d < 4; d++ { // five hours a day
		now = t0.Add(time.Duration(d) * 24 * time.Hour)
		for i := 0; i < 10; i++ {
			add(snapAuto, 100)
			now = now.Add(30 * time.Minute)
		}
		now = now.Add(-30 * time.Minute)
		a := ages()
		if len(a) != 5 || a[1] != 30*time.Minute || a[2] != time.Hour || (d > 0 && a[3] < 3*time.Hour) || a[4] < 3*time.Hour { // the first day has none of the day before: four recent ones
			t.Fatalf("day %d: %v", d, a)
		}
		if d > 0 && (a[4] < 12*time.Hour || a[4] > 30*time.Hour) {
			t.Fatalf("day %d, none of the day before: %v", d, a)
		}
	}
	// ten restarts in a row don't push out the one of the day before
	for i := 0; i < 10; i++ {
		now = now.Add(11 * time.Minute)
		add(snapAuto, 100)
	}
	if a := ages(); a[len(a)-1] < 12*time.Hour {
		t.Fatalf("restarts: %v", a)
	}
	// the save lost its people: one with them stays, however long it goes on
	for i := 0; i < 200; i++ {
		now = now.Add(30 * time.Minute)
		add(snapAuto, 3)
	}
	full := false
	for _, s := range l {
		full = full || s.Persistent == 100
	}
	if !full {
		t.Fatal("no snapshot with the people left")
	}
	// one made by hand stays
	now = now.Add(time.Minute)
	add(snapManual, 3)
	made := l[0].ID
	for i := 0; i < 100; i++ {
		now = now.Add(30 * time.Minute)
		add(snapAuto, 3)
	}
	if !keepSnapshots(l, now, "")[made] {
		t.Fatal("the one made by hand is gone")
	}
}

func restoreFixture(t *testing.T, name string) (dir string, in snapInfo) {
	dir = snapChain(t, name)
	put(t, dir, "npcs.json", peopleJSON(2, 0))
	put(t, dir, "phone.json", `{"v":"old"}`)
	put(t, dir, "quests/quests.json", `{"q":"old"}`)
	in = mustSnap(t, dir, snapAuto)
	put(t, dir, "npcs.json", peopleJSON(7, 0))
	put(t, dir, "phone.json", `{"v":"new"}`)
	put(t, dir, "quests/quests.json", `{"q":"new"}`)
	put(t, dir, "bonds.json", `{"only":"new"}`)
	return
}

func isOld(t *testing.T, dir string) {
	t.Helper()
	if text(t, dir, "npcs.json") != peopleJSON(2, 0) || text(t, dir, "phone.json") != `{"v":"old"}` || text(t, dir, "quests/quests.json") != `{"q":"old"}` {
		t.Fatal("not the snapshot's files")
	}
	if _, err := os.Stat(filepath.Join(dir, "bonds.json")); err == nil {
		t.Fatal("a file made after the snapshot is still there")
	}
	if pendingRestore(dir) != nil {
		t.Fatal("it would be restored again")
	}
}

func isNew(t *testing.T, dir string) {
	t.Helper()
	if text(t, dir, "npcs.json") != peopleJSON(7, 0) || text(t, dir, "phone.json") != `{"v":"new"}` || text(t, dir, "quests/quests.json") != `{"q":"new"}` || text(t, dir, "bonds.json") != `{"only":"new"}` {
		t.Fatal("not the files from before the restore")
	}
}

func TestRestoreAndUndo(t *testing.T) {
	dir, in := restoreFixture(t, "snaprestore")
	if err := askRestore(dir, in.ID); err != nil {
		t.Fatal(err)
	}
	isNew(t, dir) // nothing changes before the next start
	applyPendingRestore()
	isOld(t, dir)
	var undo string
	for _, s := range listSnapshots(dir) {
		if s.Kind == snapUndo {
			undo = s.ID
		}
	}
	if err := askRestore(dir, undo); err != nil {
		t.Fatal(err)
	}
	applyPendingRestore()
	isNew(t, dir)
	applyPendingRestore() // nothing asked: nothing done
	isNew(t, dir)
}

func TestRestoreCarriedOnAfterACrash(t *testing.T) {
	dir, in := restoreFixture(t, "snapcrash")
	undo, err := makeSnapshot(dir, snapUndo, in.ID)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(snapRestore{ID: in.ID, Undo: undo.ID})
	put(t, dir, "snapshots/restore.json", string(b))
	put(t, dir, "npcs.json", peopleJSON(2, 0)) // the PC went down here: one file restored, the rest not
	applyPendingRestore()
	isOld(t, dir)
	n := 0
	for _, s := range listSnapshots(dir) {
		if s.Kind == snapUndo {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d states before: the half restored one was kept as one", n)
	}
	if _, err := putBack(dir, undo.ID); err != nil {
		t.Fatal(err)
	}
	isNew(t, dir)
}

func TestRestoreOfADamagedSnapshotChangesNothing(t *testing.T) {
	dir, in := restoreFixture(t, "snaprefuse")
	p := filepath.Join(snapDir(dir), in.ID)
	b, _ := os.ReadFile(p)
	put(t, dir, "snapshots/restore.json", `{"id":"`+in.ID+`"}`)
	for i := 40; i < 60; i++ {
		b[i] ^= 0xff
	}
	_ = os.WriteFile(p, b, 0o644)
	if askRestore(dir, in.ID) == nil {
		t.Fatal("a damaged snapshot was accepted")
	}
	applyPendingRestore()
	isNew(t, dir)
}

func TestRestoreOverADamagedSave(t *testing.T) {
	dir, in := restoreFixture(t, "snapzeros")
	put(t, dir, "npcs.json", "\x00\x00\x00")
	if err := askRestore(dir, in.ID); err != nil {
		t.Fatal(err)
	}
	applyPendingRestore()
	isOld(t, dir)
}

func TestSnapshotNamesAndChains(t *testing.T) {
	dir := snapChain(t, "snapnames")
	put(t, dir, "npcs.json", peopleJSON(1, 0))
	put(t, dir, "npcs.json.pre-x", "no")
	put(t, dir, "npcs.bak.json", "{}")
	put(t, dir, "portraits/a.json", "{}")
	in := mustSnap(t, dir, snapManual)
	if len(in.Files) != 1 {
		t.Fatalf("files %v", in.Files)
	}
	for _, id := range []string{"", "..", "../npcs.json", `..\..\config.json`, "20260101-000000.000-auto.zip", in.ID + "/..", "x" + in.ID} {
		if askRestore(dir, id) == nil {
			t.Fatalf("%q accepted", id)
		}
	}
	other := filepath.Join(filepath.Dir(dir), "snapother")
	if len(listSnapshots(other)) != 0 {
		t.Fatal("another chain lists it")
	}
}

func TestSnapshotsAPI(t *testing.T) {
	dir := snapChain(t, "snapapi")
	put(t, dir, "phone.json", `{"v":1}`)
	mux := http.NewServeMux()
	snapshotsAPI(mux)
	call := func(m, u, b string) (int, map[string]any) {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(m, u, strings.NewReader(b)))
		var o map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &o)
		return w.Code, o
	}
	c, o := call("POST", "/api/fw/snapshots/create", "")
	id, _ := o["id"].(string)
	if c != 200 || id == "" {
		t.Fatal(c, o)
	}
	if c, _ = call("POST", "/api/fw/snapshots/restore", `{"id":"../x"}`); c != 400 {
		t.Fatal(c)
	}
	if c, o = call("POST", "/api/fw/snapshots/restore", `{"id":"`+id+`"}`); c != 200 {
		t.Fatal(c, o)
	}
	if _, o = call("GET", "/api/fw/snapshots", ""); o["pending"] != id || len(o["snapshots"].([]any)) != 1 {
		t.Fatal(o)
	}
	if c, _ = call("POST", "/api/fw/snapshots/cancel", ""); c != 200 || pendingRestore(dir) != nil {
		t.Fatal("not cancelled")
	}
}
