package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func Test_ENG_14_DevBridgeToken(t *testing.T) {
	engConfig(t)
	const stored = "dev-bridge-secret-1"
	updateConfig(func(c *Config) { c.DevBridgeToken, c.Volume = stored, 0.5 })
	mux := http.NewServeMux()
	api(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/settings", nil))
	var shown struct {
		Token json.RawMessage `json:"dev_bridge_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &shown); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rec.Body.String(), stored) || string(shown.Token) != `"••••et-1"` {
		t.Errorf("the token is shown as %s", shown.Token)
	}
	mods := http.NewServeMux()
	apiV1(mods)
	for _, path := range []string{"/api/v1/config", "/api/v1/config?key=dev_bridge_token"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", path, nil)
		req.Host = "127.0.0.1"
		mods.ServeHTTP(rec, req)
		if rec.Code != 200 || strings.Contains(rec.Body.String(), stored) {
			t.Errorf("%s: HTTP %d, the token is in clear", path, rec.Code)
		}
	}
	for _, tc := range []struct{ body, want string }{
		{`{"dev_bridge_token":"••••et-1","volume":1}`, stored},
		{`{"Dev_Bridge_Token":"\u2022\u2022\u2022\u2022et-1"}`, stored},
		{`{"dev_bridge_token":"new-token"}`, "new-token"},
		{`{"dev_bridge_token":""}`, ""},
	} {
		if rec := dashPost(api, "/api/settings", tc.body); rec.Code != 200 || C().DevBridgeToken != tc.want || C().Volume != 1 {
			t.Errorf("%s: HTTP %d, token %q, volume %v", tc.body, rec.Code, C().DevBridgeToken, C().Volume)
		}
	}
}
