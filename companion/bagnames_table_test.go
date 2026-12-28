package main

import (
	"path/filepath"
	"sync"
	"testing"
)

// The shipped item table names what is commonly found in a bag.
func TestBagThingNamesFromTable(t *testing.T) {
	old, oldNames := baseDir, bagNames
	defer func() { baseDir = old; bagNames = oldNames }()
	baseDir, _ = filepath.Abs("..")
	bagNamesOnce = sync.Once{}
	for _, h := range []string{"961ede90", "c4068de5", "befb879f", "2344ad8c"} {
		if bagThingName(h) == "" {
			t.Errorf("%s: no name", h)
		}
	}
	bagNamesOnce = sync.Once{} // the next caller reads it again from its own baseDir
}
