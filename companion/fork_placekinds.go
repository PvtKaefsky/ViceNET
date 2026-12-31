package main

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

type plainKind struct {
	words, name, not *regexp.Regexp
	cats             []string
}

const (
	kindEnding = `(?:[аеёиоуыэюяьй]|[аяоеиы]?[вмхй]|[аяи]ми|[ое]го|[ое]му|ая|ую|ое|ые|ие)?`
	townKind   = 0
	townPlaces = 5
)

var (
	kindFillRe  = regexp.MustCompile(`^(?:an?|the|to|at|in|some|any|nearest|closest|nearby|local|next|в|во|на|к|ко|до|ближайш\pL*|самы?\pL{0,3}|любо\pL{1,3}|как\pL{2,3}|нибудь|местн\pL*)$`)
	kindThatRe  = regexp.MustCompile(`^(?:this|that|эт\pL{1,3}|этот|тот|та|ту|то|той|том)$`)
	kindToRe    = regexp.MustCompile(`^(?:to|at|in|в|во|на|к|ко|до)$`)
	kindNearRe  = regexp.MustCompile(`(?i)ближайш|nearest|closest`)
	rideLineRe  = regexp.MustCompile(`(?:^|\PL)(?:поехали|поедем|едем (?:в|к|до|домой)|езжай|поезжай|(?:от|до|под|по)?вези|(?:от|до|под)везешь|подбрось|подкинь|(?:давай|хочу|(?:мне|нам) (?:надо|нужно)) домой|take (?:me|us) (?:to|home|back|there|downtown)|drive (?:me|us|to)|let'?s (?:drive|ride|head|go) (?:to|home|there|over)|head (?:to|for)|(?:get|bring) (?:me|us) to|drop (?:me|us) (?:at|off|by))(?:$|\PL)`)
	rideOfferRe = regexp.MustCompile(`(?:^|\PL)(?:(?:давай|лучше|хочу|надо|нужно)(?: \pL+)? (?:в|во|на|к|ко|до)|едем на|(?:i|we) (?:want|wanna|need|have) (?:to )?(?:go|get) to)(?:$|\PL)`)

	saidPlaceIn = time.Minute

	plainKinds = []plainKind{
		townKind: newPlainKind(`city|cities|town|towns`, `город|городок|городк|городишк`, ``, ``),
		newPlainKind(`beach|beaches|seaside|sea|ocean`, `пляж|мор|океан|берег мор`, `^beach volleyball$|^beach party site$|^crystal beach club$|^bar in beach tipsy|beira-mar|areia suave`, ``),
		newPlainKind(`hospital|hospitals|clinic|emergency room|medical center`, `больниц|госпитал|клиник|медцентр|травмпункт`, `hospital|medical center|health c`, ``),
		newPlainKind(`pharmacy|pharmacies|drugstore|drug store`, `аптек`, `pharmacy`, ``),
		newPlainKind(`police|police station|police department|cops`, `полици|полицейск участ(?:ок|к)|участ(?:ок|к)`, `police|sheriff`, `impound`),
		newPlainKind(`gas|gas station|gas stations|petrol|petrol station|filling station|fuel`, `заправк|автозаправк|азс|бензоколонк|бензозаправк|заправочн станци`, ``, `abandoned|derelict`, "Gas Stations"),
		newPlainKind(`hotel|hotels|hostel|inn`, `отел|гостиниц|хостел`, ``, `abandoned`, "Hotels & Motels"),
		newPlainKind(`motel|motels`, `мотел`, `motel`, ``, "Hotels & Motels"),
		newPlainKind(`bar|bars|pub|pubs|tavern`, `бар|паб|таверн`, `\b(?:bar|pub|tavern|saloon|cocktail)\b`, `juice|espresso|nail|sushi|raw bar`, "Food & Drink", "Entertainment & Leisure"),
		newPlainKind(`coffee|cafe|coffee shop|diner`, `каф|кофейн`, `caf[eé]|coffee|espresso|diner`, `abandoned`, "Food & Drink", "Entertainment & Leisure"),
		newPlainKind(`restaurant|restaurants|food|place to eat|somewhere to eat`, `ресторан|закусочн|столов`, ``, `\b(?:bar|pub|tavern|liquor)\b`, "Food & Drink"),
		newPlainKind(`supermarket|grocery|grocery store|convenience store|corner store`, `супермаркет|продуктов магазин|минимаркет`, `market|grocer|convenience|\b247\b|24/7`, ``, "Shops"),
		newPlainKind(`clothing store|clothes store|clothes shop|clothing shop`, `магазин одежд|одежн магазин`, `cloth|fashion|boutique|\bmid\b`, `bathroom`, "Shops"),
		newPlainKind(`gun store|gun shop`, `оружейн|оружейн магазин|магазин оружи`, `ammu|\bgun\b|gunsmith`, ``, "Shops"),
		newPlainKind(`mall|shopping mall|shopping center`, `торгов центр|тц|молл`, `\bmall\b|shopping plaza`, `sign`, "Shops"),
		newPlainKind(`shop|shops|store|stores`, `магазин`, ``, `sign$`, "Shops"),
		newPlainKind(`bank|banks|atm`, `банк|банкомат`, `\bbank\b`, ``, "Services"),
		newPlainKind(`gym|gyms|fitness club`, `спортзал|тренажерн зал|качалк`, `\bgym\b|muscle sands`, `condo|penthouse`),
		newPlainKind(`church|churches`, `церкв|церков`, `\bchurch\b|chapel|cathedral`, `abandoned`),
		newPlainKind(`casino|casinos`, `казин`, `casino`, ``),
		newPlainKind(`airport`, `аэропорт`, `airport$|vcia|autograph|allied air`, `metro|train`, "Transport"),
		newPlainKind(`marina|pier|dock|docks`, `пирс|причал|пристан`, `marina|\bpier\b|\bdocks?\b`, `dry dock`, "Transport"),
		newPlainKind(`train station|railway station`, `вокзал|железнодорожн станци`, `train station|^ambrosia station$|^tequesta station$`, ``, "Transport"),
		newPlainKind(`park|parks`, `парк`, `\bpark\b`, `car park|rv park|racetrack|raceway|tennis`, "Entertainment & Leisure", "Nature & Landmarks"),
		newPlainKind(`mechanic|garage|auto repair|repair shop|body shop`, `автосервис|автомастерск`, `\b(?:`+repairShops+`)\b`, `abandoned|motorcycle`),
		newPlainKind(`barber|barbershop|hairdresser|hair salon`, `парикмахерск|барбершоп`, `barber|\bhair\b`, ``, "Services", "Shops"),
		newPlainKind(`tattoo|tattoo parlor|tattoo shop`, `тату|тату салон|татусалон`, `tattoo`, ``, "Services"),
		newPlainKind(`pawn shop|pawnshop`, `ломбард`, `pawn`, ``, "Shops"),
	}
)

func newPlainKind(en, ru, name, not string, cats ...string) plainKind {
	var forms []string
	for _, f := range strings.Split(ru, "|") {
		forms = append(forms, strings.ReplaceAll(f, " ", kindEnding+" ")+kindEnding)
	}
	k := plainKind{words: regexp.MustCompile(`^(?:` + en + `|` + strings.Join(forms, "|") + `)$`), cats: cats}
	if name != "" {
		k.name = regexp.MustCompile(name)
	}
	if not != "" {
		k.not = regexp.MustCompile(not)
	}
	return k
}

func (k *plainKind) has(p Place) bool {
	n := strings.ToLower(p.Name)
	return (len(k.cats) == 0 || slices.Contains(k.cats, p.Category)) && (k.name == nil || k.name.MatchString(n)) && (k.not == nil || !k.not.MatchString(n))
}

func kindWords(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

func kindFills(w string) bool { return kindFillRe.MatchString(strings.ToLower(w)) }

// kindOf returns the kind of place that a phrase of general words alone names, such as "the nearest beach", or nil.
func kindOf(phrase string) *plainKind {
	words := slices.DeleteFunc(kindWords(strings.ReplaceAll(strings.ToLower(phrase), "ё", "е")), kindFillRe.MatchString)
	for i := range plainKinds {
		if plainKinds[i].words.MatchString(strings.Join(words, " ")) {
			return &plainKinds[i]
		}
	}
	return nil
}

type kindPhrase struct {
	*plainKind
	words    []string
	from, to int
}

// kindsIn returns the phrases among words that name a kind of place, in their order.
func kindsIn(words []string) (out []kindPhrase) {
	for from := 0; from < len(words); from++ {
		for to := min(from+3, len(words)); to > from && !kindFills(words[from]); to-- {
			if k := kindOf(strings.Join(words[from:to], " ")); k != nil && !kindFills(words[to-1]) {
				out = append(out, kindPhrase{k, words, from, to})
				from = to - 1
				break
			}
		}
	}
	return out
}

// plainPlace returns the place for words that are no place's own name: the nearest place of a kind, or the point of
// the district or town whose name they are.
func plainPlace(q string, s *Snapshot) (Place, bool) {
	q = strings.TrimPrefix(q, "the ")
	if k := kindOf(q); k != nil && s != nil {
		if p, ok := nearestOfKind(k, s); ok {
			return p, true
		}
	}
	if slices.ContainsFunc(places, func(p Place) bool { return strings.EqualFold(p.Name, q) }) {
		return Place{}, false
	}
	return districtPoint(q)
}

func nearestOfKind(k *plainKind, s *Snapshot) (Place, bool) {
	if k == &plainKinds[townKind] {
		return nearestTown(s)
	}
	near := closestPlace(s.Player.X, s.Player.Y, k.has)
	for _, a := range rtSpots {
		p := Place{X: a.X, Y: a.Y, Z: a.Z, Name: a.Name, Category: a.Kind}
		if a.Kind == "area" && k.name != nil && k.has(p) && (near == nil || playerFrom(s, p) < playerFrom(s, near[0])) {
			p.Name = "the " + strings.Split(k.words.String()[len("^(?:"):], "|")[0]
			near = []Place{p}
		}
	}
	if near == nil {
		return Place{}, false
	}
	return near[0], true
}

func playerFrom(s *Snapshot, p Place) float64 { return math.Hypot(p.X-s.Player.X, p.Y-s.Player.Y) }

func townOf(p Place) string {
	switch p.Region {
	case "Towns":
		return p.District
	case "Vice City", "Vice Beach":
		return p.Region
	}
	return ""
}

// nearestTown returns the point of the town nearest to the player, other than the one the player is in.
func nearestTown(s *Snapshot) (Place, bool) {
	_, here, _ := areaNow(s.Player.X, s.Player.Y)
	count := map[string]int{}
	var best Place
	for _, p := range places {
		t := townOf(p)
		if t == "" {
			continue
		}
		if count[t]++; count[t] != townPlaces || t == here {
			continue
		}
		if d, ok := districtPoint(t); ok && (best.Name == "" || playerFrom(s, d) < playerFrom(s, best)) {
			best = d
		}
	}
	return best, best.Name != ""
}

// districtPoint returns the point of the district or town named name: its place closest to the middle of all its places,
// else the game's own point for it.
func districtPoint(name string) (Place, bool) {
	in := func(p Place) bool {
		return p.Flags != "runtime" && (strings.EqualFold(p.District, name) || strings.EqualFold(townOf(p), name))
	}
	var x, y, n float64
	for _, p := range places {
		if in(p) {
			n++
			x, y = x+(p.X-x)/n, y+(p.Y-y)/n
		}
	}
	for _, p := range closestPlace(x, y, in) {
		d := Place{X: p.X, Y: p.Y, Z: p.Z, Name: p.District, District: p.District, Category: "district"}
		if strings.EqualFold(townOf(p), name) {
			d.Name = townOf(p)
		}
		return d, true
	}
	for _, p := range slices.Concat(rtSpots, rtDistricts) {
		if (p.Kind == "area" || p.Kind == "") && strings.EqualFold(p.Name, name) {
			return Place{X: p.X, Y: p.Y, Z: p.Z, Name: p.Name, District: p.Name, Category: "district"}, true
		}
	}
	return Place{}, false
}

// isOne reports whether name is the name of a place or town of the kind k.
func (k *plainKind) isOne(name string) bool {
	return slices.ContainsFunc(places, func(p Place) bool {
		if k == &plainKinds[townKind] {
			return strings.EqualFold(townOf(p), name)
		}
		return strings.EqualFold(p.Name, name) && k.has(p)
	})
}

// saidPlace returns the player's own word for a kind of place where their line to a person names no place and the
// model turned that word into a place's name, such as "пляж" into "Vice Beach". Otherwise it returns place.
func saidPlace(place, line string) string {
	proper := func(w string) bool { return unicode.IsUpper([]rune(w)[0]) && !kindFills(w) && kindOf(w) == nil }
	if place == "" {
		return ""
	}
	all := kindWords(line)
	for i := 1; i < len(all); i++ {
		if kindToRe.MatchString(strings.ToLower(all[i-1])) && proper(all[i]) {
			return place
		}
	}
	named := kindWords(strings.ToLower(place))
	inName := kindsIn(named)
	var one, like *kindPhrase
	at := 0
	for _, clause := range strings.FieldsFunc(line, func(r rune) bool { return strings.ContainsRune(".,!?;:…()\n", r) }) {
		for _, w := range kindsIn(kindWords(clause)) {
			for i, n := range inName {
				if n.plainKind == w.plainKind && i >= at {
					one, at = &w, i
				}
			}
			if w.isOne(place) {
				like = &w
			}
		}
	}
	if one == nil {
		one = like
	}
	if one == nil {
		return place
	}
	for _, n := range inName {
		if n.plainKind == one.plainKind {
			named = slices.Concat(named[:n.from], named[n.to:])
			break
		}
	}
	named = slices.DeleteFunc(named, kindFills)
	if slices.ContainsFunc(all, func(w string) bool { return slices.Contains(named, strings.ToLower(w)) }) ||
		slices.ContainsFunc(one.words, func(w string) bool { return kindThatRe.MatchString(strings.ToLower(w)) }) ||
		one.from > 1 && proper(one.words[one.from-1]) || one.to < len(one.words) && proper(one.words[one.to]) {
		return place
	}
	return strings.Join(one.words[one.from:one.to], " ")
}

// saidLastMinute returns the player's last line to a person within the last minute, or "".
func saidLastMinute(id string) string {
	l := lastDLines(80)
	for i := len(l) - 1; i >= 0 && time.Since(l[i].Time) < saidPlaceIn; i-- {
		if l[i].SpeakerID == "player" && l[i].TargetID == id {
			return l[i].Text
		}
	}
	return ""
}

// aboutGoing reports whether a line asks to be driven somewhere.
func aboutGoing(line string) bool {
	low := strings.ReplaceAll(strings.ToLower(line), "ё", "е")
	if rideLineRe.MatchString(low) {
		return true
	}
	return len(kindsIn(kindWords(line))) > 0 && (kindNearRe.MatchString(line) || rideOfferRe.MatchString(low))
}

// lineFor returns who a line of the player is for when no name decides it: the driver of the car the player rides in
// for a line about going somewhere, else look.
func lineFor(s *Snapshot, line, look string) string {
	if !s.Player.Veh || s.Player.Drv || !aboutGoing(line) {
		return look
	}
	for _, p := range s.Peds {
		if p.Inpv && p.Drv && !p.Dead && !namesSomeoneElse(earshot(s, 8, ""), p.ID, strings.ToLower(heardNames(line))) {
			docWrite("decision", "the player rides with "+npcName(p.ID)+" and says where to go")
			return p.ID
		}
	}
	return look
}
