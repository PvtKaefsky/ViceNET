package main

import (
	"path/filepath"
	"testing"
)

// The extra names: every firearm is a gun, every other weapon has its name and is never taken for a gun.
func TestMoreWeaponNames(t *testing.T) {
	old := baseDir
	baseDir, _ = filepath.Abs("..")
	loadRuntimeData()
	baseDir = old // only the names come from there: nothing of the test is written there
	addMoreGuns() // another test may have loaded the data first, from a folder without it
	for h, n := range moreGuns {
		if weaponName(h) == "" || !isGunHash(h) {
			t.Errorf("%08X %s: name %q, a gun %v", h, n, weaponName(h), isGunHash(h))
		}
	}
	for h, n := range moreArms {
		if weaponName(h) == "" || isGunHash(h) {
			t.Errorf("%08X %s: name %q, a gun %v", h, n, weaponName(h), isGunHash(h))
		}
	}
}
