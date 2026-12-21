package main

import "testing"

func TestBodyItemsAndMissing(t *testing.T) {
	items := []string{"44E21C90AAAA0001", "7374B376BBBB0002", "44E21C90CCCC0003"}
	clothes := []string{"44E21C90CCCC0003"}
	b := bodyItems(items, clothes)
	if len(b) != 2 || b[0] != "44E21C90AAAA0001" || b[1] != "7374B376BBBB0002" {
		t.Fatalf("bodyItems: %v", b)
	}
	now := []string{"44E21C90AAAA0001", "44E21C90DDDD0004", "44E21C90CCCC0003"}
	m := bodyMissing(b, now)
	if len(m) != 1 || m[0] != "7374B376BBBB0002" {
		t.Fatalf("bodyMissing: %v", m)
	}
}
