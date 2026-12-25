package main

import (
	"testing"
	"time"
)

func TestLocoReportsAndWait(t *testing.T) {
	id := "1234567890abcdef1234567890abcdef"
	onLoco([]byte(`{"t":"loco","id":"` + id + `","req":7,"owner":"approach","ev":"started","why":"","d":12,"type":1,"prio":50,"re":1,"x":1,"y":2,"z":3}`))
	if st := locoNow(id); st.State != "started" || st.Owner != "approach" || st.D != 12 {
		t.Fatalf("after start: %+v", st)
	}
	done := make(chan locoState, 1)
	go func() {
		st, ok := locoWait(id, 2*time.Second)
		if ok {
			done <- st
		}
	}()
	time.Sleep(50 * time.Millisecond)
	onLoco([]byte(`{"t":"loco","id":"` + id + `","req":7,"owner":"approach","ev":"recovery","why":"the route asked for again","d":9}`))
	onLoco([]byte(`{"t":"loco","id":"` + id + `","req":7,"owner":"approach","ev":"completed","why":"","d":2}`))
	select {
	case st := <-done:
		if st.State != "completed" || st.Recovery != 1 {
			t.Fatalf("waited: %+v", st)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("locoWait didn't wake")
	}
	if _, ok := locoWait(id, 50*time.Millisecond); ok {
		t.Fatal("locoWait should time out with no walk going")
	}
}
