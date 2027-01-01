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
	"time"
)

type storeFailure struct {
	data []byte
	why  string
}

var (
	storeSaveMu  sync.Mutex
	storeMu      sync.Mutex
	storeUnsaved = map[string]*storeFailure{}
	storeUnkept  = map[string]bool{}
)

// storeRead returns the bytes a failed save still holds for a store file, or else what readSave gives for it. A file
// that holds something else afterwards is moved before the next write of path.
func storeRead(path string) ([]byte, error) {
	storeMu.Lock()
	defer storeMu.Unlock()
	if f := storeUnsaved[path]; f != nil {
		return f.data, nil
	}
	b, err := readSave(path)
	if now, e := os.ReadFile(path); !errors.Is(e, fs.ErrNotExist) && (e != nil || err != nil || !bytes.Equal(now, b)) {
		storeUnkept[path] = true
	}
	return b, err
}

// storeAside sets the file at path aside and returns the name readers see in the notice. A file that could not be moved
// is moved before the next write of path.
func storeAside(path string) string {
	name := setAside(path)
	if _, err := os.Lstat(path); err == nil {
		storeMu.Lock()
		defer storeMu.Unlock()
		storeUnkept[path] = true
	}
	return name
}

// storeDecode reports whether b, read from path, was decoded into v. Where only the type of some value is wrong, the
// rest is decoded, the file stays in place and a copy is kept. Any other file that does not decode is set aside.
func storeDecode(path string, b []byte, v any) bool {
	err := json.Unmarshal(b, v)
	if err == nil {
		return true
	}
	name := filepath.Base(path)
	var wrongType *json.UnmarshalTypeError
	if !errors.As(err, &wrongType) {
		noteSave(true, "%s can't be read (%v): kept as %s", name, err, storeAside(path))
		return false
	}
	kept, kerr := storeKeepCopy(path, b)
	if kerr != nil {
		noteSave(true, "%s has a value that can't be read (%v) and can't be copied (%v): kept as %s", name, err, kerr, storeAside(path))
		return true
	}
	noteSave(true, "%s has a value that can't be read (%v): the rest is loaded, a copy is kept as %s", name, err, kept)
	return true
}

// storeLoad is storeRead and storeDecode in one: false where v got nothing from the file.
func storeLoad(path string, v any) bool {
	b, err := storeRead(path)
	return err == nil && storeDecode(path, b, v)
}

// storeCopies returns the files kept beside path under a .damaged- name.
func storeCopies(path string) []string {
	entries, _ := os.ReadDir(filepath.Dir(path))
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), filepath.Base(path)+".damaged-") {
			out = append(out, filepath.Join(filepath.Dir(path), e.Name()))
		}
	}
	return out
}

// storeKeepCopy keeps b beside path under a .damaged- name, once: a copy that already holds b is reused. It returns
// the copy's file name.
func storeKeepCopy(path string, b []byte) (string, error) {
	for _, f := range storeCopies(path) {
		if old, err := os.ReadFile(f); err == nil && bytes.Equal(old, b) {
			return filepath.Base(f), nil
		}
	}
	to := path + ".damaged-" + time.Now().Format("20060102-150405.000")
	return filepath.Base(to), writeSave(to, b)
}

// storeWrite replaces the store file at path with b, or logs why it could not and returns the error. err is the one of
// the marshalling that made b. Bytes that could not be written are kept and tried again with every later storeWrite.
func storeWrite(path string, b []byte, err error) error {
	if err != nil {
		logf("store: %s not saved: %v", path, err)
		return err
	}
	storeMu.Lock()
	defer storeMu.Unlock()
	f := storeUnsaved[path]
	if f == nil {
		f = &storeFailure{}
		storeUnsaved[path] = f
	}
	f.data = b
	var failed error
	for p, u := range storeUnsaved {
		err := storePut(p, u.data)
		if err == nil {
			delete(storeUnsaved, p)
			continue
		}
		if err.Error() != u.why {
			u.why = err.Error()
			logf("store: %s not saved, will be tried again: %v", p, err)
			noteSave(true, "%s couldn't be written, it is tried again: %v", filepath.Base(p), err)
		}
		if p == path {
			failed = err
		}
	}
	return failed
}

// storePut writes b to path. A file there that is damaged, or was not moved when it was set aside, is moved first and
// is not written over where it cannot be.
func storePut(path string, b []byte) error {
	old, err := os.ReadFile(path)
	if err == nil && bytes.Equal(old, b) {
		return nil
	}
	missing := errors.Is(err, fs.ErrNotExist)
	if storeUnkept[path] || !missing && (err != nil || !goodSave(old)) {
		to := path + ".damaged-" + time.Now().Format("20060102-150405.000")
		if err := renameOver(path, to); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		delete(storeUnkept, path)
	}
	m := saveLock(path)
	m.Lock()
	defer m.Unlock()
	return writeSynced(path, b)
}

func (f *knowledgeFileT) UnmarshalJSON(b []byte) error {
	if bytes.HasPrefix(b, []byte("[")) {
		return json.Unmarshal(b, &f.Entries)
	}
	type plain knowledgeFileT
	return json.Unmarshal(b, (*plain)(f))
}
