package main

var npcTextsRu = map[string]string{
	"done. where you at? coming to you":                     "всё, с делами порядок. ты где? скоро буду у тебя",
	"ugh can't make it after all, something came up. sorry": "блин, всё-таки не получится, дела появились. извини",
	"change of plans, can't come by rn. my bad":             "планы поменялись, сейчас не выйдет приехать. извини",
	"not gonna make it, sorry. another time?":               "не получится приехать, извини. давай в другой раз?",
	"I'm close, be there in a minute":                       "уже рядом, буду через минуту",
	"almost there":                                          "почти на месте",
	"pulling up in a sec":                                   "сейчас подъеду",
	"on my way, nearly there":                               "в пути, скоро буду",
	"around the corner, don't go anywhere":                  "за углом, никуда не уходи",
	"almost there, walking over":                            "почти на месте, иду к тебе",
	"nearly there":                                          "ещё чуть-чуть, и на месте",
	"round the corner, don't go anywhere":                   "за углом, никуда не уходи",
	"*groans* Nnngh...":                                     "*кряхтит от боли* Ннгх...",
	"*groans*":                                              "*кряхтит от боли*",
	"Ugh... hhh...":                                         "Ох... ххх...",
	"*coughs* Mmmh...":                                      "*кашляет* Ммм...",
	"Aaah... *wheezes*":                                     "А-а-а... *хрипит*",
	"Hnnngh...":                                             "Хн-н-нгх...",
}

// npcTextLocal returns one of ViceNet's fixed texts or sounds of a person in the interface language: its
// Russian form here with the language ru, and what tr returns with any other language or for a text it does not know.
func npcTextLocal(s string) string {
	if v, ok := npcTextsRu[s]; ok && curLang().Code == "ru" {
		return v
	}
	return tr(s)
}
