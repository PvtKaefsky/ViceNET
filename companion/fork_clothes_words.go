package main

import (
	"regexp"
	"strings"
)

var (
	ruClothRe    = regexp.MustCompile(`\pL+`)
	ruClothStems = map[string]string{}
	ruClothAdjs  = map[string]string{}
	ruClothAdjRe = regexp.MustCompile(`(?:ый|ий|ой|ая|яя|ое|ее|ые|ие|ого|его|ому|ему|ым|им|ом|ем|ых|их|ую|юю|ей|ыми|ими)$`)
	ruClothEndRe = regexp.MustCompile(`^(?:[кчн]|оч|еч|ик|чик|ишк)*(?:[аеиоуыяюьй]|ов|ев|ей|ой|ою|ий|ок|ек|ец|ам|ям|ом|ем|ами|ями|ах|ях|ые|ых|ая|ую|ица|ицу|ице|ицы)?$`)
	ruClothWhole = map[string]string{"и": "and", "с": "with", "со": "with", "на": "on", "все": "all", "всю": "all", "вся": "all", "догола": "naked", "топ": "top", "топик": "top",
		"верх": "top", "низ": "bottom", "бра": "bra", "часы": "watch", "часов": "watch", "джинсы": "jeans", "джинсов": "jeans", "джинсах": "jeans", "кеды": "sneakers", "лицо": "face", "лице": "face", "шею": "neck", "шее": "neck"}
)

func init() {
	for en, stems := range map[string]string{
		"black": "черн", "white": "бел", "red": "красн ал", "blue": "син голуб", "green": "зелен", "yellow": "желт", "orange": "оранжев", "pink": "розов", "purple": "фиолетов лилов",
		"brown": "коричнев", "grey": "сер", "silver": "серебрян серебрист", "gold": "золот золотист", "beige": "бежев", "burgundy": "бордов", "turquoise": "бирюзов", "camo": "камуфляжн",
		"leopard": "леопардов", "leather": "кожан", "denim": "джинсов", "lace": "кружевн", "silk": "шелков", "long": "длинн", "sports": "спортивн", "cocktail": "коктейльн", "sunglasses": "солнечн солнцезащитн",
	} {
		for _, s := range strings.Fields(stems) {
			ruClothAdjs[s] = en
		}
	}
	for en, stems := range map[string]string{
		"khaki": "хаки", "camo": "камуфляж", "leopard": "леопард", "lace": "кружев", "silk": "шелк",
		"t-shirt": "футболк", "tank top": "майк", "shirt": "рубаш", "blouse": "блуз", "sweater": "свитер", "sweatshirt": "свитшот", "hoodie": "толстовк худи", "jacket": "куртк", "blazer": "пиджак",
		"coat": "пальто плащ", "vest": "жилет", "cardigan": "кардиган", "denim jacket": "джинсовк", "pants": "штан", "dress pants": "брюк", "shorts": "шорт", "skirt": "юбк юбоч", "dress": "плать",
		"jumpsuit": "комбинезон", "bodysuit": "боди", "bra": "лифчик бюстгальтер", "panties": "трус", "thong": "стринг", "underwear": "бель", "swimsuit": "купальник", "bikini": "бикини",
		"swim trunks": "плавк", "tights": "колгот чулк чулок", "socks": "носк носок", "shoes": "обув туфл", "heels": "каблук шпильк", "boots": "ботин сапог сапож", "sneakers": "кроссов",
		"sandals": "сандал босонож", "flip flops": "шлепан шлепк вьетнамк", "slippers": "тапк тапоч", "loafers": "лофер", "leggings": "леггинс легинс лосин", "hat": "шляп", "cap": "кепк бейсболк",
		"beanie": "шапк", "bucket hat": "панам", "helmet": "шлем каск", "bandana": "бандан", "headscarf": "платк платок", "headband": "повязк", "glasses": "очк очеч",
		"mask": "маск", "balaclava": "балаклав", "bracelet": "браслет", "ring": "кольц колец", "necklace": "ожерель колье", "chain": "цепоч цепь", "earrings": "серьг сереж серег", "gloves": "перчат",
		"headphones": "наушник", "towel": "полотен", "body armor": "бронежилет броник", "suit": "костюм", "clothes": "одежд", "outfit": "наряд", "head": "голов",
	} {
		for _, s := range strings.Fields(stems) {
			ruClothStems[s] = en
		}
	}
}

// enClothes returns a description of clothes with each Russian word it knows replaced by the English one, and every other word
// as it is.
func enClothes(s string) string {
	if !strings.ContainsFunc(s, isCyrillic) {
		return s
	}
	return ruClothRe.ReplaceAllStringFunc(s, func(w string) string {
		low := strings.ReplaceAll(strings.ToLower(w), "ё", "е")
		if en, ok := ruClothWhole[low]; ok {
			return en
		}
		if end := ruClothAdjRe.FindString(low); end != "" {
			if en, ok := ruClothAdjs[strings.TrimSuffix(low, end)]; ok {
				return en
			}
		}
		best := ""
		for stem := range ruClothStems {
			if rest, ok := strings.CutPrefix(low, stem); ok && len(stem) > len(best) && ruClothEndRe.MatchString(rest) {
				best = stem
			}
		}
		if best == "" {
			return w
		}
		return ruClothStems[best]
	})
}

var bioCueWords = []struct {
	re *regexp.Regexp
	en string
}{
	{bioCueRe(`машин|тачк|вод(?:ишь|ите)|ездишь`), "car"}, {bioCueRe(`прошл|детств|откуда|вырос|родом`), "background"}, {bioCueRe(`выгляд|волос|татуир|тату|одет|одежд|красив|симпатичн`), "look"},
	{bioCueRe(`умеешь|умеете|навык|можешь|разбира`), "skill"}, {bioCueRe(`семь|жен[аеу](?:\PL|$)|муж|девушк|парень|парня|дет(?:и|ей)|мам|пап|отец|отца|мать|брат|сестр|друг|друзь|подруг|женат|замуж`), "family"},
	{bioCueRe(`мечт|хочешь|хотите|план|будущ|цел[ьи]`), "dream"}, {bioCueRe(`жив[её]|дом(?:а|ой|у|е)?(?:\PL|$)|адрес|квартир|остановил`), "address"}, {bioCueRe(`лет(?:\PL|$)|возраст|родил|день рожд|дня рожд`), "birthday"},
}

func bioCueRe(stems string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)(?:^|\PL)(?:` + stems + `)`)
}

// bioCues returns the line with the English word for each part of a bio that its Russian words ask about added at the end.
func bioCues(line string) string {
	out := line
	for _, c := range bioCueWords {
		if c.re.MatchString(line) {
			out += " " + c.en
		}
	}
	return out
}
