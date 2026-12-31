package main

// Snapshots of the save chain: up to five, each one file with every JSON file of the chain as it was at one
// moment, so people, relationships, memories and the world always match. Made shortly after ViceNet starts, every
// 30 minutes with the game connected, and with the button (dashboard: Save Snapshots). Portraits aren't in them,
// and neither is GTA's own save.
//
// Restoring is done at the next start, before anything is loaded: every store keeps its own copy in memory, and one
// that isn't read again would write the old state back. What was there before is a snapshot too, so it can be undone.

import (
	"archive/zip"
	"compress/flate"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	snapKeep     = 5
	snapEvery    = 30 // minutes with the game connected
	snapManifest = "snapshot.json"

	snapAuto   = "auto"
	snapManual = "manual"
	snapUndo   = "before_restore"
)

type snapInfo struct {
	ID         string    `json:"id"` // the file's name
	At         time.Time `json:"at"`
	Kind       string    `json:"kind"`
	Version    string    `json:"version"`
	People     int       `json:"people"`
	Persistent int       `json:"persistent"`
	Files      []string  `json:"files"`
	Size       int64     `json:"size"`
}

type snapRestore struct {
	ID   string `json:"id"`
	Undo string `json:"undo,omitempty"` // the state before, once it's kept: a restore cut off is carried on, not started over
}

var (
	snapsMu    sync.Mutex // making, removing and restoring: one at a time
	snapNameRe = regexp.MustCompile(`^\d{8}-\d{6}\.\d{3}-(auto|manual|before_restore)\.zip$`)
	// what a snapshot may hold: the chain's own .json files and the quests
	snapFileRe = regexp.MustCompile(`^(quests/quests|[A-Za-z0-9_-]+)\.json$`)
)

func snapDir(chain string) string         { return filepath.Join(chain, "snapshots") }
func snapRestorePath(chain string) string { return filepath.Join(snapDir(chain), "restore.json") }

// snapFiles: the chain's files a snapshot holds, by their name in it.
func snapFiles(chain string) []string {
	var out []string
	es, _ := os.ReadDir(chain)
	for _, e := range es {
		if !e.IsDir() && snapFileRe.MatchString(e.Name()) {
			out = append(out, e.Name())
		}
	}
	if _, err := os.Stat(filepath.Join(chain, "quests", "quests.json")); err == nil {
		out = append(out, "quests/quests.json")
	}
	return out
}

// listSnapshots: newest first. A file that isn't a readable snapshot isn't listed (and never removed).
func listSnapshots(chain string) []snapInfo {
	es, _ := os.ReadDir(snapDir(chain))
	out := []snapInfo{}
	for _, e := range es {
		if !snapNameRe.MatchString(e.Name()) {
			continue
		}
		if in, err := readSnapInfo(filepath.Join(snapDir(chain), e.Name())); err == nil {
			out = append(out, in)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out
}

func readSnapInfo(file string) (snapInfo, error) {
	var in snapInfo
	z, err := zip.OpenReader(file)
	if err != nil {
		return in, err
	}
	defer z.Close()
	b, err := readZipped(&z.Reader, snapManifest)
	if err != nil {
		return in, err
	}
	if err = json.Unmarshal(b, &in); err != nil {
		return in, err
	}
	in.ID = filepath.Base(file)
	if st, err := os.Stat(file); err == nil {
		in.Size = st.Size()
	}
	return in, nil
}

// readZipped: one file of a snapshot; the zip's checksum is checked on the way.
func readZipped(z *zip.Reader, name string) ([]byte, error) {
	for _, f := range z.File {
		if f.Name == name {
			r, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer r.Close()
			return io.ReadAll(r)
		}
	}
	return nil, os.ErrNotExist
}

// snapshotCopy: the newest good copy of one of the chain's files (nil: none).
func snapshotCopy(file string) ([]byte, time.Time) {
	chain := chainDir()
	rel, err := filepath.Rel(chain, file)
	if err != nil {
		return nil, time.Time{}
	}
	name := filepath.ToSlash(rel)
	if !snapFileRe.MatchString(name) {
		return nil, time.Time{}
	}
	for _, in := range listSnapshots(chain) {
		z, err := zip.OpenReader(filepath.Join(snapDir(chain), in.ID))
		if err != nil {
			continue
		}
		b, err := readZipped(&z.Reader, name)
		z.Close()
		if err == nil && goodSave(b) {
			return b, in.At
		}
	}
	return nil, time.Time{}
}

// makeSnapshot: the chain's files as they are on the disk, checked before it counts (snapsMu held). A damaged people
// file stops it, so it never takes the place of a good one; any other damaged file is left out. keepID is never removed.
func makeSnapshot(chain, kind, keepID string) (snapInfo, error) {
	names := snapFiles(chain)
	if len(names) == 0 {
		return snapInfo{}, errors.New("this save chain has no files yet")
	}
	dir := snapDir(chain)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return snapInfo{}, err
	}
	now := time.Now()
	in := snapInfo{ID: now.Format("20060102-150405.000") + "-" + kind + ".zip", At: now, Kind: kind, Version: version}
	file := filepath.Join(dir, in.ID)
	tmp := file + ".tmp"
	err := writeSnapZip(chain, tmp, names, &in)
	if err == nil {
		err = checkSnapshot(tmp)
	}
	if err == nil {
		err = renameOver(tmp, file)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return snapInfo{}, err
	}
	if st, err := os.Stat(file); err == nil {
		in.Size = st.Size()
	}
	pruneSnapshots(chain, keepID)
	return in, nil
}

func writeSnapZip(chain, tmp string, names []string, in *snapInfo) error {
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer f.Close()
	z := zip.NewWriter(f)
	z.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, flate.BestSpeed) })
	put := func(name string, b []byte) error {
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: in.At})
		if err == nil {
			_, err = w.Write(b)
		}
		return err
	}
	for _, name := range names {
		b, err := os.ReadFile(filepath.Join(chain, filepath.FromSlash(name)))
		if errors.Is(err, os.ErrNotExist) {
			continue // gone since it was listed
		}
		if err != nil {
			return err
		}
		if !goodSave(b) {
			if name == "npcs.json" && in.Kind != snapUndo {
				return errors.New("npcs.json is damaged")
			}
			noteSave(true, "%s is damaged: it isn't in the snapshot", name)
			continue
		}
		if name == "npcs.json" {
			var m map[string]struct {
				VNID string `json:"vn_id"`
			}
			if err := json.Unmarshal(b, &m); err != nil {
				return err
			}
			in.People = len(m)
			for _, n := range m {
				if n.VNID != "" { // as the dashboard counts them
					in.Persistent++
				}
			}
		}
		if err := put(name, b); err != nil {
			return err
		}
		in.Files = append(in.Files, name)
	}
	b, err := json.MarshalIndent(in, "", " ")
	if err != nil {
		return err
	}
	if err = put(snapManifest, b); err != nil {
		return err
	}
	if err = z.Close(); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	return f.Close()
}

// checkSnapshot: every file in it reads back whole.
func checkSnapshot(file string) error {
	z, err := zip.OpenReader(file)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			return err
		}
		_, err = io.Copy(io.Discard, r)
		r.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	return nil
}

// keepSnapshots: which five stay (l newest first). The newest; the state before the last restore, for two days; the
// newest made by hand; one from before the save lost most of its people; one from an earlier session or day (12 h or
// more); one from some hours ago. The newest of the rest fill it up: with nothing special, that's the last three.
func keepSnapshots(l []snapInfo, now time.Time, keepID string) map[string]bool {
	keep := map[string]bool{}
	add := func(ok func(snapInfo) bool) bool {
		if len(keep) >= snapKeep {
			return false
		}
		for _, s := range l {
			if ok(s) {
				keep[s.ID] = true
				return true
			}
		}
		return false
	}
	if len(l) == 0 {
		return keep
	}
	age := func(s snapInfo) time.Duration { return now.Sub(s.At) }
	add(func(s snapInfo) bool { return true })
	if keepID != "" {
		add(func(s snapInfo) bool { return s.ID == keepID })
	}
	add(func(s snapInfo) bool { return s.Kind == snapUndo && age(s) < 48*time.Hour })
	add(func(s snapInfo) bool { return s.Kind == snapManual })
	add(func(s snapInfo) bool { return s.Persistent > 20 && s.Persistent > 2*l[0].Persistent })
	add(func(s snapInfo) bool { return age(s) >= 12*time.Hour })
	if !add(func(s snapInfo) bool { return age(s) >= 3*time.Hour && age(s) < 12*time.Hour }) {
		for i := len(l) - 1; i >= 0 && len(keep) < snapKeep; i-- { // none that old yet: the oldest one gets there
			if age(l[i]) < 12*time.Hour {
				keep[l[i].ID] = true
				break
			}
		}
	}
	for len(keep) < snapKeep && add(func(s snapInfo) bool { return !keep[s.ID] }) {
	}
	return keep
}

func pruneSnapshots(chain, keepID string) {
	l := listSnapshots(chain)
	if keepID == "" {
		if r := pendingRestore(chain); r != nil {
			keepID = r.ID
		}
	}
	keep := keepSnapshots(l, time.Now(), keepID)
	for _, s := range l {
		if !keep[s.ID] {
			_ = os.Remove(filepath.Join(snapDir(chain), s.ID))
		}
	}
}

// takeSnapshot: what's in memory is written first. Seconds of work: never on a path a reply waits for.
func takeSnapshot(kind string) (snapInfo, error) {
	snapsMu.Lock()
	defer snapsMu.Unlock()
	chain := chainDir()
	saveNPCStore()
	saveMemories()
	saveRelations()
	flushExperienceState()
	t := time.Now()
	in, err := makeSnapshot(chain, kind, "")
	if err != nil {
		noteSave(true, "no snapshot made: %v", err)
		return in, err
	}
	logf("save: snapshot %s: %d persistent people, %d files, %.0f MB, %.1f s", in.ID, in.Persistent, len(in.Files), float64(in.Size)/1e6, time.Since(t).Seconds())
	return in, nil
}

func runSnapshots() {
	time.Sleep(30 * time.Second) // the start's own work first
	if l := listSnapshots(chainDir()); len(l) == 0 || time.Since(l[0].At) > 10*time.Minute {
		_, _ = takeSnapshot(snapAuto)
	}
	played := 0
	for range time.Tick(time.Minute) {
		if !gameConnected() {
			continue
		}
		if played++; played >= snapEvery {
			played = 0
			_, _ = takeSnapshot(snapAuto)
		}
	}
}

// ---------------------------------------------------------------- restoring

func pendingRestore(chain string) *snapRestore {
	b, err := os.ReadFile(snapRestorePath(chain))
	var r snapRestore
	if err != nil || json.Unmarshal(b, &r) != nil || !snapNameRe.MatchString(r.ID) {
		return nil
	}
	return &r
}

func askRestore(chain, id string) error {
	snapsMu.Lock()
	defer snapsMu.Unlock()
	if !snapNameRe.MatchString(id) {
		return errors.New("no such snapshot")
	}
	file := filepath.Join(snapDir(chain), id)
	if _, err := os.Stat(file); err != nil {
		return errors.New("no such snapshot")
	}
	if err := checkSnapshot(file); err != nil {
		return fmt.Errorf("this snapshot can't be read: %w", err)
	}
	b, _ := json.Marshal(snapRestore{ID: id})
	return writeSave(snapRestorePath(chain), b)
}

func cancelRestore(chain string) error {
	snapsMu.Lock()
	defer snapsMu.Unlock()
	err := os.Remove(snapRestorePath(chain))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// applyPendingRestore: at the start, before the chain is loaded.
func applyPendingRestore() {
	snapsMu.Lock()
	defer snapsMu.Unlock()
	chain := chainDir()
	r := pendingRestore(chain)
	if r == nil {
		return
	}
	if r.Undo == "" && len(snapFiles(chain)) > 0 {
		in, err := makeSnapshot(chain, snapUndo, r.ID)
		if err != nil {
			noteSave(true, "nothing was restored, the save is as it was: the state before couldn't be kept (%v)", err)
			_ = os.Remove(snapRestorePath(chain))
			return
		}
		r.Undo = in.ID
		b, _ := json.Marshal(r)
		if err := writeSave(snapRestorePath(chain), b); err != nil {
			_ = os.Remove(snapRestorePath(chain))
			return
		}
	}
	in, err := putBack(chain, r.ID)
	if err != nil {
		if r.Undo != "" {
			if _, e := putBack(chain, r.Undo); e != nil {
				noteSave(true, "the restore failed (%v) and so did going back (%v): the state before is in %s", err, e, r.Undo)
				_ = os.Remove(snapRestorePath(chain))
				return
			}
		}
		noteSave(true, "nothing was restored, the save is as it was: %v", err)
	} else {
		noteSave(false, "restored the snapshot of %s: %d persistent people", in.At.Format("2006-01-02 15:04"), in.Persistent)
	}
	_ = os.Remove(snapRestorePath(chain))
}

// putBack: the chain's files become the snapshot's. Everything in it is checked before the first one is written.
func putBack(chain, id string) (snapInfo, error) {
	file := filepath.Join(snapDir(chain), id)
	in, err := readSnapInfo(file)
	if err != nil {
		return in, err
	}
	if err := checkSnapshot(file); err != nil {
		return in, err
	}
	z, err := zip.OpenReader(file)
	if err != nil {
		return in, err
	}
	defer z.Close()
	has := map[string]bool{}
	for _, f := range z.File {
		if f.Name == snapManifest {
			continue
		}
		if !snapFileRe.MatchString(f.Name) || path.Clean(f.Name) != f.Name {
			return in, fmt.Errorf("unexpected file in it: %s", f.Name)
		}
		has[f.Name] = true
	}
	for name := range has {
		b, err := readZipped(&z.Reader, name)
		if err == nil && !goodSave(b) {
			err = errors.New("damaged")
		}
		if err == nil {
			err = writeSave(filepath.Join(chain, filepath.FromSlash(name)), b)
		}
		if err != nil {
			return in, fmt.Errorf("%s: %w", name, err)
		}
	}
	// a file made after the snapshot didn't exist then: it goes aside, or it would speak of people who aren't there
	for _, name := range snapFiles(chain) {
		if !has[name] {
			p := filepath.Join(chain, filepath.FromSlash(name))
			if err := renameOver(p, p+".before_restore"); err != nil {
				return in, fmt.Errorf("%s: %w", name, err)
			}
		}
	}
	return in, nil
}

// ---------------------------------------------------------------- dashboard

func snapshotsAPI(mux *http.ServeMux) {
	for _, base := range []string{"/api/fw/snapshots", "/api/v1/snapshots"} { // the dashboard's and the documented one
		snapshotRoutes(mux, base)
	}
}

func snapshotRoutes(mux *http.ServeMux, base string) {
	mux.HandleFunc("GET "+base, func(w http.ResponseWriter, r *http.Request) {
		chain := chainDir()
		out := map[string]any{"chain": C().SaveChain, "snapshots": listSnapshots(chain), "keep": snapKeep, "every": snapEvery, "pending": ""}
		if p := pendingRestore(chain); p != nil {
			out["pending"] = p.ID
		}
		saveNoticeMu.Lock()
		out["notices"] = append([]saveNotice{}, saveNotices...)
		saveNoticeMu.Unlock()
		writeJSON(w, out)
	})
	mux.HandleFunc("POST "+base+"/create", func(w http.ResponseWriter, r *http.Request) {
		in, err := takeSnapshot(snapManual)
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		writeJSON(w, in)
	})
	mux.HandleFunc("POST "+base+"/restore", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ ID string }
		_ = readJSON(r, &in)
		if err := askRestore(chainDir(), strings.TrimSpace(in.ID)); err != nil {
			fail(w, 400, err.Error())
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST "+base+"/cancel", func(w http.ResponseWriter, r *http.Request) {
		if err := cancelRestore(chainDir()); err != nil {
			fail(w, 500, err.Error())
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	})
}
