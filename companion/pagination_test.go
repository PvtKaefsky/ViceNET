package main

import (
	"fmt"
	"net/http/httptest"
	"testing"
	"time"
)

// (2.4.6) paged properties: past the old 400, the right totals and page counts, filters combined, a stable order,
// only the page built in full; without paginate=true the whole array as before
func TestPropertyPagination246(t *testing.T) {
	worldTestReset(t)
	wrMu.Lock()
	for i := 0; i < 1250; i++ {
		typ := "commercial"
		if i%5 == 0 {
			typ = "residence"
		}
		id := fmt.Sprintf("prop_pg%05d", i)
		wr.Props[id] = &WRProperty{ID: id, Name: fmt.Sprintf("Paged Place %04d", i), Type: typ, District: map[bool]string{true: "Little Haiti", false: "Tequesta"}[i%2 == 0], X: float64(i), Y: 5, Source: "procedural", OwnerType: "individual", OwnershipSource: "procedural"}
	}
	wr.Props["prop_pg00007"].OwnerID = "player"
	saveWorldLocked()
	total := len(wr.Props)
	wrMu.Unlock()
	get := func(q string) map[string]any {
		r := httptest.NewRequest("GET", "/api/v1/properties?paginate=true&"+q, nil)
		pr, ok := parsePagination(r)
		if !ok {
			t.Fatal("paginate=true")
		}
		return paginatedProperties(r, pr)
	}
	start := time.Now()
	m := get("page=1&pageSize=50")
	if m["total"].(int) != total || m["totalPages"].(int) != (total+49)/50 || len(m["items"].([]map[string]any)) != 50 || !m["hasNext"].(bool) || m["hasPrevious"].(bool) {
		t.Fatalf("page 1: total %v pages %v", m["total"], m["totalPages"])
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("slow: %v", time.Since(start))
	}
	// past the old 400 limit, by search
	m = get("q=paged+place+1234")
	if m["total"].(int) != 1 {
		t.Fatalf("search beyond 400: %v", m["total"])
	}
	// combined: residential in Little Haiti (every 10th)
	m = get("kinds=residential&district=Little+Haiti&pageSize=200")
	if m["total"].(int) != 125 {
		t.Fatalf("combined filters: %v", m["total"])
	}
	for _, it := range m["items"].([]map[string]any) {
		if it["typeLabel"] != "Residential" {
			t.Fatalf("shown as Residential: %v", it["typeLabel"])
		}
	}
	m = get("owner=player")
	if m["total"].(int) != 1 {
		t.Fatalf("player-owned: %v", m["total"])
	}
	// a page size that isn't offered: 50
	m = get("pageSize=100000")
	if m["pageSize"].(int) != 50 {
		t.Fatal("no unlimited pages")
	}
	// stable: the same order every time, pages don't overlap
	a := get("page=2&sort=district")["items"].([]map[string]any)
	b := get("page=2&sort=district")["items"].([]map[string]any)
	c := get("page=3&sort=district")["items"].([]map[string]any)
	for i := range a {
		if a[i]["propertyId"] != b[i]["propertyId"] {
			t.Fatal("stable order")
		}
		for _, x := range c {
			if x["propertyId"] == a[i]["propertyId"] {
				t.Fatal("pages overlap")
			}
		}
	}
	// without paginate: the array, as before
	r := httptest.NewRequest("GET", "/api/v1/properties", nil)
	if _, ok := parsePagination(r); ok {
		t.Fatal("old requests aren't paged")
	}
}

// (2.4.6) the NPC list with 10,000 people: paged quickly, filters, select all matching
func TestNPCPagination246(t *testing.T) {
	worldEnsure() // the registry's own setup first (it names its people against everyone known)
	npcMu.Lock()
	old := npcs
	npcs = map[string]*NPC{}
	for i := 0; i < 10000; i++ {
		k := fmt.Sprintf("pgnpc%05d", i)
		npcs[k] = &NPC{Key: k, Name: fmt.Sprintf("Person %05d", i), Occupation: map[bool]string{true: "Manager", false: "Clerk"}[i%10 == 0], Male: i%2 == 0, LastSeen: time.Now().Add(-time.Duration(i) * time.Second)}
		if i%100 == 0 {
			npcs[k].VNID = fmt.Sprintf("vn-%05d", i)
		}
	}
	npcMu.Unlock()
	t.Cleanup(func() { npcMu.Lock(); npcs = old; npcMu.Unlock() })
	req := func(q string) map[string]any {
		r := httptest.NewRequest("GET", "/api/fw/npclist?paginate=true&"+q, nil)
		pr, _ := parsePagination(r)
		return paginatedNPCs(r, pr)
	}
	start := time.Now()
	m := req("page=3&pageSize=50&sort=name")
	if el := time.Since(start); el > 5*time.Second {
		t.Fatalf("10,000 NPCs took %v", el)
	}
	if m["total"].(int) != 10000 || len(m["items"].([]map[string]any)) != 50 {
		t.Fatalf("total %v", m["total"])
	}
	if m["items"].([]map[string]any)[0]["name"] != "Person 00100" {
		t.Fatalf("sorted by name, page 3: %v", m["items"].([]map[string]any)[0]["name"])
	}
	m = req("q=manager&f=persistent,male")
	if m["total"].(int) != 100 { // every 100th: persistent, a manager, a man
		t.Fatalf("combined: %v", m["total"])
	}
	k := req("q=manager&f=persistent&keysOnly=true")
	if k["total"].(int) != 100 || len(k["keys"].([]string)) != 100 {
		t.Fatalf("select all matching: %v", k["total"])
	}
	// the list rows are compact: no bio text, memories or conversations
	for key := range m["items"].([]map[string]any)[0] {
		if key == "Bio" || key == "Memories" || key == "conversation" {
			t.Fatalf("not compact: %s", key)
		}
	}
}
