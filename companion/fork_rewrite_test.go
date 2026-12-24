package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

type rewriteReply struct {
	text, finish string
	used         int
}

// rewriteServer answers every chat request with reply, through the translator role with limit, and returns the last
// request's body.
func rewriteServer(t *testing.T, reply *rewriteReply, limit int) *map[string]any {
	t.Helper()
	asked := &map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		in := map[string]any{}
		_ = json.Unmarshal(b, &in)
		*asked = in
		choice := map[string]any{"message": map[string]any{"content": reply.text}}
		if reply.finish != "" {
			choice["finish_reason"] = reply.finish
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{choice}, "usage": map[string]any{"completion_tokens": reply.used}})
	}))
	t.Cleanup(srv.Close)
	old := C()
	t.Cleanup(func() { updateConfig(func(c *Config) { *c = old }) })
	updateConfig(func(c *Config) {
		c.Roles["UniversalTranslator"] = Role{Provider: "lmstudio", Models: []ModelParam{{"local-model", 0}}, MaxTokens: limit}
		for i := range c.Providers {
			if c.Providers[i].ID == "lmstudio" {
				c.Providers[i].BaseURL = srv.URL + "/v1"
			}
		}
	})
	return asked
}

var (
	rewriteA = NPC{Name: "Kyle Wilson", Occupation: "mechanic", Male: true}
	rewriteB = NPC{Name: "Paula Reed", Occupation: "corporate lawyer"}
)

const (
	rewriteLine = "Эй, ты что делаешь?! Убери ствол, пока никто не вызвал копов, слышишь?"
	rewriteFull = "Э, ты чё творишь?! Ствол убери, пока копов не вызвали, слышь?"
	rewriteOpen = "Чего тебе?"
)

func rewriteScene(last string) []gmLine {
	return dialectGM(rewriteA, rewriteB, "", "", []gmLine{{text: rewriteOpen}, {b: true, text: last}})
}

func Test_ENG_16_RewriteHasRoomToThink(t *testing.T) {
	d, _ := roleDef("UniversalTranslator")
	for _, c := range []struct {
		set  int
		want any
	}{{d.Default.MaxTokens, 1024.0}, {200, 200.0}, {0, nil}} {
		asked := rewriteServer(t, &rewriteReply{text: rewriteFull, finish: "stop"}, c.set)
		dialectPass(rewriteA, "", rewriteLine, "")
		if got := (*asked)["max_tokens"]; got != c.want {
			t.Errorf("limit %d, one line: asked for %v, want %v", c.set, got, c.want)
		}
		*asked = nil
		rewriteScene(rewriteLine)
		if got := (*asked)["max_tokens"]; *asked == nil || got != c.want {
			t.Errorf("limit %d, a scene: asked for %v, want %v", c.set, got, c.want)
		}
	}
	asked := rewriteServer(t, &rewriteReply{text: rewriteFull, finish: "stop"}, 0)
	updateConfig(func(c *Config) {
		meta, _ := roleDef("meta")
		c.Roles["meta"] = Role{Provider: "lmstudio", Models: []ModelParam{{"local-model", 0}}, MaxTokens: meta.Default.MaxTokens}
		c.Roles["UniversalTranslator"] = Role{}
	})
	dialectPass(rewriteA, "", rewriteLine, "")
	if got := (*asked)["max_tokens"]; got != 1024.0 {
		t.Errorf("the meta role in place of the translator: asked for %v, want 1024", got)
	}
}

func Test_ENG_17_RewriteCutAtTheLimit(t *testing.T) {
	const cut = "Э, ты чё творишь?! Ствол убери, пока копов"
	rewriteServer(t, &rewriteReply{text: cut}, 0)
	if got := dialectPass(rewriteA, "", rewriteLine, ""); got != cut {
		t.Errorf("no limit and no reason: %q, want %q", got, cut)
	}
	reply := &rewriteReply{}
	rewriteServer(t, reply, 512)
	for _, c := range []struct {
		name, finish string
		used         int
		cut          bool
	}{{"length", "length", 700, true}, {"no reason, all tokens used", "", 1024, true}, {"no reason, tokens left", "", 1023, false}, {"stop", "stop", 1024, false}} {
		want := cut
		if c.cut {
			want = rewriteLine
		}
		*reply = rewriteReply{cut, c.finish, c.used}
		if got := dialectPass(rewriteA, "", rewriteLine, ""); got != want {
			t.Errorf("%s: %q, want %q", c.name, got, want)
		}
		reply.text = "A: Чё надо?\nB: " + cut
		if got := rewriteScene(rewriteLine); len(got) != 2 || got[1].text != want || (got[0].text == rewriteOpen) != c.cut {
			t.Errorf("%s, a scene: %+v, want it to end with %q", c.name, got, want)
		}
	}
}

func Test_ENG_18_RewriteMuchShorterThanTheLine(t *testing.T) {
	const (
		short = "Да, конечно, я всё понял."
		beat  = "*долго смотрит в сторону, качает головой и пожимает плечами* Ладно."
	)
	reply := &rewriteReply{finish: "stop"}
	rewriteServer(t, reply, 512)
	for _, c := range []struct{ line, answer, want string }{
		{rewriteLine, "Эй,", rewriteLine},
		{rewriteLine, rewriteFull, rewriteFull},
		{short, "Ага.", "Ага."},
		{short, "", short},
		{beat, "Ну лан.", "Ну лан."},
		{rewriteLine, "", rewriteLine},
	} {
		reply.text = c.answer
		if got := dialectPass(rewriteA, "", c.line, ""); got != c.want {
			t.Errorf("%q answered with %q: %q, want %q", c.line, c.answer, got, c.want)
		}
	}
	reply.text = "A: Чё надо?\nB: Эй,"
	if got := rewriteScene(rewriteLine); len(got) != 2 || got[0].text != rewriteOpen || got[1].text != rewriteLine {
		t.Errorf("a scene that ends with a cut line: %+v", got)
	}
}

func Test_ENG_25_RewriteLeavesOutTheNotes(t *testing.T) {
	const (
		notes  = "Кайл не отвечает сразу. Он вытирает руки тряпкой и смотрит на открытый капот, потом бросает ключ в ящик. Ему явно не нравится этот вопрос, но он решает ответить честно."
		speech = "Ладно, пригоняй тачку завтра утром, я гляну движок бесплатно."
		styled = "Ладно, пригоняй тачку завтра утром, я гляну движок за так."
		start  = "Кайл не отвечает сразу. Он вытирает руки тряпкой и смотрит"
		middle = "и смотрит на открытый капот, потом бросает ключ в ящик."
		line   = notes + " " + speech
		twice  = speech + " " + notes + " " + speech
	)
	reply := &rewriteReply{finish: "stop"}
	rewriteServer(t, reply, 512)
	for _, c := range []struct{ name, line, answer, want string }{
		{"the sentence alone", line, speech, speech},
		{"the sentence in the speaker's style", line, styled, styled},
		{"the sentence after a beat", line, "*вздыхает* " + speech, "*вздыхает* " + speech},
		{"notes on lines of their own", notes + "\n\n" + speech, speech, speech},
		{"stops inside the notes", line, start, line},
		{"the middle of the notes", line, middle, line},
		{"starts and ends the line", twice, speech, twice},
		{"a beat alone", line, "*вздыхает*", line},
	} {
		reply.text = c.answer
		if got := dialectPass(rewriteA, "", c.line, ""); got != c.want {
			t.Errorf("ENG-25, %s: %q, want %q", c.name, got, c.want)
		}
	}
	for _, c := range []struct{ answer, want string }{{speech, speech}, {start, line}} {
		reply.text = "A: Чё надо?\nB: " + c.answer
		if got := rewriteScene(line); len(got) != 2 || got[1].text != c.want {
			t.Errorf("ENG-25, a scene that ends with %q: %+v, want it to end with %q", c.answer, got, c.want)
		}
	}
}
