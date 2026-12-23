package main

import (
	"encoding/json"
	"math"
	"reflect"
	"strconv"
	"strings"
)

// dashRoundWhole rounds each number in a settings request to the nearest whole one where the setting it names is an integer.
func dashRoundWhole(in map[string]json.RawMessage) {
	t := reflect.TypeOf(Config{})
	for i := 0; i < t.NumField(); i++ {
		if t.Field(i).Type.Kind() != reflect.Int {
			continue
		}
		key, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		var v float64
		if raw, ok := in[key]; ok && string(raw) != "null" && json.Unmarshal(raw, &v) == nil {
			in[key] = json.RawMessage(strconv.FormatFloat(math.Round(v), 'f', 0, 64))
		}
	}
}

// dashDrop removes a setting from a settings request in every letter case the JSON decoder accepts for it.
func dashDrop(in map[string]json.RawMessage, key string) {
	for k := range in {
		if strings.EqualFold(k, key) {
			delete(in, k)
		}
	}
}
