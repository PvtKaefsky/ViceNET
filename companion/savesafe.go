package main

// The save chain's files survive the PC going down.
//
// A file written to a temporary name and renamed over the old one can still come out as zeros: Windows may put the
// rename on the disk before the content. A power cut can empty several files at once that way, and the next start
// would begin with nobody and save that over them. So:
//   - writeSave waits until the disk has the content, then renames;
//   - readSave never hands out a damaged file: it's kept aside and the last good copy (snapshots.go) is used.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var (
	saveLocksMu sync.Mutex
	saveLocks   = map[string]*sync.Mutex{} // path -> one writer at a time: they share the .tmp file

	saveNoticeMu sync.Mutex
	saveNotices  []saveNotice // what went wrong with the save's files this run, for the dashboard
)

type saveNotice struct {
	At   time.Time `json:"at"`
	Text string    `json:"text"`
	Bad  bool      `json:"bad"`
}

func noteSave(bad bool, format string, a ...any) {
	t := fmt.Sprintf(format, a...)
	logf("save: %s", t)
	saveNoticeMu.Lock()
	defer saveNoticeMu.Unlock()
	if n := len(saveNotices); n > 0 && saveNotices[n-1].Text == t {
		saveNotices[n-1].At = time.Now()
		return
	}
	saveNotices = append(saveNotices, saveNotice{time.Now(), t, bad})
	if len(saveNotices) > 20 {
		saveNotices = saveNotices[len(saveNotices)-20:]
	}
}

func saveLock(path string) *sync.Mutex {
	saveLocksMu.Lock()
	defer saveLocksMu.Unlock()
	m := saveLocks[path]
	if m == nil {
		m = &sync.Mutex{}
		saveLocks[path] = m
	}
	return m
}

// writeSave: the whole file or, if anything fails, the one that was there. The folder is made when missing.
func writeSave(path string, b []byte) error {
	m := saveLock(path)
	m.Lock()
	defer m.Unlock()
	err := writeSynced(path, b)
	if err != nil {
		noteSave(true, "%s couldn't be written, the one before stays: %v", filepath.Base(path), err)
	}
	return err
}

func writeSynced(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = renameOver(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// renameOver: Windows refuses while anyone (a snapshot, an antivirus) has the old file open: tried for half a second.
func renameOver(from, to string) error {
	var err error
	for i := 0; i < 10; i++ {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return err
}

// goodSave: whole JSON. Zeros, a cut-off file and an empty one are not.
func goodSave(b []byte) bool { return len(bytes.TrimSpace(b)) > 0 && json.Valid(b) }

// readSave: os.ReadFile for the save chain's JSON files. A damaged one is kept aside (<name>.damaged-<time>) and the
// newest snapshot's copy is put back and returned. With no copy either: an error, as if the file wasn't there.
func readSave(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	for i := 0; i < 5 && err != nil && !errors.Is(err, fs.ErrNotExist); i++ {
		time.Sleep(50 * time.Millisecond)
		b, err = os.ReadFile(path)
	}
	if errors.Is(err, fs.ErrNotExist) || (err == nil && goodSave(b)) {
		return b, err
	}
	// zeros, cut off, or the disk can't give it back: all the same from here on
	name := filepath.Base(path)
	aside := setAside(path)
	good, from := snapshotCopy(path)
	if good == nil {
		noteSave(true, "%s was damaged (kept as %s) and no snapshot has it: it starts empty", name, aside)
		return nil, fmt.Errorf("%s is damaged: %w", name, fs.ErrNotExist)
	}
	noteSave(true, "%s was damaged (kept as %s): the copy from the snapshot of %s is used", name, aside, from.Format("2006-01-02 15:04"))
	_ = writeSave(path, good)
	return good, nil
}

// setAside: the damaged file under another name, never written over.
func setAside(path string) string {
	to := path + ".damaged-" + time.Now().Format("20060102-150405.000")
	if err := renameOver(path, to); err != nil {
		return "(it couldn't be renamed: " + err.Error() + ")"
	}
	return filepath.Base(to)
}
