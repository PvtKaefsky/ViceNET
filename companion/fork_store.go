package main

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

type storeFailure struct {
	data []byte
	why  string
}

var (
	storeSaveMu  sync.Mutex
	storeMu      sync.Mutex
	storeUnsaved = map[string]*storeFailure{}
	storeDamaged = map[string]bool{}
)

// storeRead returns the bytes of a store file, or those a failed save still holds for it. A file that exists and
// cannot be read is tried again for a second, then set aside.
func storeRead(path string) ([]byte, error) {
	storeMu.Lock()
	defer storeMu.Unlock()
	if f := storeUnsaved[path]; f != nil {
		return f.data, nil
	}
	b, err := os.ReadFile(path)
	for i := 0; i < 10 && err != nil && !errors.Is(err, fs.ErrNotExist); i++ {
		time.Sleep(100 * time.Millisecond)
		b, err = os.ReadFile(path)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		storeSetAside(path, err)
	}
	return b, err
}

// storeDecode reports whether b, read from path, was decoded into v. A damaged file is set aside. Where only the type
// of some value is wrong, the rest is decoded and the file stays in place, with a copy set aside.
func storeDecode(path string, b []byte, v any) bool {
	err := json.Unmarshal(b, v)
	if err == nil {
		return true
	}
	storeMu.Lock()
	defer storeMu.Unlock()
	var wrongType *json.UnmarshalTypeError
	if !errors.As(err, &wrongType) {
		storeSetAside(path, err)
		return false
	}
	bad, kerr := storeBadName(path, b)
	if kerr == nil {
		kerr = storePut(bad, b)
	}
	if kerr != nil {
		storeDamaged[path] = true
		storeTell("store: %s has a value that can't be read (%v) and can't be copied: %v", path, err, kerr)
		return true
	}
	storeTell("store: %s has a value that can't be read (%v): the rest is loaded, a copy is in %s", path, err, bad)
	return true
}

// storeLoad is storeRead and storeDecode in one: false where v got nothing from the file.
func storeLoad(path string, v any) bool {
	b, err := storeRead(path)
	return err == nil && storeDecode(path, b, v)
}

func storeSetAside(path string, why error) {
	storeDamaged[path] = true
	if err := storeMoveDamaged(path); err != nil {
		storeTell("store: %s can't be read (%v) and can't be kept aside: %v", path, why, err)
		return
	}
	storeTell("store: %s can't be read (%v): kept beside it with .bad in its name", path, why)
}

// storeTell writes a line to the log and to the Live Feed.
func storeTell(format string, a ...any) {
	line := fmt.Sprintf(format, a...)
	logf("%s", line)
	publish("system", "", line, nil)
}

// storeBadName returns the first .bad name of path that is free or already holds b.
func storeBadName(path string, b []byte) (string, error) {
	bad := path + ".bad"
	for i := 2; ; i++ {
		if _, err := os.Lstat(bad); errors.Is(err, fs.ErrNotExist) {
			return bad, nil
		} else if err != nil {
			return "", err
		}
		if old, err := os.ReadFile(bad); b != nil && err == nil && bytes.Equal(old, b) {
			return bad, nil
		}
		bad = fmt.Sprintf("%s.bad-%d", path, i)
	}
}

func storeMoveDamaged(path string) error {
	bad, err := storeBadName(path, nil)
	if err != nil {
		return err
	}
	if err := os.Rename(path, bad); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	delete(storeDamaged, path)
	return nil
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
		}
		if p == path {
			failed = err
		}
	}
	return failed
}

func storePut(path string, b []byte) error {
	if storeDamaged[path] {
		if err := storeMoveDamaged(path); err != nil {
			return err
		}
	}
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, b) {
		return nil
	}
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
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

func (f *knowledgeFileT) UnmarshalJSON(b []byte) error {
	if bytes.HasPrefix(b, []byte("[")) {
		return json.Unmarshal(b, &f.Entries)
	}
	type plain knowledgeFileT
	return json.Unmarshal(b, (*plain)(f))
}

// chainStoreLocks are held together while the save chain changes, so that no store writes one chain's data to
// another's file.
var chainStoreLocks = []*sync.Mutex{&persistMu, &storeSaveMu, &phoneMu, &staffMu, &hrtMu, &svMu, &muMu, &agMu, &givenMu, &questMu}

func lockChainStores() {
	for {
		n := 0
		for n < len(chainStoreLocks) && chainStoreLocks[n].TryLock() {
			n++
		}
		if n == len(chainStoreLocks) {
			return
		}
		for _, mu := range chainStoreLocks[:n] {
			mu.Unlock()
		}
		time.Sleep(time.Millisecond)
	}
}

func saveChainStoresLocked() {
	savePhoneLocked()
	saveQuestsLocked()
	if staffOK {
		saveStaffLocked()
	}
	if hrtLoaded {
		hrtSave()
	}
	if svLoaded {
		svSave()
	}
	if muLoaded {
		muSaveLocked()
	}
}

func loadChainStoresLocked() {
	loadPhoneLocked()
	loadQuestsLocked()
	staff, staffOK = staffStore{Employees: map[string]*Employee{}, Roles: map[string]*StaffRole{}, Ledgers: map[string]*Ledger{}}, false
	loadStaffLocked()
	hrt = hrtState{Pairs: map[string]*hrtPair{}, Seen: map[string]int{}, Items: map[string]int{}, Dates: map[string]float64{}, DateDay: map[string]string{}, Checked: map[string]bool{}}
	hrtCheated, hrtLoaded = map[string]bool{}, false
	hrtLoad()
	svDebts, svBonds, svBucked, svLog, svLoaded = map[string]*svDebt{}, map[string]*svBond{}, map[string]int{}, nil, false
	svLoad()
	muList, muNextID, muLoaded = nil, 1, false
	muLoad()
	agCarry, agOpen, agQueue, agBuried, agBuriedLoad = map[string]agTopic{}, nil, nil, nil, false
	agLoadBuried()
}
