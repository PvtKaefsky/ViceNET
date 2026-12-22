package main

import (
	"encoding/json"
	"testing"
)

func Test_DASH_7_whole_number_settings_are_rounded(t *testing.T) {
	in := map[string]json.RawMessage{}
	for k, v := range map[string]string{"gm_interval_s": "7.5", "keep_alive_max": "50", "port": "null", "hearing_radius": "7.5", "overhead_size": "0.025", "formation": `"column"`} {
		in[k] = json.RawMessage(v)
	}
	dashRoundWhole(in)
	for k, want := range map[string]string{"gm_interval_s": "8", "keep_alive_max": "50", "port": "null", "hearing_radius": "7.5", "overhead_size": "0.025", "formation": `"column"`} {
		if got := string(in[k]); got != want {
			t.Errorf("DASH-7: %s is %s, want %s", k, got, want)
		}
	}
}
