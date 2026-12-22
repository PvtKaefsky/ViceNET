package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func Test_DASH_54_CachedTranslationsAreReturned(t *testing.T) {
	engConfig(t)
	var bodies []string
	withAI(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"{\"0\":\"Свежая строка\"}"}}]}`)
	})
	i18nMu.Lock()
	d := i18nLoadLocked("ru")
	for _, k := range []string{"A cached line of text", "A fresh line of text"} {
		delete(d, k)
		t.Cleanup(locked(&i18nMu, func() { delete(d, k) }))
	}
	d["A cached line of text"] = "Строка из кэша"
	i18nMu.Unlock()
	mux := http.NewServeMux()
	registerI18n(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/i18n/translate", strings.NewReader(`{"strings":["A cached line of text","A fresh line of text"]}`)))
	for _, want := range []string{`"A cached line of text":"Строка из кэша"`, `"A fresh line of text":"Свежая строка"`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("no %s in %s", want, rec.Body)
		}
	}
	if len(bodies) != 1 || strings.Contains(bodies[0], "A cached line") {
		t.Errorf("sent %q", bodies)
	}
}
