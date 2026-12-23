package main

import "testing"

func TestStoryHomeAndHere(t *testing.T) {
	if !storyHomeName("Jason's House") || storyHomeName("Joe's Diner") {
		t.Fatal()
	}
	if !hereWords["my location"] {
		t.Fatal()
	}
}
