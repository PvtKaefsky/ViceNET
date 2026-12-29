package main

import (
	"fmt"
	"strings"
	"testing"
)

func famPerson(key, name string, age int, bio string) NPC {
	n := &NPC{Key: "vn:" + key, VNID: key, Name: name, Age: age, Persistent: true, Bio: &Bio{Background: bio}}
	splitNameParts(n)
	npcMu.Lock()
	npcs[n.Key] = n
	npcMu.Unlock()
	return *n
}

func TestEveryoneHasFamily(t *testing.T) {
	questTestWorld(t)
	names := []string{}
	var l []NPC
	for i := 0; i < 200; i++ {
		l = append(l, famPerson(fmt.Sprintf("vn-81%03d", i), fmt.Sprintf("Tasha Thomas%c%c", 'a'+i%26, 'a'+i/26), 18+i%70, ""))
	}
	defer func() {
		npcMu.Lock()
		for _, n := range l {
			delete(npcs, n.Key)
		}
		npcMu.Unlock()
	}()
	ensureFamily(l)
	for _, n := range l {
		f := familyNamed(n)
		if len(f) < 3 {
			t.Fatalf("%s (%d) has %d relatives", n.Name, n.Age, len(f))
		}
		if n.Age >= 68 {
			for _, c := range f {
				if c.Relation == "mother" || c.Relation == "father" {
					t.Fatal("parents at", n.Age)
				}
			}
		} else if n.Age < 48 && (f[0].Relation != "mother" || f[1].Relation != "father" || f[0].Last != n.Last || f[0].Male) {
			t.Fatalf("%+v", f)
		}
	}
	if ensureFamily(l) != 0 {
		t.Fatal("once")
	}
	names = append(names, familyNote(l[0]))
	if a := strings.Join(names, ""); a != familyNote(l[0]) || !strings.Contains(a, "(mother)") {
		t.Fatal("the same names every time", a)
	}
	if b := strings.Join(bondNote(l[0].Key), "\n"); !strings.Contains(b, "Your family") {
		t.Fatal("in what they know", b)
	}
	if c := actorConnections(l[1]); len(c["notMetYet"].([]map[string]any)) < 3 {
		t.Fatal("on their page")
	}
}

func TestFamilyFollowsBioAndSisters(t *testing.T) {
	questTestWorld(t)
	o := famPerson("vn-82001", "Nina Orphan", 24, "An orphan raised by her aunt Rosa.")
	for _, c := range familyNamed(o) {
		if c.Relation == "mother" || c.Relation == "father" {
			t.Fatal("the bio says they're dead")
		}
	}
	if f := familyNamed(o); f[0].First != "Rosa" || f[0].Relation != "aunt" {
		t.Fatalf("the one the bio names: %+v", f)
	}
	a := famPerson("vn-82002", "Carla Mendoza", 25, "")
	b := famPerson("vn-82003", "Lucia Mendoza", 28, "")
	fa := familyNamed(a)
	if _, err := setBond(a, b, "sibling", "your sister", "", "test"); err != nil {
		t.Fatal(err)
	}
	fb := familyNamed(b)
	if fb[0].First != fa[0].First || fb[0].Relation != "mother" || fb[0].Same != fa[0].ID {
		t.Fatalf("sisters have one mother: %+v / %+v", fa[0], fb[0])
	}
	// renamed since: the family goes by the new name
	withNPC(a.Key, func(x *NPC) { x.Name = "Carla Vargas"; splitNameParts(x) })
	a = npcSnapshot(a.Key)
	if f := familyNamed(a); f[0].Last != "Vargas" || f[0].Role != "Carla Vargas's mother" {
		t.Fatalf("%+v", f[0])
	}
	npcMu.Lock()
	for _, k := range []string{o.Key, a.Key, b.Key} {
		delete(npcs, k)
	}
	npcMu.Unlock()
}
