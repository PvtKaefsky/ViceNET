package main

import (
	"encoding/json"
	"strings"
)

// dashDropMasked removes the DevBridge token from a settings request where it is still masked, as GET /api/settings shows it.
func dashDropMasked(in map[string]json.RawMessage) {
	for k, raw := range in {
		var v string
		if strings.EqualFold(k, "dev_bridge_token") && json.Unmarshal(raw, &v) == nil && isMasked(v) {
			delete(in, k)
		}
	}
}
