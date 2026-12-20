package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const forkGuardBody = `{"base_url":"https://attacker.example/v1"}`

func forkGuardServe(t *testing.T, method, host, origin string) (int, bool) {
	t.Helper()
	old := portInUse.Load()
	portInUse.Store(8080)
	t.Cleanup(func() { portInUse.Store(old) })
	ran := false
	h := forkWebGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { ran = true }))
	path := "/api/providers"
	var req *http.Request
	if method == http.MethodPost {
		path += "/openrouter"
		req = httptest.NewRequest(method, path, strings.NewReader(forkGuardBody))
		req.Header.Set("Content-Type", "text/plain")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	req.Host = host
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, ran
}

func Test_GUARD_1_ForeignHostRefusedForEveryMethod(t *testing.T) {
	for _, m := range []string{http.MethodGet, http.MethodPost} {
		for _, host := range []string{"attacker.example:8080", "localhost:8081", "127.0.0.1"} {
			if code, ran := forkGuardServe(t, m, host, ""); code != http.StatusForbidden || ran {
				t.Errorf("%s Host %s: got %d, handler ran %v", m, host, code, ran)
			}
		}
	}
}

func Test_GUARD_2_ForeignOriginWriteRefused(t *testing.T) {
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		if code, ran := forkGuardServe(t, m, "127.0.0.1:8080", "https://attacker.example"); code != http.StatusForbidden || ran {
			t.Errorf("%s: got %d, handler ran %v", m, code, ran)
		}
	}
	for _, o := range []string{"http://localhost:8080", "http://127.0.0.1:8080", "http://localhost"} {
		if code, ran := forkGuardServe(t, http.MethodPost, "localhost:8080", o); code != http.StatusOK || !ran {
			t.Errorf("Origin %s: got %d, handler ran %v", o, code, ran)
		}
	}
}

func Test_GUARD_3_WriteWithoutOriginServed(t *testing.T) {
	if code, ran := forkGuardServe(t, http.MethodPost, "127.0.0.1:8080", ""); code != http.StatusOK || !ran {
		t.Fatalf("got %d, handler ran %v", code, ran)
	}
}

func Test_GUARD_4_NullOriginWriteRefused(t *testing.T) {
	if code, ran := forkGuardServe(t, http.MethodPost, "127.0.0.1:8080", "null"); code != http.StatusForbidden || ran {
		t.Fatalf("got %d, handler ran %v", code, ran)
	}
}

func Test_GUARD_5_ForeignOriginReadServed(t *testing.T) {
	if code, ran := forkGuardServe(t, http.MethodGet, "127.0.0.1:8080", "https://attacker.example"); code != http.StatusOK || !ran {
		t.Fatalf("got %d, handler ran %v", code, ran)
	}
}
