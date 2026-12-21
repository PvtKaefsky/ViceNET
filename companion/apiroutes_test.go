package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAPIRoutesRegister(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatal("route conflict:", r)
		}
	}()
	apiV1(http.NewServeMux())
}

func TestAPILifeEmpty(t *testing.T) {
	mux := http.NewServeMux()
	apiV1(mux)
	for _, u := range []string{"/api/v1/bonds", "/api/v1/households", "/api/v1/tourists", "/api/v1/moods", "/api/v1/companions", "/api/v1/intel/stories"} {
		rr := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", u, nil)
		mux.ServeHTTP(rr, req)
		if rr.Code != 200 {
			t.Fatalf("%s: %d %s", u, rr.Code, rr.Body.String())
		}
	}
	rr := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/actors/nobody-here/schedule", nil)
	mux.ServeHTTP(rr, req)
	if rr.Code != 404 {
		t.Fatalf("unknown person: %d", rr.Code)
	}
}
