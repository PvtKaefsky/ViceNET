package main

import (
	"regexp"
	"strings"
)

var ruHowMuchRe = regexp.MustCompile(`(?:^|\PL)сколько\s+сто[ия]`)

// ruLoreWords maps the Russian words for the topics of the lore and knowledge keywords to those keywords. A word that
// ends in * stands for every word that starts with it.
var ruLoreWords = map[string]string{
	"полици* полицейск* мент менты мента ментов ментам ментами ментом": "police",
	"коп копы копа копу копов копам копами копом копе копах":           "cops",
	"арест*": "arrest", "тюрьм* тюрем*": "jail prison", "закон закона законы законов законе закону законом законн*": "law", "стукач*": "snitch", "розыск*": "wanted",
	"преступ* криминал*": "crime criminal", "грабит* грабил* грабеж* ограб*": "rob robbery heist", "украл* украд* украст* украв* краж* краден* крадет крадут воров* вор вора воры угна* угон*": "steal stolen",
	"оруж* пистолет* ствол стволы ствола стволом": "gun", "стреля* стрельб* выстрел*": "shoot", "опасн*": "dangerous", "безопасн*": "safe",
	"деньг* денег бабки бабок бабл* денежн*": "money", "наличн* наличк*": "cash", "доллар* бакс*": "dollar", "чаев*": "tip",
	"платить заплати* заплатят заплачу оплат* плати платит платят платил* платеж*": "pay", "долг долга долги долгов долгу долгами": "owe debt",
	"дорого дорогущ*": "expensive", "дешев*": "cheap", "цена цены цене цену ценой цен": "price", "стоимост*": "cost",
	"аренд* квартплат*": "rent", "зарплат* зарабат* заработ*": "salary income", "работ*": "job work", "безработ*": "unemploy",
	"эконом*": "economy", "ипотек*": "mortgage",
	"клуб клубы клуба клубе клубу клубом клубов клубах": "club", "бар бары бара баре бару баром баров барах": "bar",
	"вечерин* тусовк* тусовок туса тусу тусе тусы": "party", "танц*": "dance", "выпив* выпить выпьем напит*": "drink", "бутыл*": "bottle", "ноч*": "night",
	"наркот* нарк*": "drug", "травка травку травки травкой косячок": "weed", "кокаин* кокс кокса коксом": "coke", "таблет*": "pills",
	"дилер дилера дилеру дилеры дилеров дилером барыг*": "dealer", "курить курит курю куришь курят покурить закурить": "smoke", "экстази": "molly",
	"аллигатор* крокодил*": "alligator gator", "змея змеи змей змею змеей змеями питон*": "snake python", "игуан*": "iguana",
	"болот*": "swamp", "канал канала каналу каналом канале каналы каналов каналам каналах": "canal", "животн* звер*": "animal", "комар* москит*": "mosquito",
	"ураган*": "hurricane", "шторм* буря бури бурю бурей гроза грозы грозу грозой": "storm", "дождь дождя дождю дождем дожде дожди дождей дождям дождями дождях дождик* дождлив*": "rain", "погода погоды погоде погоду погодой непогод*": "weather",
	"жара жару жары жарой жарко жарища": "heat hot", "солнц* солнечн*": "sun", "наводнен* потоп потопа потопом затопи* затопл*": "flood", "влажн*": "humid",
	"телефон* мобильник*": "phone", "видео ролик*": "video", "снимать снимает снимают снимал* снимаешь": "film", "камер*": "camera", "стрим*": "stream",
	"подписчик*": "follower followers", "подписат* подписыва*": "follow", "знаменит*": "famous", "онлайн интернет*": "online",
	"пост посты поста постом постит постить запости* выложи*": "post", "фото фотк* фотограф*": "photo", "селфи": "selfie", "вирусн* завирус*": "viral", "сторис*": "story", "снапмат*": "snapmatic",
	"север*": "north", "юг юга юге югу югом южн*": "south", "шоссе трасс*": "highway", "где": "where", "далеко": "how far", "поехали ехать поедем доехать": "drive",
	"банда банды банду банде бандой банд бандит*": "gang", "картел*": "cartel", "мафи*": "mob", "байкер*": "biker", "мотоцикл*": "motorcycle", "контрабанд*": "smuggl",
	"казино азартн*": "gambling", "взятк* взяток": "bribe", "вымогат* рэкет*": "extortion", "суд суда суде суду судом судья судьи судье": "court", "адвокат* юрист*": "lawyer",
	"шериф*": "sheriff", "губернатор*": "governor", "мэр мэра мэру мэром мэрия мэрии": "mayor", "выборы выборов выборам выборах": "election", "голосоват* голосовал* голосован* голосую* голосуй* голосует проголос*": "vote",
	"политик*": "politic politics", "правительств*": "government", "больниц*": "hospital", "скорая скорую скорой": "ambulance", "турист*": "tourist", "иммигрант* мигрант*": "immigrant",
	"церков* церкв*": "church", "религи*": "religion", "спорт спорта спорте спортом спортивн*": "sports", "спортзал* качалк*": "gym", "музык*": "music",
	"свидание свиданий свидании свиданию": "dating", "семья семьи семье семьей семью": "family", "сахар сахара сахаром сахарн*": "sugar", "завод завода заводе заводы фабрик*": "factory",
	"амбрози*": "ambrosia", "геллхорн*": "port gellhorn", "калаг*": "kalaga", "грассриверс*": "grassrivers", "глейдс*": "glades", "леонида леониде леониду леонидой": "leonida",
}

var ruLoreExact, ruLoreStart = func() (map[string]string, map[string]string) {
	exact, start := map[string]string{}, map[string]string{}
	for words, en := range ruLoreWords {
		for _, w := range strings.Fields(words) {
			if s, ok := strings.CutSuffix(w, "*"); ok {
				start[s] = en
			} else {
				exact[w] = en
			}
		}
	}
	return exact, start
}()

// loreContext returns the text that lore and knowledge keywords are looked for in: context in lower case, with the
// English keywords of its Russian words after it.
func loreContext(context string) string {
	lc := strings.ToLower(context)
	var b strings.Builder
	b.WriteString(lc)
	if ruHowMuchRe.MatchString(lc) {
		b.WriteString(" how much")
	}
	for _, w := range tokenRe.FindAllString(strings.ReplaceAll(lc, "ё", "е"), -1) {
		if en, ok := ruLoreExact[w]; ok {
			b.WriteString(" " + en)
			continue
		}
		for i := 1; i <= len(w); i++ {
			if en, ok := ruLoreStart[w[:i]]; ok {
				b.WriteString(" " + en)
				break
			}
		}
	}
	return b.String()
}
