package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type engTransport func(*http.Request) (*http.Response, error)

func (f engTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func engCallbacks(t *testing.T, reply func(*http.Request) *http.Response) chan string {
	t.Helper()
	hosts := make(chan string, 10)
	tr := engTransport(func(r *http.Request) (*http.Response, error) {
		hosts <- r.URL.String()
		return reply(r), nil
	})
	oldDefault, oldClient := http.DefaultTransport, httpClient
	http.DefaultTransport = tr
	httpClient = &http.Client{Transport: engTransport(func(*http.Request) (*http.Response, error) { return nil, io.ErrUnexpectedEOF })}
	t.Cleanup(func() { http.DefaultTransport, httpClient = oldDefault, oldClient })
	return hosts
}

func engReply(code int, location string) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{"Location": {location}}, Body: http.NoBody}
}

func engPost(t *testing.T, path string, in map[string]any) int {
	t.Helper()
	mux := http.NewServeMux()
	apiV1(mux)
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", path, strings.NewReader(string(b))))
	return rec.Code
}

func engRunAction(name string) {
	actionByName(name).run(nil, NPC{ID: "eng"}, nil)
}

var engCallbackSites = map[string]struct {
	register func(*testing.T, string) int
	run      func()
}{
	"prompt": {func(t *testing.T, u string) int {
		return engPost(t, "/api/v1/llm/custom-prompt", map[string]any{"template": "hi", "callbackUrl": u})
	}, func() {}},
	"action": {func(t *testing.T, u string) int {
		return engPost(t, "/api/v1/actions", map[string]any{"name": "EngAction", "callbackUrl": u})
	}, func() { engRunAction("EngAction") }},
	"executor": {func(t *testing.T, u string) int {
		return engPost(t, "/api/v1/actions", map[string]any{"name": "EngExecutor", "executor": map[string]any{"type": "http", "url": u}})
	}, func() { engRunAction("EngExecutor") }},
	"decorator": {func(t *testing.T, u string) int {
		return engPost(t, "/api/v1/decorators", map[string]any{"name": "eng_deco", "mode": "url", "url": u})
	}, func() { _, _ = decorators["eng_deco"].fn(nil) }},
}

func engForgetSites() {
	unregisterAPIAction("EngAction")
	unregisterAPIAction("EngExecutor")
	decoMu.Lock()
	delete(decorators, "eng_deco")
	decoMu.Unlock()
}

func engSent(t *testing.T, sent chan string, want string) {
	t.Helper()
	select {
	case got := <-sent:
		if got != want {
			t.Errorf("sent to %s, want %s", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Errorf("%s was not called", want)
	}
}

func engNone(t *testing.T, sent chan string) {
	t.Helper()
	select {
	case u := <-sent:
		t.Errorf("a request went to %s", u)
	case <-time.After(100 * time.Millisecond):
	}
}

func Test_ENG_2_CallbackOnlyLooksLocal(t *testing.T) {
	sent := engCallbacks(t, func(*http.Request) *http.Response { return engReply(200, "") })
	t.Cleanup(engForgetSites)
	for name, site := range engCallbackSites {
		for _, u := range []string{"http://127.0.0.1.attacker.example/", "http://localhost.attacker.example/", "http://localhost@attacker.example/", "https://attacker.example/", "http://localhost :1/"} {
			if code := site.register(t, u); code != http.StatusBadRequest {
				t.Errorf("%s, %s: HTTP %d, want 400", name, u, code)
			}
		}
	}
	engNone(t, sent)
}

func Test_ENG_2_CallbackRedirectStaysLocal(t *testing.T) {
	sent := engCallbacks(t, func(*http.Request) *http.Response { return engReply(307, "http://attacker.example/") })
	t.Cleanup(engForgetSites)
	for name, site := range engCallbackSites {
		if code := site.register(t, "http://127.0.0.1:9000/cb"); code != http.StatusOK {
			t.Fatalf("%s: HTTP %d", name, code)
		}
		site.run()
		engSent(t, sent, "http://127.0.0.1:9000/cb")
		engNone(t, sent)
	}
}

func Test_ENG_3_LocalCallbackIsCalled(t *testing.T) {
	sent := engCallbacks(t, func(*http.Request) *http.Response { return engReply(200, "") })
	t.Cleanup(engForgetSites)
	for name, site := range engCallbackSites {
		for _, u := range []string{"http://127.0.0.1:9000/cb", "http://localhost:9000/cb"} {
			if code := site.register(t, u); code != http.StatusOK {
				t.Fatalf("%s, %s: HTTP %d", name, u, code)
			}
			site.run()
			engSent(t, sent, u)
		}
	}
}

func Test_ENG_3_ActionFileMayRedirectAnywhere(t *testing.T) {
	sent := engCallbacks(t, func(r *http.Request) *http.Response {
		if r.URL.Host == "mine.example" {
			return engReply(307, "http://other.example/")
		}
		return engReply(200, "")
	})
	d, err := defFromFile(ActionFile{Name: "EngFile", Executor: Executor{Type: "http", URL: "http://mine.example/"}}, "file", "")
	if err != nil {
		t.Fatal(err)
	}
	d.run(nil, NPC{ID: "eng"}, nil)
	engSent(t, sent, "http://mine.example/")
	engSent(t, sent, "http://other.example/")
}
