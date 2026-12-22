package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func Test_STORE_17_StrangersDropOut(t *testing.T) {
	withChain(t, "store17")
	putFile(t, npcStorePath(), `{"vn:vn-0001":{"key":"vn:vn-0001","vn_id":"vn-0001","name":"Ana","persistent":true},"vn:vn-0002":{"key":"vn:vn-0002","vn_id":"vn-0002","name":"Bo","persistent":true}}`)
	file := `{"gone|lost":{"a":"gone","b":"lost"},"player|vn:vn-0001":{"a":"player","b":"vn:vn-0001"},"vn:vn-0001|vn:vn-0002":{"a":"vn:vn-0001","b":"vn:vn-0002"}}`
	putFile(t, relFile(), file)
	loadNPCStore()
	loadRelations()
	saveRelations()
	got := readFile(t, relFile())
	if strings.Contains(got, "gone") || !strings.Contains(got, `"player|vn:vn-0001"`) || !strings.Contains(got, `"vn:vn-0001|vn:vn-0002"`) {
		t.Errorf("saved %s", got)
	}
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(relFile(), old, old); err != nil {
		t.Fatal(err)
	}
	saveRelations()
	if st, err := os.Stat(relFile()); err != nil || !st.ModTime().Equal(old) {
		t.Error("written again with no change")
	}
	putFile(t, relFile(), file)
	putFile(t, npcStorePath(), `{"vn:vn-0001":`)
	npcMu.Lock()
	npcs = map[string]*NPC{}
	npcMu.Unlock()
	loadNPCStore()
	loadRelations()
	if len(rels) != 3 {
		t.Errorf("%d relations left after npcs.json was damaged, want 3", len(rels))
	}
	_ = os.Remove(npcStorePath() + ".bad")
	putFile(t, npcStorePath(), "{}")
	locked(&storeMu, func() { storeDamaged[npcStorePath()] = true })()
	loadRelations()
	locked(&storeMu, func() { delete(storeDamaged, npcStorePath()) })()
	if len(rels) != 3 {
		t.Errorf("%d relations left while npcs.json can't be read, want 3", len(rels))
	}
}
