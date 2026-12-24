package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func Test_COPY_1_OldBodyLeavesNearAStoryCharacter(t *testing.T) {
	old, story := testPed("a7", 3), testPed("b7", 5)
	story.Prot = true
	fresh := old
	fresh.ID = strings.Repeat("c7", 16)
	peds := []Ped{old, story}
	s := snap(peds...)
	observeNPCs(s)
	withNPC(old.ID, func(n *NPC) {
		n.ModelKey, n.OutfitMK, n.Outfit = old.MK, old.MK, strings.Repeat("d", 24)
	})
	uiConnected(t)
	prev := currentWorld()
	setWorld(s)
	worldMu.Lock()
	lastGTMove = time.Now()
	worldMu.Unlock()

	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(200 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				worldMu.Lock()
				lastSnapAt, lastGTMove = time.Now(), time.Now()
				worldMu.Unlock()
			case c := <-cmdCh:
				f := strings.Split(c, "\t")
				peds = slices.Clone(peds)
				switch {
				case f[0] == "SPAWN":
					peds = append(peds, fresh)
					setWorld(snap(peds...))
					deliverReply(f[1], []byte(`{"ok":true,"id":"`+fresh.ID+`"}`))
				case f[0] == "ACT" && f[1] == "despawn":
					if i := slices.IndexFunc(peds, func(p Ped) bool { return p.ID == f[2] }); i >= 0 {
						peds[i].Prot = true
					}
					setWorld(snap(peds...))
				case f[0] == "ACT" && f[1] == "despawn_hard":
					peds = slices.DeleteFunc(peds, func(p Ped) bool { return p.ID == f[2] })
					setWorld(snap(peds...))
				case len(f) > 1:
					deliverReply(f[1], []byte("{}"))
				}
			}
		}
	}()
	t.Cleanup(func() {
		close(stop)
		<-done
		setWorld(prev)
		respawnLast.Delete(npcSnapshot(fresh.ID).Key)
	})

	if err := respawnOwnLook(old.ID); err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, p := range currentWorld().Peds {
		left = append(left, p.ID)
	}
	if want := []string{story.ID, fresh.ID}; !slices.Equal(left, want) {
		t.Errorf("the game lists %q, want the story character and the fresh copy %q", left, want)
	}
}
