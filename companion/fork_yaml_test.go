package main

import (
	"reflect"
	"testing"
	"time"
)

func Test_ENG_10_WrongCharacterInAList(t *testing.T) {
	for _, src := range []string{"tags: [foo: bar]", "tags: [a}]", "tags: {a b: ]", "tags: [[}]]", "tags: {]}"} {
		done := make(chan error, 1)
		go func() {
			_, err := yamlParse(src)
			done <- err
		}()
		select {
		case err := <-done:
			if err == nil {
				t.Errorf("%s: no error", src)
			}
		case <-time.After(time.Second):
			t.Fatalf("%s: still running", src)
		}
	}
	v, err := yamlParse("tags: [a, {b: c, d: [e]}, , 'f']")
	want := map[string]any{"tags": []any{"a", map[string]any{"b": "c", "d": []any{"e"}}, "", "f"}}
	if err != nil || !reflect.DeepEqual(v, want) {
		t.Errorf("a valid list: %#v, %v", v, err)
	}
}
