package main

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func questWordVisit(t *testing.T, id string) (ev *bizEvent, asked *atomic.Int32) {
	t.Helper()
	ev = &bizEvent{Place: "Rico's", Group: "two collectors", IDs: []string{id}, Leader: id, At: time.Now(), IfYes: "he pays and they go", IfNo: "they leave", IfNoDo: "leave", Amount: 500, Payer: "player", Result: &atomic.Int32{}}
	bizLive.Store(id, ev)
	asked = &atomic.Int32{}
	old := takeFromPlayer
	takeFromPlayer = func(n int) int { asked.Add(int32(n)); return payDone }
	t.Cleanup(func() { bizLive.Delete(id); takeFromPlayer = old })
	return ev, asked
}

func questWordAnswer(t *testing.T, want int32, lines ...string) {
	t.Helper()
	for _, line := range lines {
		t.Run(line, func(t *testing.T) {
			id := numPeople(t, "Ray Reyes")[0]
			withFakeGame(t, currentWorld())
			ev, paid := questWordVisit(t, id)
			before := len(npcSnapshot(id).History)
			numTalk(t, id, line, "Ясно.")
			money := map[int32]int32{1: 500}[want]
			if want != 0 {
				eventually(t, "the visit is decided", 3*time.Second, func() bool { return ev.Result.Load() != 0 && paid.Load() == money })
			} else {
				time.Sleep(200 * time.Millisecond)
			}
			if len(npcSnapshot(id).History) == before {
				t.Fatal("the visitor never answered")
			}
			if got := ev.Result.Load(); got != want {
				t.Errorf("result %d, want %d", got, want)
			}
			if paid.Load() != money {
				t.Errorf("$%d taken, want $%d", paid.Load(), money)
			}
		})
	}
}

func Test_RUORD_36_VisitorRefused(t *testing.T) {
	questWordAnswer(t, 2, "Я не заплачу", "Ничего ты не получишь", "Проваливай", "Мы не договорились", "Fuck off, I'm not paying")
}

func Test_RUORD_37_VisitorAgreed(t *testing.T) {
	questWordAnswer(t, 1, "Договорились", "По рукам, я заплачу", "Ладно, вот твои деньги", "Deal, I'll pay")
}

func Test_RUORD_38_VisitorUndecided(t *testing.T) {
	questWordAnswer(t, 0, "Нет", "Ладно", "Конечно, нет")
	questWordAnswer(t, 3, "Я подумаю", "I'll think about it")
}

func questWordVerdict(line string) string {
	return questWordSaid(line + `"`)
}

func questWordSaid(said string) string {
	if bizRefusalRe.MatchString(said) {
		return "no"
	}
	if bizAgreeRe.MatchString(said) && !gunNegRe.MatchString(said) {
		return "yes"
	}
	return ""
}

func Test_RUORD_36_RefusalWords(t *testing.T) {
	for _, line := range []string{
		"я не заплачу", "Нет, я тебе не заплачу!", "Это мой бар, и я не заплачу.", "Я не заплачу, понял?", "Мы вам не платим", "Я не буду тебе платить", "Платить я вам не буду",
		"Ничего вы от меня не получите", "Денег ты не получишь", "Ты не получишь ни цента", "Не дам тебе ни копейки", "Ладно, проваливай", "Это моё место. Проваливайте!", "Убирайся отсюда", "Вали отсюда", "Пошёл вон", "Пошли к черту",
		"Я не заплачу. Проваливай.", "Нет, мы не договорились", "Я не заплачу тебе ни цента", "Убирайтесь из моего бара",
	} {
		if got := questWordVerdict(line); got != "no" {
			t.Errorf("%q: %q", line, got)
		}
	}
}

func Test_RUORD_37_AgreementWords(t *testing.T) {
	for _, line := range []string{
		"договорились!", "Ладно, договорились.", "По рукам", "Хорошо, я тебе заплачу", "Ладно, ладно, заплачу", "Мы заплатим", "Вот деньги", "Вот тебе твои деньги, уходи", "Слушай, вот ваши деньги", "Ладно, вот твои деньги. Проваливай.", "Вот твои деньги, и убирайтесь", "Договорились. А теперь проваливай", "Я заплачу. Проваливайте.",
	} {
		if got := questWordVerdict(line); got != "yes" {
			t.Errorf("%q: %q", line, got)
		}
	}
}

func Test_RUORD_38_HalfAnswers(t *testing.T) {
	for _, line := range []string{
		"нет", "ладно", "я подумаю", "да", "Хорошо", "А если я не заплачу?", "Если не скинешь цену, я не заплачу", "Я не заплачу, пока не увижу товар", "Я не заплачу больше тысячи", "Столько я не заплачу", "Сегодня не заплачу", "Мы ещё не договорились",
		"Мы не договорились о цене", "Кто сказал, что я не заплачу", "Думаешь, я не заплачу", "Договорились?", "Договорились, но не сейчас", "Договорились, если скинешь половину", "Если скинешь половину, договорились", "Скинь половину, и договорились",
		"Договорились на 500", "Договорились, 500", "Я заплачу завтра", "Я заплачу половину", "Я заплачу ему, а не тебе", "Хрен я тебе заплачу", "Ты мне заплатишь", "Ага, щас, заплачу", "Мы уже договорились с твоим боссом", "Как договорились", "Вот это деньги", "Вот деньги, которых ты не увидишь",
		"Получишь по рукам", "Я скорее сдохну, чем заплачу",
		"Заплачу через неделю", "Я заплачу, как смогу", "Я заплачу после того, как увижу товар", "Я заплачу. Щас, разбежался.", "Заплачу, хрен там", "Договорились… хрен тебе", "Ладно, заплачу двести", "Заплачу копам", "Если скинешь половину… договорились",
		"Я не заплачу без чека", "Я не заплачу наличными, переведу", "Я не заплачу до пятницы", "Я не заплачу сразу",
		"Не проваливай", "Только не проваливай, я заплачу", "Эй, не вали отсюда, я заплачу", "Я не заплачу твоему боссу, заплачу тебе", "Без товара я не заплачу", "Неужели я не заплачу", "Проваливай, шучу",
		"Да, конечно, заплачу, размечтался", "По рукам получишь", "Договорились, пятьсот", "Мы договорились, что ты уйдёшь", "Ну всё, заплачу", `Я заплачу "завтра`, `Я заплачу "500`,
	} {
		if got := questWordVerdict(line); got != "" {
			t.Errorf("%q: %q", line, got)
		}
	}
}

func Test_RUORD_36_37_NoteAfterTheLine(t *testing.T) {
	for _, note := range []string{`". Answer quietly.`, `" (Джейсон called this after you from about 12 m away.)`, `". Already answered, just now: Bo: "Ну ладно."`} {
		if got := questWordSaid("Я не заплачу" + note); got != "no" {
			t.Errorf("a refusal before %q: %q", note, got)
		}
		if got := questWordSaid("Договорились" + note); got != "yes" {
			t.Errorf("an agreement before %q: %q", note, got)
		}
	}
}

func Test_RUORD_39_CarStepNeedsACar(t *testing.T) {
	for _, line := range []string{"Угони его тачку", "Привези её машину в гараж", "Отгони машину к пирсу", "Сядь в ее новую машину", "Припаркуй её", "Drive his car to the garage"} {
		step := &QuestObjective{Type: "GoToLocation", Description: line}
		if err := intelCarSteps(&Quest{Objectives: []*QuestObjective{step}}); err == nil {
			t.Errorf("%q: accepted with no car", line)
		}
		if err := intelCarSteps(&Quest{Objectives: []*QuestObjective{{Type: "AcquireVehicle"}, step}}); err != nil {
			t.Errorf("%q: %v", line, err)
		}
	}
	for _, line := range []string{"Отвези его на машине домой", "Отвези её в гараж", "Отвези её машиной домой", "Встреть их у автомойки", "Забери её из клуба"} {
		if err := intelCarSteps(&Quest{Objectives: []*QuestObjective{{Type: "TransportNPC", Description: line}}}); err != nil {
			t.Errorf("%q: %v", line, err)
		}
	}
}

func questWordPerson(t *testing.T, vnid, name string) NPC {
	t.Helper()
	n := &NPC{Key: "vn:" + vnid, VNID: vnid, Persistent: true, Name: name}
	addPerson(n)
	return *n
}

func Test_RUORD_40_StepNamesAnotherPerson(t *testing.T) {
	forms := map[string]string{nameFormKey + "Khalil Brooks": "Халил Брукс", nameFormKey + "Alexandra Poe": "Александра По", nameFormKey + "Alexander Fox": "Александр Фокс", nameFormKey + "Ida Moss": "Ида Мосс"}
	for _, c := range []struct {
		name, line, actor string
		forms             map[string]string
		refused           bool
	}{
		{"another person", "Поговори с Халилом", "vn-9002", forms, true},
		{"another person before a colon", "Спроси Халила: где деньги", "vn-9002", forms, true},
		{"the giver by default", "Поговори с Халилом", "", forms, true},
		{"Khalil", "Поговори с Халилом", "vn-9001", forms, false},
		{"no form", "Поговори с Халилом", "vn-9002", map[string]string{}, false},
		{"a form two names share", "Встреть Александра", "vn-9004", forms, false},
		{"a form two names share, the other", "Александра ждёт у пирса", "vn-9003", forms, false},
		{"a verb like a short name", "Иди к пирсу", "vn-9002", forms, false},
		{"a short name", "Поговори с Идой", "vn-9002", forms, true},
		{"English", "Talk to Khalil", "vn-9002", forms, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			withChain(t, "ruord40")
			withLanguage(t, "ru", c.forms)
			questWordPerson(t, "vn-9001", "Khalil Brooks")
			giver := questWordPerson(t, "vn-9002", "Mia Torres")
			questWordPerson(t, "vn-9003", "Alexandra Poe")
			questWordPerson(t, "vn-9004", "Alexander Fox")
			questWordPerson(t, "vn-9005", "Ida Moss")
			q := &Quest{Objectives: []*QuestObjective{{Type: "SpeakToNPC", Description: c.line, Params: map[string]any{"actorId": c.actor}}}}
			if err := intelNamesMatch(q, giver); (err != nil) != c.refused {
				t.Errorf("%q for %q: %v", c.line, c.actor, err)
			}
		})
	}
}

func questWordPlace(line string) string {
	q := &Quest{GiverID: "vn-9002", Locations: map[string]*QuestLocation{
		"pier": {X: 1, Y: 1, Label: "the pier"},
		"home": {LocationType: "home", ActorID: "vn-9001"},
		"work": {LocationType: "work", ActorID: "vn-9001"},
	}, Objectives: []*QuestObjective{
		{Type: "GoToLocation", Params: map[string]any{"locationKey": "pier"}},
		{Type: "MeetNPC", Params: map[string]any{"actorId": "vn-9001"}, Description: line},
	}}
	inferStepLocation(q, 1)
	return pStr(q.Objectives[1], "locationKey")
}

func Test_RUORD_41_StepAtHome(t *testing.T) {
	for line, want := range map[string]string{"Встретимся у меня дома": "home", "Приезжай ко мне домой": "home", "Зайди к ней на квартиру": "home", "Meet me at my home": "home", "Поговори с ним": "pier", "Встретимся у домкрата": "pier"} {
		if got := questWordPlace(line); got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
}

func Test_RUORD_42_StepAtWork(t *testing.T) {
	for line, want := range map[string]string{"Поговорим после моей смены": "work", "Загляни ко мне на работу": "work", "Встреть её у работы": "work", "Meet me after my shift": "work", "Предложи ей сменить тему": "pier", "Скажи, что это сработало": "pier"} {
		if got := questWordPlace(line); got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
}

func Test_RUORD_101_StepThatOnlyListens(t *testing.T) {
	person := npcSnapshot(biz236People(t, 'z', "Jimmy Pitch")[0].Key)
	for i, c := range []struct {
		step string
		done bool
	}{{"Listen to Jimmy", true}, {"Выслушай Джимми", true}, {"Поговори с Рэем о долге", false}} {
		q := &Quest{ID: fmt.Sprintf("quest_ruord101_%d", i)}
		o := &QuestObjective{ID: "objective_1", Type: "SpeakToNPC", Description: c.step, Params: map[string]any{"actorId": person.VNID, "topic": "the debt"}}
		sigReset(q, o)
		qSigMu.Lock()
		sg := sigOfLocked(sigKey(q, o))
		sg.NPCLines, sg.NPCChars = 2, 90
		qSigMu.Unlock()
		if r := objHandlers["SpeakToNPC"].Tick(q, o, nil, 0); r.Done != c.done {
			t.Errorf("%q: done %v, want %v (%s)", c.step, r.Done, c.done, r.Progress)
		}
	}
}

func hangoutOffered(t *testing.T, p *hangoutPlan) {
	t.Helper()
	hgMu.Lock()
	old := hgPlans
	hgPlans = map[string]*hangoutPlan{p.ID: p}
	hgMu.Unlock()
	t.Cleanup(func() {
		hgMu.Lock()
		hgPlans = old
		hgMu.Unlock()
	})
}

func Test_RUORD_104_OutingAgreedOn(t *testing.T) {
	const yes = "Да, организуй"
	if !agreedToGroup(yes) || agreedToGroup("Не организуй") {
		t.Error("the yes to a group is misheard")
	}
	id := partyPerson(t, false)
	for _, guests := range []int{0, 2} {
		p := &hangoutPlan{ID: fmt.Sprintf("ruord104-%d", guests), Organizer: npcSnapshot(id).Key, Status: "proposed", GuestCount: guests, Created: time.Now().Add(-time.Second)}
		hangoutOffered(t, p)
		setUp := func() bool {
			hgMu.Lock()
			defer hgMu.Unlock()
			return p.Status == "active" || p.Status == "failed"
		}
		hangoutHeard(id, yes)
		for end := time.Now().Add(20 * time.Second); !setUp() && time.Now().Before(end); {
			time.Sleep(10 * time.Millisecond)
		}
		if !setUp() {
			t.Errorf("with %d guests the outing is not set up", guests)
		}
	}
}

func Test_TALK_56_GroupNamedInRussian(t *testing.T) {
	ps := biz236People(t, 'g', "Dana Cruz", "Masha Orlova", "Lena Fox")
	withLanguage(t, "ru", map[string]string{nameFormKey + "Masha Orlova": "Маша Орлова", nameFormKey + "Lena Fox": "Лена Фокс"})
	setWorld(snap(Ped{ID: ps[0].ID, Human: true, HP: 200, X: 2}))
	for _, p := range ps {
		withNPC(p.Key, func(n *NPC) { n.First, _, _ = strings.Cut(n.Name, " ") })
	}
	host := npcSnapshot(ps[0].Key)
	for _, c := range []struct {
		act   func(map[string]string)
		names []string
	}{
		{func(prm map[string]string) { actionByName("PlanHangout").run(currentWorld(), host, prm) }, []string{"Маша и Лена", "Masha and Lena", "Маша Орлова, Лена", "Машу и Лену"}},
		{func(prm map[string]string) { phonePlanHangout(host, prm) }, []string{"Маша и Лена", "Masha, Lena"}},
	} {
		for _, names := range c.names {
			hangoutOffered(t, &hangoutPlan{ID: "none"})
			c.act(map[string]string{"participants": names, "activity": "drinks"})
			p := latestPlan(host.Key)
			if p == nil {
				t.Fatalf("%q: no plan", names)
			}
			if !slices.Equal(p.Participants, []string{ps[1].VNID, ps[2].VNID}) {
				t.Errorf("%q: the plan holds %v", names, p.Participants)
			}
		}
	}
}

func Test_TALK_57_FriendNamedInRussian(t *testing.T) {
	ps := biz236People(t, 'f', "Dana Cruz", "Masha Orlova", "Alexander Fox", "Alexandra Reed", "Lena Fox", "Lena Hill", "Cate Moss", "Kate Moss", "Victor", "Victoria Lane", "Sara Lee", "Sarah Kim", "Danielle Ross", "Daniel Ross")
	withLanguage(t, "ru", map[string]string{
		nameFormKey + "Masha Orlova": "Маша Орлова", nameFormKey + "Alexander Fox": "Александр Фокс", nameFormKey + "Alexandra Reed": "Александра Рид",
		nameFormKey + "Lena Fox": "Лена Фокс", nameFormKey + "Lena Hill": "Лена Хилл", nameFormKey + "Cate Moss": "Кейт Мосс", nameFormKey + "Kate Moss": "Кейт Мосс",
		nameFormKey + "Dana Cruz": "Сара Круз", nameFormKey + "Victor": "Виктор", nameFormKey + "Victoria Lane": "Виктора Лейн", nameFormKey + "Sara Lee": "Сара Ли", nameFormKey + "Sarah Kim": "Сара Ким", nameFormKey + "Danielle Ross": "Даниэла Росс", nameFormKey + "Daniel Ross": "Даниэл Росс",
	})
	for _, p := range ps {
		withNPC(p.Key, func(n *NPC) { n.First, _, _ = strings.Cut(n.Name, " ") })
	}
	for _, p := range []NPC{ps[11], ps[12]} {
		withNPC(p.Key, func(n *NPC) { n.VNID = "" })
	}
	t.Cleanup(func() { setWorld(snap()) })
	host := npcSnapshot(ps[0].Key)
	for ask, want := range map[string]string{
		"Маша": "Masha Orlova", "Машу": "Masha Orlova", "Маша Орлова": "Masha Orlova", "Машу Орлову": "Masha Orlova", "Маша из бара": "Masha Orlova", "Masha": "Masha Orlova",
		"Александра": "Alexandra Reed", "Александр": "Alexander Fox", "Александру Рид": "Alexandra Reed", "Лена": "", "Лену Хилл": "Lena Hill", "Кейт": "", "Орлова": "", "моя подруга": "", "Жанна": "",
		"Виктора": "Victoria Lane", "Виктор": "Victor", "Сара": "Sara Lee", "Даниэла": "Daniel Ross",
	} {
		got := ""
		f, err := knownFriend(host, ask)
		if f != nil {
			got = f.Name
		}
		if err != nil || got != want {
			t.Errorf("%q brings %q, want %q (%v)", ask, got, want, err)
		}
	}
	for _, name := range []string{"Маша", "Машу", "Маша Орлова", "Masha"} {
		plan := &hangoutPlan{ID: "p57", Organizer: host.Key, Status: "proposed", Created: time.Now()}
		hangoutOffered(t, plan)
		actionByName("InviteFriendToHangout").run(currentWorld(), host, map[string]string{"person": name})
		if !slices.Equal(plan.Participants, []string{ps[1].VNID}) || plan.Prefs != "" {
			t.Errorf("invited %q: the plan holds %v, %q", name, plan.Participants, plan.Prefs)
		}
	}
	w := snap(Ped{ID: ps[0].ID, Human: true, HP: 200, X: 2}, Ped{ID: ps[1].ID, Human: true, HP: 200, X: 40})
	setWorld(w)
	for _, name := range []string{"Маша", "Машу Орлову", "Masha"} {
		bringFriendMu.Lock()
		delete(bringFriendLast, host.Key)
		bringFriendMu.Unlock()
		if got := actionByName("BringFriend").run(w, host, map[string]string{"name": name}); !strings.Contains(got, "Masha Orlova") || strings.Contains(got, "'s friend") {
			t.Errorf("%q called: %q", name, got)
		}
	}
}

func Test_TALK_57_LeaderBeforeFriend(t *testing.T) {
	withLanguage(t, "ru", map[string]string{nameFormKey + "Eddie Brown": "Эдди Браун"})
	worldTestReset(t)
	loadStaff()
	p, b := biz236Setup(t, "Leader Friend Cafe", 5900, 5900)
	wrMu.Lock()
	wr.Actors[b.OwnerID].First, wr.Actors[b.OwnerID].Last = "Eddie", "Lewis"
	wrMu.Unlock()
	ps := biz236People(t, 'g', "Wendy Waiter", "Eddie Brown")
	t.Cleanup(func() { setWorld(snap()) })
	withNPC(ps[0].Key, func(n *NPC) { n.ObservedWorkProperty, n.ObservedWorkSite = p.ID, b.Name })
	prm := map[string]string{"name": "Эдди"}
	if got := actionByName("BringFriend").run(currentWorld(), npcSnapshot(ps[0].Key), prm); strings.Contains(got, "Eddie Brown") || prm["name"] != "Эдди" {
		t.Errorf("Эдди called: %q, with the name %q", got, prm["name"])
	}
}
