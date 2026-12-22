package main

import (
	"net/http"
	"strconv"
	"strings"
)

func forkWebGuard(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		port := strconv.FormatInt(portInUse.Load(), 10)
		if r.Host != "localhost:"+port && r.Host != "127.0.0.1:"+port {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if origins, ok := r.Header["Origin"]; ok {
				o := origins[0]
				if len(origins) != 1 || (o != "http://localhost:"+port && o != "http://127.0.0.1:"+port && o != "http://localhost") {
					http.Error(w, "forbidden origin", http.StatusForbidden)
					return
				}
			}
		}
		if m := r.Header.Get("X-ViceNet-Mod"); m != "" && strings.HasPrefix(r.URL.Path, "/api/v1/") {
			touchMod(m)
		}
		h.ServeHTTP(w, r)
	})
}
