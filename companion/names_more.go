package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// (2.1.50) Many more names: extra first names for every background, and last names by background (there were 30
// last names for everyone). On top of these, the names the AI adds while you play (every hour of play, 30 by
// default: Settings, Persistent NPCs) are kept in names_extra.json and used like the built-in ones.

var moreFirstNames = map[string][2][]string{
	"black": {
		{"Antoine", "Bernard", "Calvin", "Cornell", "Demetrius", "Desmond", "Donovan", "Earl", "Elijah", "Floyd", "Gerald", "Harold", "Jabari", "Jalen", "Jermaine", "Kendrick", "Khalil", "Lavell", "Leon", "Lonnie", "Marlon", "Montell", "Nathaniel", "Percy", "Roland", "Roosevelt", "Russell", "Sterling", "Terrell", "Thaddeus", "Torrance", "Tyrone", "Vernon", "Xavier", "Zion", "Amari", "Cornelius", "DaQuan", "Deandre", "Everett", "Fredrick", "Kwame", "Marquise", "Rodney", "Ronnie", "Samuel", "Tavon", "Wendell", "Willie", "Ezekiel"},
		{"Alicia", "Asia", "Bianca", "Candace", "Ciara", "Danielle", "Diamond", "Ericka", "Gabrielle", "Imani", "Jada", "Jalisa", "Kaliyah", "Keyonna", "LaShonda", "Lakisha", "Makayla", "Marquita", "Nichelle", "Octavia", "Patrice", "Porsha", "Quiana", "Renee", "Rochelle", "Sade", "Serena", "Shayla", "Sherrell", "Tanya", "Tierra", "Trinity", "Valencia", "Whitney", "Zaria", "Ayanna", "Charmaine", "Felicia", "Gwendolyn", "Janelle", "Kendra", "Loretta", "Mahogany", "Naomi", "Odessa", "Regina", "Sasha", "Toni", "Vanessa", "Zora"},
	},
	"white": {
		{"Aaron", "Austin", "Blake", "Bradley", "Brett", "Caleb", "Carl", "Chase", "Clayton", "Colton", "Craig", "Curtis", "Dalton", "Darrell", "Dean", "Doug", "Dylan", "Eric", "Gary", "Glenn", "Grant", "Greg", "Jake", "Jared", "Jeff", "Jesse", "Josh", "Keith", "Lance", "Luke", "Mark", "Matt", "Neil", "Nick", "Owen", "Pete", "Phil", "Rick", "Ron", "Ryan", "Sean", "Seth", "Shane", "Steve", "Troy", "Tyler", "Vince", "Wayne", "Wyatt", "Zach"},
		{"Abby", "Alexis", "Allison", "Amanda", "Angela", "April", "Beth", "Brandi", "Brianna", "Caitlin", "Cassidy", "Chelsea", "Cindy", "Danielle", "Dawn", "Emily", "Erin", "Haley", "Holly", "Jamie", "Jenna", "Jill", "Julie", "Karen", "Katie", "Kim", "Kristy", "Laura", "Leslie", "Lori", "Mackenzie", "Melissa", "Misty", "Molly", "Nicole", "Paige", "Rachel", "Riley", "Sabrina", "Samantha", "Sara", "Savannah", "Sherry", "Stephanie", "Summer", "Tara", "Tiffany", "Tracy", "Valerie", "Whitney"},
	},
	"latino": {
		{"Adrian", "Agustin", "Alberto", "Alfredo", "Armando", "Arturo", "Benito", "Cesar", "Cristian", "Dario", "Eduardo", "Efrain", "Emilio", "Enrique", "Felipe", "Francisco", "Gerardo", "Gilberto", "Guillermo", "Gustavo", "Ignacio", "Israel", "Jaime", "Joaquin", "Leonel", "Lorenzo", "Mario", "Mauricio", "Nestor", "Orlando", "Pablo", "Ricky", "Roberto", "Rodolfo", "Rogelio", "Ruben", "Salvador", "Santiago", "Sergio", "Tomas", "Ulises", "Wilfredo", "Yadiel", "Yunior", "Lazaro", "Osniel", "Reniel", "Yasiel", "Eliezer", "Maykel"},
		{"Alejandra", "Alma", "Araceli", "Aurora", "Blanca", "Cecilia", "Claudia", "Consuelo", "Dulce", "Esperanza", "Esmeralda", "Fernanda", "Flor", "Guadalupe", "Iliana", "Ines", "Jacqueline", "Josefina", "Juana", "Karla", "Liliana", "Lorena", "Luz", "Magdalena", "Maribel", "Marta", "Mercedes", "Milagros", "Nayeli", "Noemi", "Olga", "Pilar", "Raquel", "Rocio", "Rosario", "Sandra", "Silvia", "Teresa", "Vanesa", "Veronica", "Yadira", "Yanelis", "Yudith", "Zulema", "Arianny", "Dariela", "Leidys", "Mayelin", "Odalys", "Yarelis"},
	},
	"caribbean": {
		{"Andre", "Carlton", "Courtney", "Dane", "Donovan", "Everton", "Fabrice", "Garfield", "Gaston", "Horace", "Jerome", "Joel", "Lionel", "Lloyd", "Mackenson", "Nathaniel", "Patrick", "Reginald", "Rudy", "Ronel", "Samuel", "Shane", "Tyrone", "Wilner", "Yves", "Wendell", "Marc", "Emmanuel", "Frantz", "Herold"},
		{"Ann-Marie", "Beverly", "Cherline", "Chantal", "Daphne", "Esther", "Fiona", "Gina", "Hyacinth", "Ingrid", "Josette", "Judith", "Keisha", "Lorraine", "Marjorie", "Nadine", "Odette", "Pascale", "Rachelle", "Sandrine", "Sophia", "Stephanie", "Tamara", "Vanessa", "Wislande", "Yolette", "Mirlande", "Rose-Marie", "Carline", "Darlene"},
	},
	"asian": {
		{"Alan", "Allen", "Calvin", "Chris", "David", "Eric", "Gary", "Henry", "Jimmy", "Johnny", "Ken", "Kai", "Leo", "Martin", "Michael", "Nathan", "Peter", "Ryan", "Sam", "Steven", "Vinh", "Bao", "Quang", "Takeshi", "Haruto", "Arun", "Nikhil", "Rahul", "Sung", "Min-jun"},
		{"Alice", "Amy", "Angela", "Annie", "Cindy", "Diana", "Emily", "Helen", "Jessica", "Joyce", "Julie", "Karen", "Kelly", "Lisa", "Lucy", "Mandy", "Nancy", "Peggy", "Rachel", "Tina", "Vy", "Ngoc", "Trang", "Sakura", "Aiko", "Deepa", "Kavya", "Neha", "Ji-woo", "Soo-ah"},
	},
}

var lastNamesBy = map[string][]string{
	"latino":    {"Acosta", "Aguilar", "Alonso", "Alvarado", "Arias", "Barrios", "Benitez", "Cabrera", "Calderon", "Campos", "Cardenas", "Carrillo", "Castro", "Cervantes", "Contreras", "Cordero", "Delgado", "Dominguez", "Espinoza", "Estrada", "Fernandez", "Figueroa", "Flores", "Fuentes", "Gallegos", "Garcia", "Guerrero", "Gutierrez", "Ibarra", "Jimenez", "Lara", "Lopez", "Lozano", "Luna", "Maldonado", "Marquez", "Martinez", "Medina", "Mejia", "Molina", "Montoya", "Navarro", "Nunez", "Ochoa", "Orozco", "Pacheco", "Padilla", "Pineda", "Quintero", "Ramirez", "Rios", "Rodriguez", "Rojas", "Salazar", "Sanchez", "Sandoval", "Serrano", "Soto", "Suarez", "Torres", "Valdez", "Vega", "Velasquez", "Zamora"},
	"white":     {"Adams", "Allen", "Anderson", "Bailey", "Barnes", "Bell", "Bennett", "Brown", "Bryant", "Butler", "Campbell", "Clark", "Collins", "Cook", "Cooper", "Cox", "Davis", "Edwards", "Evans", "Fisher", "Ford", "Foster", "Graham", "Gray", "Griffin", "Hall", "Harris", "Hart", "Henderson", "Hughes", "Jenkins", "Kelly", "King", "Lane", "Lewis", "Long", "Marshall", "Martin", "Mason", "Murphy", "Myers", "Nelson", "Olson", "Parker", "Perry", "Peterson", "Powell", "Reed", "Richardson", "Roberts", "Rogers", "Russell", "Sanders", "Scott", "Shaw", "Simmons", "Stewart", "Sullivan", "Taylor", "Thompson", "Turner", "Walker", "Ward", "Webb", "Wells", "Wilson", "Wright", "Young"},
	"black":     {"Banks", "Bishop", "Booker", "Bradley", "Caldwell", "Cobb", "Daniels", "Dawson", "Dixon", "Douglas", "Ellis", "Franklin", "Freeman", "Gaines", "Gibson", "Grant", "Greene", "Hampton", "Harper", "Hawkins", "Holmes", "Howard", "Jackson", "Jefferson", "Jones", "Lawson", "Lee", "Mack", "Mathis", "McCoy", "Mitchell", "Morgan", "Morris", "Owens", "Patterson", "Pierce", "Porter", "Reid", "Robinson", "Ross", "Simpson", "Smalls", "Spencer", "Stokes", "Terry", "Thomas", "Walton", "Warren", "Watkins", "Watson", "White", "Wiggins", "Williams", "Woods"},
	"caribbean": {"Alexis", "Augustin", "Baptiste", "Bernard", "Blanc", "Brown", "Campbell", "Charles", "Chery", "Clarke", "Desir", "Dorvil", "Dupont", "Etienne", "Francois", "Gordon", "Henry", "Jean-Baptiste", "Joseph", "Laguerre", "Lamour", "Louis", "Lubin", "McKenzie", "Morrison", "Noel", "Paul", "Pierre-Louis", "Richards", "Saint-Fleur", "Simon", "Thermidor", "Toussaint", "Valcin", "Williams"},
	"asian":     {"Chen", "Cho", "Choi", "Dang", "Do", "Gupta", "Ho", "Huang", "Hwang", "Ito", "Kang", "Kapoor", "Kim", "Kumar", "Lam", "Le", "Li", "Lin", "Liu", "Mehta", "Nakamura", "Ng", "Nguyen", "Park", "Patel", "Pham", "Shah", "Singh", "Sato", "Tan", "Tanaka", "Tran", "Vu", "Wang", "Wong", "Wu", "Yamamoto", "Yang", "Zhang"},
}

// ---------------------------------------------------------------- names the AI adds while you play

type extraNames struct {
	Male   map[string][]string `json:"male"`
	Female map[string][]string `json:"female"`
	Last   map[string][]string `json:"last"`
}

var (
	extraMu     sync.Mutex
	extra       extraNames
	extraLoaded bool
)

func extraNamesPath() string { return filepath.Join(baseDir, "names_extra.json") }

func loadExtraNames() {
	extraMu.Lock()
	defer extraMu.Unlock()
	if extraLoaded {
		return
	}
	extraLoaded = true
	extra = extraNames{Male: map[string][]string{}, Female: map[string][]string{}, Last: map[string][]string{}}
	if b, err := os.ReadFile(extraNamesPath()); err == nil {
		var e extraNames
		if json.Unmarshal(b, &e) == nil {
			for k, v := range e.Male {
				extra.Male[k] = v
			}
			for k, v := range e.Female {
				extra.Female[k] = v
			}
			for k, v := range e.Last {
				extra.Last[k] = v
			}
		}
	}
}

// namePool: every first name for a background and sex (built-in, more, and the AI's).
func namePool(bg string, male bool) []string {
	loadExtraNames()
	i := 1
	if male {
		i = 0
	}
	out := append([]string{}, firstNames[bg][i]...)
	out = append(out, moreFirstNames[bg][i]...)
	extraMu.Lock()
	if male {
		out = append(out, extra.Male[bg]...)
	} else {
		out = append(out, extra.Female[bg]...)
	}
	extraMu.Unlock()
	return out
}

func lastPool(bg string) []string {
	loadExtraNames()
	out := append([]string{}, lastNamesBy[bg]...)
	if len(out) == 0 {
		out = append(out, lastNames...)
	}
	extraMu.Lock()
	out = append(out, extra.Last[bg]...)
	extraMu.Unlock()
	return out
}

// pickLastName: a last name that fits the same background as the first name.
func pickLastName(r uint32, x, y float64, group string) string {
	l := lastPool(pickBackground(r, x, y, group))
	if len(l) == 0 {
		return lastNames[(r>>8)%uint32(len(lastNames))]
	}
	return l[(r>>8)%uint32(len(l))]
}

var nameOK = regexp.MustCompile(`^[\p{L}][\p{L}'\-]{1,20}$`)

// runNameGen: every NameGenEveryMin minutes of play (the game running, not paused), the character model makes
// NameGenCount new names (first names for both sexes and last names, across Vice City's backgrounds), kept for good.
func runNameGen() {
	var played time.Duration
	last := time.Now()
	for {
		time.Sleep(30 * time.Second)
		now := time.Now()
		if gameActive() {
			played += now.Sub(last)
		}
		last = now
		c := C()
		if !c.NameGen || c.NameGenEveryMin <= 0 {
			continue
		}
		if played < time.Duration(c.NameGenEveryMin)*time.Minute {
			continue
		}
		played = 0
		if err := genNames(c.NameGenCount); err != nil {
			docWrite("names", "new names: "+err.Error())
		}
	}
}

func genNames(count int) error {
	if count <= 0 {
		return nil
	}
	if count > 100 {
		count = 100
	}
	loadExtraNames()
	prompt := fmt.Sprintf(`Make %d new, realistic names for people living in Vice City (a modern-day Miami: mostly Latino (Cuban, Puerto Rican, Colombian, Venezuelan, Mexican), then white and Black American, Haitian and Jamaican, some Asian). Mix first names and last names, men's and women's, everyday names real people have (no celebrities, nothing silly).
Answer with JSON only, in this shape:
{"male": {"latino": [...], "white": [...], "black": [...], "caribbean": [...], "asian": [...]}, "female": {...same keys...}, "last": {...same keys...}}
%d names in total across all the lists.`, count, count)
	out, err := chat(charRole(), []Msg{{Role: "user", Content: prompt}}, "names")
	if err != nil {
		return err
	}
	if i, j := strings.Index(out, "{"), strings.LastIndex(out, "}"); i >= 0 && j > i {
		out = out[i : j+1]
	}
	var e extraNames
	if err := json.Unmarshal([]byte(out), &e); err != nil {
		return fmt.Errorf("the answer wasn't the names JSON")
	}
	added := 0
	merge := func(dst map[string][]string, src map[string][]string, have func(bg string) []string) {
		for bg, l := range src {
			if _, ok := firstNames[bg]; !ok {
				continue
			}
			known := map[string]bool{}
			for _, x := range have(bg) {
				known[strings.ToLower(x)] = true
			}
			for _, x := range dst[bg] {
				known[strings.ToLower(x)] = true
			}
			for _, nm := range l {
				nm = strings.TrimSpace(nm)
				if !nameOK.MatchString(nm) || known[strings.ToLower(nm)] {
					continue
				}
				known[strings.ToLower(nm)] = true
				dst[bg] = append(dst[bg], nm)
				added++
			}
		}
	}
	extraMu.Lock()
	merge(extra.Male, e.Male, func(bg string) []string {
		return append(append([]string{}, firstNames[bg][0]...), moreFirstNames[bg][0]...)
	})
	merge(extra.Female, e.Female, func(bg string) []string {
		return append(append([]string{}, firstNames[bg][1]...), moreFirstNames[bg][1]...)
	})
	merge(extra.Last, e.Last, func(bg string) []string { return lastNamesBy[bg] })
	b, _ := json.MarshalIndent(extra, "", "  ")
	extraMu.Unlock()
	_ = os.WriteFile(extraNamesPath(), b, 0o644)
	docWrite("names", fmt.Sprintf("%d new names added (names_extra.json)", added))
	return nil
}

// nameCounts: for the dashboard.
func nameCounts() (first, last int) {
	for bg := range firstNames {
		first += len(namePool(bg, true)) + len(namePool(bg, false))
		last += len(lastPool(bg))
	}
	return
}

// addTypedNames (2.1.51): names typed on the dashboard ("Maria Lopez, Tony, Reyes"): a first and last name adds
// both; one word is a first name (for both sexes, as the background isn't known: Latino, Vice City's most).
func addTypedNames(list string) int {
	loadExtraNames()
	added := 0
	extraMu.Lock()
	defer extraMu.Unlock()
	addTo := func(m map[string][]string, nm string) {
		for _, x := range m["latino"] {
			if strings.EqualFold(x, nm) {
				return
			}
		}
		m["latino"] = append(m["latino"], nm)
		added++
	}
	for _, part := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		w := strings.Fields(strings.TrimSpace(part))
		if len(w) == 0 || !nameOK.MatchString(w[0]) {
			continue
		}
		addTo(extra.Male, w[0])
		addTo(extra.Female, w[0])
		if len(w) >= 2 && nameOK.MatchString(w[len(w)-1]) {
			addTo(extra.Last, w[len(w)-1])
		}
	}
	b, _ := json.MarshalIndent(extra, "", "  ")
	_ = os.WriteFile(extraNamesPath(), b, 0o644)
	return added
}
