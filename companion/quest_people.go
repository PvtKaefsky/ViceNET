package main

// (2.2.11) New people for a mission's parts. "Pay the tuition" doesn't need Vanessa's friend standing at the
// college: the bursar is someone new. IntelEngine can add "new_people" (name, gender, role, a line about them);
// each becomes a persistent person with a ViceNet ID and the look of an ordinary person ViceNet has seen in the
// game (an ambient model of that gender: never a story character, an employee or someone already kept). The
// steps name them as "new:<key>"; the mission's presence brings them to their step's place like anyone else.
// If the job isn't used after all, they're dropped again.

import (
	"fmt"
	"math"
	"math/rand"
	"regexp"
	"strings"
	"time"
)

type intelNewPerson struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Gender string `json:"gender"` // man | woman
	Role   string `json:"role"`   // what they are in the story ("the bursar at the college")
	About  string `json:"about"`  // one line about them
}

var newRefRe = regexp.MustCompile(`^new:([A-Za-z0-9_\-]+)$`)

// ambientLook: an ordinary person's model of that gender, from the people ViceNet has seen.
func ambientLook(male bool, near [2]float64, local bool) (mk, model string, ok bool) {
	var pool, nearPool []NPC
	for _, x := range allNPCs() {
		if x.ModelKey == "" || strings.Trim(x.ModelKey, "0") == "" || x.Male != male || x.Police || x.Deceased || x.Persistent || x.VNID != "" {
			continue
		}
		if x.GameName != "" || x.PCHash != "" || nonAmbientModel(x.ModelName) || !strings.HasPrefix(strings.ToLower(x.ModelName), "a_") {
			continue // story characters and special models: never a copy of one
		}
		pool = append(pool, x)
		if local && (x.LastPos[0] != 0 || x.LastPos[1] != 0) && math.Hypot(x.LastPos[0]-near[0], x.LastPos[1]-near[1]) < 250 {
			nearPool = append(nearPool, x)
		}
	}
	if len(nearPool) > 0 {
		pool = nearPool
	}
	if len(pool) == 0 {
		return "", "", false
	}
	x := pool[rand.Intn(len(pool))]
	return x.ModelKey, x.ModelName, true
}

// newMissionPerson: a persistent person made for a mission's part.
func newMissionPerson(p intelNewPerson, why string) (string, error) {
	name := strings.Join(strings.Fields(stripVNIDs(p.Name)), " ")
	if name == "" || len(name) > 40 {
		return "", fmt.Errorf("new person %q needs a plain name", p.Key)
	}
	if taken := takenNames(); taken[strings.ToLower(name)] {
		return "", fmt.Errorf("new person %q: %s is someone who already exists: pick another name", p.Key, name)
	}
	male := strings.HasPrefix(strings.ToLower(strings.TrimSpace(p.Gender)), "m")
	if m, known := nameSex(name); known && m != male { // (2.2.51) the name decides: it's what everyone says
		male = m
	}
	mk, model, ok := ambientLook(male, [2]float64{}, false)
	if !ok {
		return "", fmt.Errorf("new person %q: no ordinary look of that gender seen in the game yet", p.Key)
	}
	chainMu.Lock()
	if chainState.Next < 1 {
		chainState.Next = 1
	}
	vn := fmt.Sprintf("vn-%04d", chainState.Next)
	chainState.Next++
	chainMu.Unlock()
	saveChainState()
	key := "vn:" + vn
	n := &NPC{Key: key, VNID: vn, Name: name, First: strings.Fields(name)[0], KeepFirst: true, Male: male,
		Occupation: strings.TrimSpace(p.Role), ModelKey: mk, ModelName: model, Persistent: true, PersistedAt: time.Now(),
		PersistReason: "made for a mission: " + why, LastSeen: time.Now()}
	splitNameParts(n) // (2.2.14) First and Last both: "Marlon Duval" stayed "Marlon" (only the first name was set)
	n.First, n.KeepFirst = strings.Fields(name)[0], true
	n.GameLabel = gameLabel(n)
	npcMu.Lock()
	npcs[key] = n
	npcMu.Unlock()
	if a := strings.TrimSpace(p.About); a != "" {
		addMemory(key, "About you: "+a)
	}
	if r := strings.TrimSpace(p.Role); r != "" {
		addMemory(key, "You are "+r+".")
	}
	go saveNPCStore()
	docWrite("quests", fmt.Sprintf("new person for a mission: %s (%s), %s", name, vn, p.Role))
	return vn, nil
}

// dropMissionPeople: the job wasn't used: the people made for it go again (only if nothing else happened to them).
func dropMissionPeople(vns []string) {
	if len(vns) == 0 {
		return
	}
	npcMu.Lock()
	for _, vn := range vns {
		k := "vn:" + vn
		if n := npcs[k]; n != nil && n.ID == "" && strings.HasPrefix(n.PersistReason, "made for a mission") {
			delete(npcs, k)
		}
	}
	npcMu.Unlock()
	go saveNPCStore()
	gcUnratify(vns) // (2.2.59)
}

// intelMakePeople: creates the quest's new people and puts their IDs where the steps said new:<key>.
// (2.2.59) Everywhere: a step's list of people too ("participantIds": ["vn-0498", "new:phil"]), the quest's
// people and the hangout's participants (the swap only looked at single values, so Phil was made and the
// outing failed with "new:phil isn't a person ViceNet keeps"). A new:<key> the answer used but didn't describe in
// new_people is made up from the key (a first name, a last name, the job's words for the role), not refused.
func intelMakePeople(q *Quest, people []intelNewPerson) error {
	declared := map[string]bool{}
	for _, p := range people {
		declared[strings.TrimSpace(p.Key)] = true
	}
	// new:<key> used but not described: made up
	var missing []string
	questActorRefs(q, func(get func() any, _ func(any)) {
		forNewRefs(get(), func(k string) {
			if !declared[k] && !containsStr(missing, k) {
				missing = append(missing, k)
			}
		})
	})
	for _, k := range missing {
		people = append(people, madeUpNewPerson(q, k))
		declared[k] = true
	}
	if len(people) == 0 {
		return nil
	}
	if len(people) > 5 { // (2.2.61) a hangout's group can be up to 5
		return fmt.Errorf("at most 5 new_people")
	}
	ids := map[string]string{}
	for _, p := range people {
		k := strings.TrimSpace(p.Key)
		if k == "" || ids[k] != "" {
			dropMissionPeople(q.NewPeople)
			q.NewPeople = nil
			return fmt.Errorf("each new person needs its own key")
		}
		vn, err := newMissionPerson(p, q.Title)
		if err != nil {
			dropMissionPeople(q.NewPeople)
			q.NewPeople = nil
			return err
		}
		ids[k] = vn
		q.NewPeople = append(q.NewPeople, vn)
	}
	q.newRefs = ids
	questActorRefs(q, func(get func() any, set func(any)) { set(swapNewRefs(ids, get())) })
	return nil
}

// forNewRefs: each new:<key> in a value (a string or a list of them).
func forNewRefs(v any, f func(key string)) {
	switch t := v.(type) {
	case string:
		if m := newRefRe.FindStringSubmatch(strings.TrimSpace(t)); m != nil {
			f(m[1])
		}
	case []any:
		for _, x := range t {
			forNewRefs(x, f)
		}
	case []string:
		for _, x := range t {
			forNewRefs(x, f)
		}
	}
}

// swapNewRefs: new:<key> -> the person's ViceNet ID, in a string or a list.
func swapNewRefs(ids map[string]string, v any) any {
	switch t := v.(type) {
	case string:
		if m := newRefRe.FindStringSubmatch(strings.TrimSpace(t)); m != nil {
			if id := ids[m[1]]; id != "" {
				return id
			}
		}
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = swapNewRefs(ids, x)
		}
		return out
	case []string:
		out := make([]string, len(t))
		for i, x := range t {
			out[i], _ = swapNewRefs(ids, x).(string)
		}
		return out
	}
	return v
}

// madeUpNewPerson (2.2.59): someone a step named as new:<key> without describing: the key's first name (a role
// word like "bursar" gets a first name of its own), a last name, and what the job's words say about them.
func madeUpNewPerson(q *Quest, key string) intelNewPerson {
	r := hashStr("newref|" + q.Title + "|" + key)
	first := ""
	male := r&1 == 0
	if k := strings.ToLower(strings.Trim(key, "_- 0123456789")); k != "" {
		c := strings.ToUpper(k[:1]) + k[1:]
		if m, known := nameSex(c); known {
			first, male = c, m
		}
	}
	if first == "" {
		first = pickFirstName(r, male, 0, 0, "")
	}
	taken := takenNames()
	name := ""
	for i := uint32(0); i < 20; i++ {
		name = first + " " + pickLastName(r+i*7919, 0, 0, "")
		if !taken[strings.ToLower(name)] {
			break
		}
	}
	sex := "woman"
	if male {
		sex = "man"
	}
	role := ""
	for _, o := range q.Objectives {
		if o != nil && strings.Contains(strings.ToLower(o.Description), strings.ToLower(first)) {
			role = o.Description
			break
		}
	}
	if role == "" {
		role = "someone in " + firstNonEmpty(q.Title, "the plan")
	}
	return intelNewPerson{Key: key, Name: name, Gender: sex, Role: role}
}
