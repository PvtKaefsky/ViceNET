package main

import (
	"maps"
	"slices"
	"strings"
)

// leadNamed returns the stored name of the lead that n names, in English or as a player writes it in Russian,
// and "" for any other name.
func leadNamed(n string) string {
	n = strings.TrimSpace(n)
	for _, forms := range [][]string{{"Jason", "Джейсон"}, {"Lucia", "Лючия", "Лусия", "Люсия", "Лучия"}} {
		if slices.ContainsFunc(forms, func(f string) bool { return strings.EqualFold(n, f) }) {
			return forms[0]
		}
	}
	return ""
}

// playerBioOf returns the biography of the character called who: a lead's own one where it was written, and the
// shared one otherwise.
func playerBioOf(c *Config, who string) map[string]string {
	if b, ok := c.PlayerBios[leadNamed(who)]; ok {
		return b
	}
	return c.PlayerBio
}

// setPlayerBio stores bio for the character called who. A lead's biography never replaces the shared one.
func setPlayerBio(c *Config, who string, bio map[string]string) {
	lead := leadNamed(who)
	if lead == "" {
		c.PlayerBio = bio
		return
	}
	c.PlayerBios[lead] = bio
}

// bioOwner returns whose biography a form saves that was opened for shown and names the player named, nil where
// the name stayed. A player who takes a name of their own takes the text along, unless that would replace a
// shared biography the form did not show.
func bioOwner(c *Config, shown string, named *string) string {
	if named == nil || strings.TrimSpace(*named) == "" || leadNamed(*named) != "" {
		return shown
	}
	_, own := c.PlayerBios[leadNamed(shown)]
	if own && strings.TrimSpace(strings.Join(slices.Collect(maps.Values(c.PlayerBio)), "")) != "" {
		return shown
	}
	return *named
}

// splitPlayerBio runs once on settings of a ViceNET with one biography for both leads. Where the stored name was a
// lead's, that lead gets the biography and the other one an empty one. The shared one stays, so an older ViceNET still
// finds it.
func splitPlayerBio(c *Config) {
	if c.PlayerBios != nil {
		return
	}
	c.PlayerBios = map[string]map[string]string{}
	if lead := leadNamed(c.PlayerName); lead != "" && len(c.PlayerBio) > 0 {
		c.PlayerBios["Jason"], c.PlayerBios["Lucia"] = map[string]string{}, map[string]string{}
		c.PlayerBios[lead] = c.PlayerBio
	}
}
