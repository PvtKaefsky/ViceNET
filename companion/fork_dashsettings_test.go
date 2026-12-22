package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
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

func dashPost(routes func(*http.ServeMux), path, body string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	routes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", path, strings.NewReader(body)))
	return rec
}

func Test_DASH_59_settings_request_with_a_value_it_may_not_change(t *testing.T) {
	engConfig(t)
	updateConfig(func(c *Config) { c.ElevenLabsKey, c.HearingRadius, c.Volume = "stored", 45, 0.5 })
	if rec := dashPost(api, "/api/settings", `{"ElevenLabs_Key":"typed","volume":1}`); rec.Code != 200 || C().ElevenLabsKey != "stored" || C().Volume != 1 {
		t.Errorf("DASH-59: HTTP %d, key %q, volume %v", rec.Code, C().ElevenLabsKey, C().Volume)
	}
	if rec := dashPost(api, "/api/settings", `{"hearing_radius":30,"volume":"loud"}`); rec.Code != 400 || C().HearingRadius != 45 || C().Volume != 1 {
		t.Errorf("DASH-59: HTTP %d, hearing radius %v, volume %v", rec.Code, C().HearingRadius, C().Volume)
	}
}
