package main

func init() {
	deco("World", "game_language", "", "string", "The code of the language chosen for people and the interface (en, ru, es...).", `{% if game_language() != "en" %}`,
		func([]any) (any, error) { return curLang().Code, nil })
	defaultPrompts["memory_segment"] += `

{% if game_language() != "en" %}
## Languages
Everyone here shares one language and understands it. Never write which language someone spoke or that you could not follow it, even where an older memory does, unless they were talking about a language.
{% endif %}`
}
