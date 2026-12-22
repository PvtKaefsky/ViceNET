package main

import (
	"fmt"
	"net/http"
	"testing"
)

func trtAnswer(w http.ResponseWriter) {
	fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"{\"greedy\":33,\"talkative\":33}"},"finish_reason":"stop"}]}`)
}

func trtPerson(t *testing.T) {
	t.Helper()
	withChain(t, "traits")
	addPerson(&NPC{Key: "pc:t1", Name: "Ana Ruiz", Persistent: true, Bio: &Bio{Summary: "A bartender."}, TraitVals: map[string]int{"greedy": 5, "talkative": 5}, TraitsByHand: true})
}

func Test_DASH_60_a_trait_moved_during_the_rewrite_stays(t *testing.T) {
	trtPerson(t)
	withAI(t, func(w http.ResponseWriter, r *http.Request) {
		if rec := dashPost(traitsAPI, "/api/fw/npc/pc:t1/traits", `{"values":{"greedy":-70}}`); rec.Code != 200 {
			t.Errorf("DASH-60: moving a trait answers HTTP %d", rec.Code)
		}
		trtAnswer(w)
	})
	vals := writeTraits("pc:t1", false)
	n := npcSnapshot("pc:t1")
	if n.TraitVals["greedy"] != -70 || n.TraitVals["talkative"] != 33 || !n.TraitsByHand || vals["greedy"] != -70 {
		t.Errorf("DASH-60: greedy %d, talkative %d, by hand %v", n.TraitVals["greedy"], n.TraitVals["talkative"], n.TraitsByHand)
	}
}

func Test_DASH_60_a_trait_moved_before_the_first_automatic_write_stays(t *testing.T) {
	trtPerson(t)
	withAI(t, func(w http.ResponseWriter, r *http.Request) { trtAnswer(w) })
	writeTraits("pc:t1", true)
	if n := npcSnapshot("pc:t1"); n.TraitVals["greedy"] != 5 || !n.TraitsByHand {
		t.Errorf("DASH-60: greedy %d, by hand %v", n.TraitVals["greedy"], n.TraitsByHand)
	}
}

func Test_DASH_65_traits_are_written_with_the_key_of_the_role_that_writes_them(t *testing.T) {
	trtPerson(t)
	withAI(t, func(w http.ResponseWriter, r *http.Request) { trtAnswer(w) })
	updateConfig(func(c *Config) {
		c.Roles["meta"] = Role{Provider: "groq", Models: []ModelParam{{"m", 0}}}
	})
	if roleUsable("meta") {
		t.Fatal("DASH-65: the role meta has a key")
	}
	if vals := writeTraits("pc:t1", false); vals["greedy"] != 33 {
		t.Errorf("DASH-65: greedy is %d, want the AI's 33", vals["greedy"])
	}
}
