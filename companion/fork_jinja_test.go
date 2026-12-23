package main

import (
	"encoding/json"
	"reflect"
	"sync"
	"testing"
)

func Test_ENG_9_RenderedWhileStreamed(t *testing.T) {
	data := func() map[string]any {
		return map[string]any{"n": float64(42), "list": []any{float64(1), map[string]any{"deep": float64(2)}}, "nil": map[string]any(nil)}
	}
	e := Event{Type: "eng", Data: data()}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for range 200 {
			if _, err := json.Marshal(e.public()); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	for range 200 {
		out, err := renderString("eng", "{{ event_json.n }} {{ event.data.list[1].deep }}", triggerVars(e))
		if err != nil || out != "42 2" {
			t.Errorf("rendered %q, %v", out, err)
			break
		}
	}
	wg.Wait()
	if !reflect.DeepEqual(e.Data, data()) {
		t.Errorf("the event's data changed: %#v", e.Data)
	}
}
