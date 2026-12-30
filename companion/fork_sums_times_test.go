package main

import (
	"testing"
	"time"
)

func Test_RUORD_83_SumsInWords(t *testing.T) {
	for _, c := range []struct {
		line string
		want int
	}{
		{"восемьдесят тысяч", 80000}, {"Дам восемьдесят тысяч", 80000}, {"Нет, давай за шестьдесят тысяч.", 60000}, {"Двести пятьдесят тысяч долларов", 250000},
		{"сто двадцать пять тысяч", 125000}, {"двадцать пять тысяч триста", 25300}, {"держи две тысячи пятьсот", 2500}, {"дам тысячу двести", 1200}, {"полторы тысячи", 1500},
		{"два миллиона", 2000000}, {"два миллиона пятьсот тысяч", 2500000}, {"полмиллиона", 500000}, {"три ляма", 3000000}, {"держи полтысячи", 500}, {"Дам тыщу.", 1000}, {"Дам пол ляма.", 500000}, {"пять тыщ", 5000}, {"Беру за пол-ляма.", 500000}, {"Согласен на миллион.", 1000000},
		{"пятьсот баксов", 500}, {"Обещаю, я верну тебе пятьсот долларов.", 500}, {"сотню баксов", 100}, {"пара сотен баксов", 200},
		{"тысячу долларов", 1000}, {"дай мне тысячу", 1000}, {"Мне нужна тысяча.", 1000}, {"тысяча один доллар", 1001}, {"держи пятьсот", 500}, {"держи сотню", 100},
		{"около двухсот долларов", 200}, {"до двадцати тысяч", 20000}, {"пять косарей", 5000}, {"пару тысяч", 2000}, {"I'll give you 500 dollars", 500},
	} {
		if got := amountSaid(c.line); got != c.want {
			t.Errorf("%q: %d, want %d", c.line, got, c.want)
		}
	}
}

func Test_RUORD_84_NumberWordsThatAreNoSum(t *testing.T) {
	for _, line := range []string{
		"мне двадцать пять лет", "мы сто лет знакомы", "сто человек", "держи дверь, два человека идут", "в девять вечера",
		"в двадцать тридцать", "отдам в двадцать тридцать", "двадцать минут", "дай мне двадцать минут", "через двадцать минут отдам",
		"сорок восемь часов", "Дай ей двадцать четыре часа", "сто раз говорил", "я тебе тысячу раз говорил", "спасибо, миллион раз спасибо",
		"тысяча извинений", "у меня тысяча проблем", "миллион алых роз", "пятьсот метров", "Осталось двадцать километров",
		"сто тысяч подписчиков", "на сто процентов", "дай мне сто грамм", "один на один", "ты один?",
		"дам тебе один шанс", "дай пять", "давай ещё по пятьдесят", "дом двадцать пять", "Пятый дом",
		"тридцать три несчастья", "тысячи людей погибли", "несколько тысяч", "Ты выглядишь на миллион!", "полчаса", "вот пол", "Ты один на миллион.", "сотни людей", "дам к двадцати",
		"заплачу двадцать пятого", "три четыре тысячи",
	} {
		if got := amountSaid(line); got != 0 {
			t.Errorf("%q: %d, want no sum", line, got)
		}
	}
}

func Test_RUORD_85_WordsAndDigitsAgree(t *testing.T) {
	for words, digits := range map[string]string{
		"вот тебе двести": "вот тебе 200", "дай пятьсот": "дай 500", "дам сто": "дам 100", "держи пятьдесят": "держи 50", "плачу тридцать пять": "плачу 35", "дам двести за всё": "дам 200 за всё",
		"у меня двадцать тысяч проблем": "у меня 20 тысяч проблем", "сто пятьдесят тысяч за магазин": "150 тысяч за магазин", "пятьсот рублей": "500 рублей",
	} {
		if got, want := amountSaid(words), amountSaid(digits); got != want {
			t.Errorf("%q: %d, %q: %d", words, got, digits, want)
		}
	}
	if got := amountSaid("дам сто"); got != 100 {
		t.Errorf("%d, want 100", got)
	}
}

func sumReaders() map[string]func(string) int {
	return map[string]func(string) int{"amountSaid": amountSaid, "priceSaid": priceSaid, "parsePrice": parsePrice, "amountParam": amountParam}
}

func Test_RUORD_94_HalvesQuartersCommasAndDots(t *testing.T) {
	for line, want := range map[string]int{
		"Два с половиной миллиона": 2500000, "Три с половиной тысячи": 3500, "Шесть с половиной миллионов долларов": 6500000, "Четверть миллиона": 250000,
		"2,4 млн": 2400000, "2,4 миллиона": 2400000, "85.000": 85000, "$85.000": 85000, "85.000$": 85000, "1.200.000": 1200000,
		"2 с половиной миллиона": 2500000, "Миллион с половиной": 1500000, "Три четверти миллиона": 750000, "85.000 долларов": 85000, "$1.200.000": 1200000, "2 миллиона с половиной": 2500000, "Два миллиона с половиной": 2500000, "Два с четвертью миллиона": 2250000, "2 с четвертью миллиона": 2250000, "Миллион с четвертью": 1250000, "85.000 dollars": 85000, "1.250 миллиона": 1250000,
	} {
		for name, read := range sumReaders() {
			if got := read(line); got != want {
				t.Errorf("%s of %q: %d, want %d", name, line, got, want)
			}
		}
	}
	for line, want := range map[string]int{"Два с половиной миллиарда": 2500000000, "Четверть миллиарда": 250000000, "2,5 миллиарда": 2500000000, "1,5 млрд долларов": 1500000000, "8,2 млрд": 8200000000, "$2.4 million": 2400000} {
		if got := parsePrice(line); got != want {
			t.Errorf("parsePrice of %q: %d, want %d", line, got, want)
		}
	}
	for _, line := range []string{"в пять с половиной", "два с половиной часа", "четверть часа", "два с половиной миллиона подписчиков", "держи дверь, три с половиной минуты", "миллиард двести миллионов"} {
		if got := amountSaid(line); got != 0 {
			t.Errorf("amountSaid of %q: %d, want no sum", line, got)
		}
	}
}

func Test_RUORD_95_PricesReadRightBefore(t *testing.T) {
	for line, want := range map[string]int{"85,000": 85000, "250,000": 250000, "2.4": 2, "2.4 million": 2400000, "1.250 million": 1250000, "2.4e+06": 2400000, "1.250e+06": 1250000, "2,400,000": 2400000, "$2,400,000": 2400000, "85k": 85000, "2,4": 2, "2,4 million": 2400000, "I want $5000": 5000, "Around $4,000,000": 4000000, "USD $85,000": 85000, "около $5000": 5000} {
		if got := parsePrice(line); got != want {
			t.Errorf("parsePrice of %q: %d, want %d", line, got, want)
		}
	}
	for name, read := range map[string]func(string) int{"amountSaid": amountSaid, "amountParam": amountParam} {
		if got := read("$85.50"); got != 85 {
			t.Errorf("%s of $85.50: %d, want 85", name, got)
		}
	}
	for line, want := range map[string]int{
		"2.4 million": 2400000, "1.250 million": 1250000,
		"Полтора миллиона": 1500000, "Миллион двести тысяч": 1200000, "полмиллиона долларов": 500000, "два миллиона четыреста тысяч": 2400000, "850 тыс.": 850000, "1 200 000 долларов": 1200000, "Миллион двести": 1000200,
	} {
		for name, read := range sumReaders() {
			if got := read(line); got != want {
				t.Errorf("%s of %q: %d, want %d", name, line, got, want)
			}
		}
	}
}

func saleOffer(t *testing.T, n NPC, building bool) {
	t.Helper()
	wrMu.Lock()
	for _, a := range wr.Acquisitions {
		if a.NegotiatorVN == n.VNID {
			a.Status = "declined"
		}
	}
	wrMu.Unlock()
	if _, err := offerBusinessForSale(n, 4000000, building); err != nil {
		t.Fatal(err)
	}
}

func Test_RUORD_96_RUORD_97_RUORD_100_OwnerNamesAPrice(t *testing.T) {
	n := answSeller(t)
	b, p, _, _ := bizRoleOf(n)
	if _, err := setBuildingOwner(p.ID, b.OwnerID, "test"); err != nil {
		t.Fatal(err)
	}
	const ask = "Сколько вы хотите за бар?"
	for _, c := range []struct {
		asked, said     string
		price           int
		offer, building bool
	}{
		{ask, "Прошу четыре миллиона", 4000000, true, false}, {"Как дела?", "Прошу четыре миллиона", 0, false, false},
		{ask, "Не продам и за четыре миллиона", 0, false, false},
		{ask, "Четыре миллиона вместе со зданием", 4000000, true, true}, {ask, "Четыре миллиона без здания", 4000000, true, false},
		{"How much for the bar?", "Four million, building and all", 4000000, true, true},
	} {
		last := answSale(t, n).ID
		noteSaleOffer(n, c.asked, c.said)
		a := answSale(t, n)
		if got := a.ID != last; got != c.offer || got && (a.AgreedPrice != c.price || a.IncludesProperty != c.building || a.Status != "offered") {
			t.Errorf("%q, %q: offer %v at %d, building %v, %s", c.asked, c.said, got, a.AgreedPrice, a.IncludesProperty, a.Status)
		}
		if a.ID != "" {
			wrMu.Lock()
			wr.Acquisitions[a.ID].Status = "declined"
			wrMu.Unlock()
		}
	}
}

func Test_RUORD_98_RUORD_99_PlayerAnswersThePrice(t *testing.T) {
	n := answSeller(t)
	t.Cleanup(func() {
		for range 15 {
			closeMenu()
			time.Sleep(100 * time.Millisecond)
		}
	})
	for line, yes := range map[string]bool{"Согласен, два с половиной миллиона": false, "У меня нет денег": false, "Вот деньги.": true, "Here's the money": true} {
		saleOffer(t, n, false)
		bizOfferHeard(n.Key, line)
		a := answSale(t, n)
		if want := map[bool]string{true: "accepted", false: "offered"}[yes]; a.Status != want || a.PlayerAccepted != yes || a.AgreedPrice != 4000000 {
			t.Errorf("%q: %s at %d, accepted %v", line, a.Status, a.AgreedPrice, a.PlayerAccepted)
		}
		if !yes {
			continue
		}
		shown := func() bool {
			purchaseMu.Lock()
			defer purchaseMu.Unlock()
			return purchaseShown[a.ID] == 4000000
		}
		for end := time.Now().Add(5 * time.Second); !shown() && time.Now().Before(end); {
			time.Sleep(20 * time.Millisecond)
		}
		if !shown() {
			t.Errorf("%q: no purchase question", line)
		}
	}
}
