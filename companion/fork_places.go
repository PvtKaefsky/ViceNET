package main

import (
	_ "embed"
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// The questions about a place that the phone suggests, as the dictionary's keys.
const (
	placeAskWhere   = "Where is that?"
	placeAskWhereTo = "Where do I go?"
	placeAskMarker  = "Put a marker on my map"
)

const placesNote = "\n\n(PLACES: the player's map shows these places in Russian. In the message itself, write the name on the right, in the case the sentence needs, never the one on the left. In an ACTION line or a JSON field that names a place, write the name on the left, whole.)"

//go:embed fork_places_ru.json
var forkPlacesJSON []byte

var forkPlaces = func() map[string]string {
	d := map[string]string{}
	if err := json.Unmarshal(forkPlacesJSON, &d); err != nil {
		panic("fork_places_ru.json: " + err.Error())
	}
	return d
}()

var (
	nameTokenRe    = regexp.MustCompile(`[\pL\d]+(?:['’-][\pL\d]+)*`)
	placeOrdinalRe = regexp.MustCompile(`^(\d+)-\p{Cyrillic}{1,3}$`)
	placeSmallRe   = regexp.MustCompile(`^(?:the|an?|and|of|in|at|on|to|for|by|with|from|under|out|that)$`)
	placePrepRe    = regexp.MustCompile(`^(?:в|во|на|к|ко|до|у|из|с|со|от|возле|около|за|перед|мимо|через|напротив|to|at|in|near|by|from)$`)
)

type nameWord struct {
	from, to  int
	fold, key string
}

// placeName is a stored name, or a Russian name with the stored names it stands for.
type placeName struct {
	text   string
	stored []string
	ru     bool
	words  []nameWord
}

// spelling returns the name's words in lower case, without the marks between them.
func (n *placeName) spelling() string {
	var out []string
	for _, w := range n.words {
		out = append(out, w.fold)
	}
	return strings.Join(out, " ")
}

type placeStamp struct {
	first                    *Place
	places, spots, districts int
}

var (
	placeNamesMu   sync.Mutex
	placeOf        placeStamp
	placeNameIndex map[string][]*placeName
)

// nameWords returns the words of s. A word's key is the same in every grammatical case of a Russian word.
func nameWords(s string) []nameWord {
	var out []nameWord
	for _, at := range nameTokenRe.FindAllStringIndex(s, -1) {
		w := nameWord{from: at[0], to: at[1], fold: nameFold(strings.ReplaceAll(s[at[0]:at[1]], "’", "'"))}
		w.key = w.fold
		if m := placeOrdinalRe.FindStringSubmatch(w.fold); m != nil {
			w.key = m[1]
		} else if strings.ContainsFunc(w.fold, isCyrillic) {
			w.key = checkStem(w.fold)
		}
		out = append(out, w)
	}
	return out
}

// placeNames returns every name of a place that ViceNet knows, stored and Russian, by the key of its first word.
func placeNames() map[string][]*placeName {
	placeNamesMu.Lock()
	defer placeNamesMu.Unlock()
	now := placeStamp{places: len(places), spots: len(rtSpots), districts: len(rtDistricts)}
	if len(places) > 0 {
		now.first = &places[0]
	}
	if placeNameIndex != nil && placeOf == now {
		return placeNameIndex
	}
	ix, russian, seen := map[string][]*placeName{}, map[string]*placeName{}, map[string]bool{}
	add := func(n *placeName) {
		if len(n.words) > 0 {
			ix[n.words[0].key] = append(ix[n.words[0].key], n)
		}
	}
	stored := func(name string) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		add(&placeName{text: name, stored: []string{name}, words: nameWords(name)})
		ru, ok := placeRu(name)
		if !ok {
			return
		}
		n := &placeName{text: ru, stored: []string{name}, ru: true, words: nameWords(ru)}
		if same := russian[n.spelling()]; same != nil {
			same.stored = append(same.stored, name)
			return
		}
		russian[n.spelling()] = n
		add(n)
	}
	for name := range forkPlaces {
		stored(name)
	}
	for _, p := range places {
		stored(p.Name)
		stored(p.District)
		stored(p.Region)
	}
	for _, s := range slices.Concat(rtSpots, rtDistricts) {
		stored(s.Name)
	}
	placeOf, placeNameIndex = now, ix
	return ix
}

// starts reports whether the first count words of the name stand in text from its word at on. A sentence or clause mark
// between them counts only where the name has it.
func (n *placeName) starts(text string, words []nameWord, at, count int) bool {
	if len(n.words) < count || len(words) < at+count {
		return false
	}
	for i := range count {
		if n.words[i].key != words[at+i].key {
			return false
		}
		if i == 0 {
			continue
		}
		own := n.text[n.words[i-1].to:n.words[i].from]
		if strings.ContainsFunc(text[words[at+i-1].to:words[at+i].from], func(r rune) bool {
			return strings.ContainsRune(".,!?;:…\n", r) && !strings.ContainsRune(own, r)
		}) {
			return false
		}
	}
	return true
}

// stands reports whether the whole name stands in text from its word at on. A general word for a kind of place
// counts as a Russian name of one word only in a case form of that name: "гараже" is one of "Гараж", "море" none of "Моро".
func (n *placeName) stands(text string, words []nameWord, at int) bool {
	if !n.starts(text, words, at, len(n.words)) {
		return false
	}
	word := words[at].fold
	return !n.ru || len(n.words) > 1 || n.spelled(words, at) || kindOf(word) == nil || slices.Contains(nameCases(n.words[0].fold), word)
}

func (n *placeName) spelled(words []nameWord, at int) bool {
	for i, w := range n.words {
		if words[at+i].fold != w.fold {
			return false
		}
	}
	return true
}

// placeAt returns the longest name that stands whole in text from its word at on: of equally long ones a stored name
// first, best one in the same letters, then a Russian one in the same grammatical case.
func placeAt(names map[string][]*placeName, text string, words []nameWord, at int) *placeName {
	var best *placeName
	rank := 0
	for _, n := range names[words[at].key] {
		if !n.stands(text, words, at) {
			continue
		}
		r := 4 * len(n.words)
		if !n.ru {
			r += 2
			if _, _, same := (placeHit{n, words, at, at + len(n.words)}).storedAt(text); same {
				r++
			}
		} else if n.spelled(words, at) {
			r++
		}
		if r > rank || r == rank && n.text < best.text {
			best, rank = n, r
		}
	}
	return best
}

type placeHit struct {
	*placeName
	words    []nameWord
	from, to int
}

// placesIn returns the whole names in text from left to right, the longest where several start at one word.
func placesIn(text string) (out []placeHit) {
	names, words := placeNames(), nameWords(text)
	for i := 0; i < len(words); i++ {
		if n := placeAt(names, text, words, i); n != nil {
			out = append(out, placeHit{n, words, i, i + len(n.words)})
			i += len(n.words) - 1
		}
	}
	return out
}

// storedAt returns where the hit's stored name stands in text letter for letter.
func (h placeHit) storedAt(text string) (from, to int, ok bool) {
	from = h.words[h.from].from - h.placeName.words[0].from
	to = from + len(h.text)
	return from, to, !h.ru && from >= 0 && to <= len(text) && text[from:to] == h.text
}

// placeRu returns the Russian name of a stored name, false where it has none or the two are equal.
func placeRu(stored string) (string, bool) {
	ru := forkPlaces[stored]
	return ru, ru != "" && ru != stored
}

// placesShown returns text with each whole stored name replaced by its Russian name with the language ru, else text.
func placesShown(text string) string {
	if curLang().Code != "ru" {
		return text
	}
	var b strings.Builder
	done := 0
	for _, h := range placesIn(text) {
		from, to, ok := h.storedAt(text)
		if !ok || from < done {
			continue
		}
		if ru, has := placeRu(h.text); has {
			b.WriteString(text[done:from] + ru)
			done = to
		}
	}
	return b.String() + text[done:]
}

// withPlaces returns msgs with the stored and Russian names of the places they name at the very end, in a copy. With
// another language than ru, or without such a place, it returns msgs.
func withPlaces(msgs []Msg) []Msg {
	if curLang().Code != "ru" || len(msgs) == 0 {
		return msgs
	}
	last, ok := msgs[len(msgs)-1].Content.(string)
	if !ok {
		return msgs
	}
	var pairs strings.Builder
	seen := map[string]bool{}
	for _, m := range msgs {
		text, _ := m.Content.(string)
		for _, h := range placesIn(text) {
			ru, has := placeRu(h.text)
			if _, _, whole := h.storedAt(text); whole && has && !seen[h.text] {
				seen[h.text] = true
				pairs.WriteString("\n" + h.text + " = " + ru)
			}
		}
	}
	if len(seen) == 0 {
		return msgs
	}
	out := slices.Clone(msgs)
	out[len(out)-1].Content = last + placesNote + pairs.String()
	return out
}

// peopleNames holds the names the mod gives to people, folded.
var peopleNames = sync.OnceValue(func() map[string]bool {
	out := map[string]bool{}
	add := func(names []string) {
		for _, n := range names {
			out[nameFold(n)] = true
		}
	}
	for _, pool := range []map[string][2][]string{firstNames, moreFirstNames} {
		for _, both := range pool {
			add(both[0])
			add(both[1])
		}
	}
	for _, l := range lastNamesBy {
		add(l)
	}
	add(lastNames)
	return out
})

// telling reports whether the name's first two words tell it from ordinary speech: neither is a preposition, an article
// or another common word, apart from "the" as the first.
func (n *placeName) telling() bool {
	if len(n.words) < 3 {
		return false
	}
	small := func(w string) bool { return ruStopWords[w] || placeSmallRe.MatchString(w) }
	return !small(n.words[1].fold) && (n.words[0].fold == "the" || !small(n.words[0].fold))
}

// namedIn returns the names that text holds whole, then those it holds the first two words of. A name of one word
// counts only with a capital letter, and not where it is a person's name too.
func namedIn(text string) (whole, part []*placeName) {
	names, words := placeNames(), nameWords(text)
	hits := placesIn(text)
	for i := 0; i < len(words); i++ {
		if len(hits) > 0 && hits[0].from == i {
			h := hits[0]
			hits = hits[1:]
			first, _ := utf8.DecodeRuneInString(text[words[i].from:])
			if h.to-h.from > 1 || unicode.IsUpper(first) && !peopleNames()[words[i].fold] {
				whole = append(whole, h.placeName)
				i = h.to - 1
				continue
			}
		}
		var stored []string
		for _, n := range names[words[i].key] {
			if n.telling() && n.starts(text, words, i, 2) {
				stored = append(stored, n.stored...)
			}
		}
		if stored != nil {
			part = append(part, &placeName{stored: stored})
		}
	}
	return whole, part
}

// placePoint returns the nearest place with one of the stored names, else the point of the district or town of that name.
func placePoint(stored []string) (Place, bool) {
	var x, y float64
	if s := currentWorld(); s != nil {
		x, y = s.Player.X, s.Player.Y
	}
	for _, p := range closestPlace(x, y, func(p Place) bool {
		return slices.ContainsFunc(stored, func(n string) bool { return strings.EqualFold(n, p.Name) })
	}) {
		return p, true
	}
	best, dist := Place{}, math.Inf(1)
	for _, n := range stored {
		if p, ok := districtPoint(n); ok && math.Hypot(p.X-x, p.Y-y) < dist {
			best, dist = p, math.Hypot(p.X-x, p.Y-y)
		}
	}
	return best, best.Name != ""
}

// placeInText returns the place that text names, in any language: by a whole stored or Russian name, the latter in any
// grammatical case, else by the first two words of one, else the district or town it names. A street has no point
// and counts only where it shares its Russian name with a place.
func placeInText(text string) (Place, bool) {
	whole, part := namedIn(text)
	var area Place
	for _, n := range slices.Concat(whole, part) {
		p, ok := placePoint(n.stored)
		if !ok {
			p, ok = placeByName(n.text)
		}
		if ok && p.Category != "district" {
			return p, true
		}
		if ok && area.Name == "" {
			area = p
		}
	}
	return area, area.Name != ""
}

// mentionsPlace reports whether text names a place, a street included, or holds a general word for one after a preposition.
func mentionsPlace(text string) bool {
	if whole, part := namedIn(text); len(whole)+len(part) > 0 {
		return true
	}
	words := kindWords(strings.ToLower(text))
	return slices.ContainsFunc(kindsIn(words), func(k kindPhrase) bool {
		for i := k.from - 1; i >= 0; i-- {
			if placePrepRe.MatchString(words[i]) {
				return true
			}
			if !kindFills(words[i]) {
				return false
			}
		}
		return false
	})
}

// placeByName returns the place called name, in any language: by its whole stored name first, then by its Russian name in
// any grammatical case, the nearest of several. A stored name without a point, such as one that only an earlier save holds,
// leads to the nearest place with the same Russian name.
func placeByName(name string) (Place, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Place{}, false
	}
	if p, ok := placePoint([]string{name}); ok {
		return p, true
	}
	var same []string
	if ru, ok := placeRu(name); ok {
		name, same = ru, []string{ru}
	}
	names, words := placeNames(), nameWords(name)
	if len(words) == 0 {
		return Place{}, false
	}
	var stored []string
	for _, n := range names[words[0].key] {
		if !n.ru || len(n.words) != len(words) || !n.stands(name, words, 0) {
			continue
		}
		if n.spelled(words, 0) {
			return placePoint(append(same, n.stored...))
		}
		stored = append(stored, n.stored...)
	}
	return placePoint(append(same, stored...))
}
