package main

import (
	"strings"
	"testing"
	"time"
)

func purchaseAskGame(t *testing.T, lang string, building, byManager bool) (NPC, string) {
	t.Helper()
	resetTmplCache(t)
	withLanguage(t, lang, map[string]string{})
	uiConnected(t)
	purchaseAskGameRuns()
	forgetNotices()
	purchaseAskOwnPeople(t)
	worldTestReset(t)
	loadStaff()
	_, b := biz236Setup(t, "Ocean Bar", 6100, 6100)
	ps := biz236People(t, 'p', "Ray Reyes", "Nick Star")
	biz236Bind(t, b.OwnerID, ps[0])
	speaker := ps[0]
	if byManager {
		biz236Separate(t, b.ID)
		wrMu.Lock()
		_, bb := businessByIDLocked(b.ID)
		bb.ManagerCanSell = true
		manager := bb.ManagerID
		wrMu.Unlock()
		biz236Bind(t, manager, ps[1])
		speaker = ps[1]
	}
	wrMu.Lock()
	if building {
		wr.Props[b.PropertyID].OwnerID = b.OwnerID
	}
	wrMu.Unlock()
	t.Cleanup(func() {
		purchaseMu.Lock()
		purchaseShown = map[string]int{}
		purchaseMu.Unlock()
	})
	return npcSnapshot(speaker.Key), b.ID
}

var purchaseAskIDs = 40_000

func purchaseAskOwnPeople(t *testing.T) {
	t.Helper()
	ids := idCounter()
	npcMu.Lock()
	old := npcs
	npcs = map[string]*NPC{}
	npcMu.Unlock()
	setIDCounter(purchaseAskIDs)
	t.Cleanup(func() {
		purchaseAskIDs = idCounter()
		npcMu.Lock()
		npcs = old
		npcMu.Unlock()
		setIDCounter(ids)
	})
}

func purchaseAskGameRuns() {
	worldMu.Lock()
	lastSnapAt = time.Now().Add(time.Hour)
	worldMu.Unlock()
}

func purchaseAskOffer(t *testing.T, lang string) (NPC, string) {
	t.Helper()
	speaker, _ := purchaseAskGame(t, lang, false, false)
	return speaker, purchaseAskMake(t, speaker, 4_000_000, false)
}

func purchaseAskMake(t *testing.T, speaker NPC, price int, building bool) string {
	t.Helper()
	a, err := offerBusinessForSale(speaker, price, building)
	if err != nil {
		t.Fatal(err)
	}
	return a.ID
}

func purchaseAskYes(t *testing.T, speaker NPC) {
	t.Helper()
	if !bizOfferHeard(speaker.Key, "Беру.") {
		t.Fatal("the yes is not heard")
	}
}

func purchaseAskShown(t *testing.T) []string {
	t.Helper()
	if n := saveAskUI(t); n[1] == UIGroup {
		t.Fatalf("no notice before the question %q", n)
	}
	q := saveAskUI(t)
	if q[1] != UIGroup {
		t.Fatalf("no choices: %q", q)
	}
	return q
}

func purchaseAskNothing(t *testing.T, d time.Duration) {
	t.Helper()
	late := time.After(d)
	for {
		select {
		case c := <-cmdCh:
			if strings.HasPrefix(c, "UI\t") {
				t.Fatalf("shown: %q", c)
			}
		case <-late:
			return
		}
	}
}

func purchaseAskState(id string) WRAcquisition {
	wrMu.Lock()
	defer wrMu.Unlock()
	return *wr.Acquisitions[id]
}

func purchaseAskEnded(t *testing.T) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		purchaseAskMu.Lock()
		n := len(purchaseAsks)
		purchaseAskMu.Unlock()
		if n == 0 {
			return
		}
	}
	t.Fatal("the question did not end")
}

func purchaseAskAsBefore(t *testing.T, id string) {
	t.Helper()
	a := purchaseAskState(id)
	purchaseMu.Lock()
	_, shown := purchaseShown[id]
	purchaseMu.Unlock()
	if a.Status != "offered" || a.PlayerAccepted || shown {
		t.Errorf("status %q, accepted %v, counts as shown %v", a.Status, a.PlayerAccepted, shown)
	}
}

func purchaseAskWaits(t *testing.T, d time.Duration) {
	t.Helper()
	old := saveAskWait
	saveAskWait = d
	t.Cleanup(func() { saveAskWait = old })
}

func Test_PAD_20_BusinessBoughtWithController(t *testing.T) {
	for name, c := range map[string]struct {
		lang                string
		building, byManager bool
		notice, question    string
		choices             string
	}{
		"the owner, with the building": {"ru", true, false,
			"Продаёт Ray Reyes. Здание входит в сделку. Деньги пока не спишут.", "Купить Ocean Bar за $4,000,000?", "Купить|Отмена"},
		"the manager, without the building": {"ru", false, true,
			"Продаёт Ray Reyes, предлагает Nick Star (управление). Здание не входит, вы его арендуете. Деньги пока не спишут.", "Купить Ocean Bar за $4,000,000?", "Купить|Отмена"},
		"in English": {"en", false, true,
			"Seller: Ray Reyes, offered by Nick Star (the manager). The building is not included: you rent it. No money is taken from your balance for now.", "Buy Ocean Bar for $4,000,000?", "Purchase|Cancel"},
	} {
		t.Run(name, func(t *testing.T) {
			speaker, bid := purchaseAskGame(t, c.lang, c.building, c.byManager)
			id := purchaseAskMake(t, speaker, 4_000_000, c.building)
			purchaseAskYes(t, speaker)
			n := saveAskUI(t)
			if n[2] != "Ocean Bar, $4,000,000" || n[3] != c.notice {
				t.Errorf("notice %q: %q", n[2], n[3])
			}
			q := saveAskUI(t)
			if q[1] != UIGroup || q[2] != c.question || q[4] != "60" || q[5] != c.choices {
				t.Errorf("question %q", q)
			}
			if formOpen() {
				t.Error("upstream's window opens too")
			}
			saveAskReply(q, "1")
			saveAskReply(q, "1")
			a := biz236Wait(t, id, func(x WRAcquisition) bool { return x.Status == "completed" && x.Notified })
			if b, _, _ := businessByID(bid); b.OwnerID != "player" || a.Transaction.Amount != 4_000_000 || !a.OnScreen {
				t.Errorf("owner %q, paid %d, on screen %v", b.OwnerID, a.Transaction.Amount, a.OnScreen)
			}
			purchaseAskEnded(t)
			if bought := saveAskUI(t); !strings.Contains(bought[3], "$4,000,000") {
				t.Errorf("notice after the purchase: %q", bought)
			}
			purchaseAskNothing(t, 2*time.Second)
			if l := queued(); len(l) > 0 {
				t.Errorf("queued for the AI translator: %q", l)
			}
		})
	}
}

func Test_PAD_20_LongestNoticeFits(t *testing.T) {
	purchaseAskGame(t, "ru", false, false)
	for role, want := range map[string]string{"the manager": "управление", "for the owner": "от имени владельца"} {
		from := "Alejandro Rodriguez (the owner), offered by Maximiliano Fernandez (" + role + ")"
		purchaseAskNotice(WRAcquisition{BusinessName: "Sunset Marina Yacht Club and Bar", AgreedPrice: 4_000_000}, &formDef{Fields: []formField{{Key: "from", Value: from}}})
		n := saveAskUI(t)
		if n[2] != "Sunset Marina Yacht Club and Bar, $4,000,000" || n[3] != "Продаёт Alejandro Rodriguez, предлагает Maximiliano Fernandez ("+want+"). Здание не входит, вы его арендуете. Деньги пока не спишут." {
			t.Errorf("notice %q", n)
		}
	}
}

func Test_PAD_20_NoticeBeforeEveryQuestion(t *testing.T) {
	for _, style := range []string{"help", "off"} {
		t.Run(style, func(t *testing.T) {
			speaker, _ := purchaseAskGame(t, "ru", false, false)
			cfgMu.Lock()
			old := cfg.NoticeInfo
			cfg.NoticeInfo = style
			cfgMu.Unlock()
			t.Cleanup(func() {
				cfgMu.Lock()
				cfg.NoticeInfo = old
				cfgMu.Unlock()
			})
			purchaseAskMake(t, speaker, 2_500_000, false)
			for range 2 {
				purchaseAskYes(t, speaker)
				saveAskReply(purchaseAskShown(t), "0")
				purchaseAskEnded(t)
			}
		})
	}
}

func Test_PAD_21_PurchaseCancelled(t *testing.T) {
	speaker, id := purchaseAskOffer(t, "ru")
	purchaseAskYes(t, speaker)
	saveAskReply(purchaseAskShown(t), "2")
	purchaseAskEnded(t)
	if a := purchaseAskState(id); a.Status != "declined" || a.Why != "the player cancelled the purchase" || a.Transaction != nil {
		t.Errorf("after the cancel: %+v", a)
	}
}

func Test_PAD_22_NoAnswerToThePurchase(t *testing.T) {
	for name, end := range map[string]func(q []string){
		"the choices are closed": func(q []string) { saveAskReply(q, "0") },
		"their time ends":        func([]string) {},
	} {
		t.Run(name, func(t *testing.T) {
			purchaseAskWaits(t, 2*time.Second)
			speaker, id := purchaseAskOffer(t, "ru")
			purchaseAskYes(t, speaker)
			q := purchaseAskShown(t)
			if a := purchaseAskState(id); a.Status != "accepted" || !a.PlayerAccepted {
				t.Fatalf("before the end: %q, %v", a.Status, a.PlayerAccepted)
			}
			end(q)
			purchaseAskEnded(t)
			purchaseAskAsBefore(t, id)
			purchaseAskYes(t, speaker)
			saveAskReply(purchaseAskShown(t), "1")
			biz236Wait(t, id, func(x WRAcquisition) bool { return x.Status == "completed" && x.Notified })
			purchaseAskEnded(t)
		})
	}
}

func Test_PAD_23_AnswerTooLate(t *testing.T) {
	for _, pick := range []string{"1", "2"} {
		for name, c := range map[string]struct {
			change func(t *testing.T, speaker NPC)
			status string
			price  int
		}{
			"the offer ends": {func(t *testing.T, speaker NPC) {
				if err := declineBusinessOffer(speaker, "withdrawn"); err != nil {
					t.Fatal(err)
				}
			}, "declined", 4_000_000},
			"the price changes": {func(t *testing.T, speaker NPC) { purchaseAskMake(t, speaker, 5_000_000, false) }, "offered", 5_000_000},
		} {
			t.Run(name+", pick "+pick, func(t *testing.T) {
				speaker, id := purchaseAskOffer(t, "ru")
				purchaseAskYes(t, speaker)
				q := purchaseAskShown(t)
				c.change(t, speaker)
				before := purchaseAskState(id)
				saveAskReply(q, pick)
				purchaseAskEnded(t)
				if a := purchaseAskState(id); a.Status != c.status || a.AgreedPrice != c.price || a.Why != before.Why || a.Transaction != nil {
					t.Errorf("after the late pick: %+v", a)
				}
			})
		}
	}
}

func Test_PAD_23_NewPriceAsksAgain(t *testing.T) {
	speaker, id := purchaseAskOffer(t, "ru")
	purchaseAskYes(t, speaker)
	old := purchaseAskShown(t)
	noteSaleOffer(speaker, "how much is the bar?", "Fine, $3,000,000.")
	if f := saveAskUI(t); f[1] != "cancel" || f[7] != purchaseAskTag || !strings.HasPrefix(old[7], f[7]+"/") {
		t.Fatalf("the old question stays: %q", f)
	}
	q := purchaseAskShown(t)
	if q[2] != "Купить Ocean Bar за $3,000,000?" {
		t.Errorf("question %q", q[2])
	}
	saveAskReply(old, "1")
	saveAskReply(q, "1")
	if a := biz236Wait(t, id, func(x WRAcquisition) bool { return x.Status == "completed" && x.Notified }); a.Transaction.Amount != 3_000_000 {
		t.Errorf("paid %d", a.Transaction.Amount)
	}
	purchaseAskEnded(t)
}

func Test_PAD_23_BuildingAddedAsksAgain(t *testing.T) {
	for _, picked := range []bool{false, true} {
		t.Run(map[bool]string{false: "no pick", true: "a late pick"}[picked], func(t *testing.T) {
			speaker, _ := purchaseAskGame(t, "ru", true, false)
			id := purchaseAskMake(t, speaker, 4_000_000, false)
			purchasePopup(id, speaker)
			q := purchaseAskShown(t)
			purchaseAskMake(t, speaker, 4_000_000, true)
			purchasePopup(id, speaker)
			if picked {
				saveAskReply(q, "1")
			} else if f := saveAskUI(t); f[1] != "cancel" || f[7] != purchaseAskTag {
				t.Fatalf("the old question stays: %q", f)
			}
			if n := saveAskUI(t); !strings.Contains(n[3], "Здание входит в сделку.") {
				t.Errorf("notice %q", n)
			}
			saveAskReply(saveAskUI(t), "2")
			purchaseAskEnded(t)
		})
	}
}

func Test_PAD_24_GameWithoutChoices(t *testing.T) {
	for name, off := range map[string]func(){
		"no game": func() {
			worldMu.Lock()
			connected = false
			worldMu.Unlock()
		},
		"no bridge": func() {
			guiMu.Lock()
			guiBridge = false
			guiMu.Unlock()
		},
		"refused": nil,
	} {
		for btn, status := range map[int]string{0: "completed", 1: "declined"} {
			t.Run(name+" "+status, func(t *testing.T) {
				speaker, id := purchaseAskOffer(t, "ru")
				if off != nil {
					off()
				}
				t.Cleanup(func() {
					formMu.Lock()
					formCur = nil
					formMu.Unlock()
					closeMenu()
				})
				purchaseAskYes(t, speaker)
				if off == nil {
					saveAskReply(purchaseAskShown(t), "-1")
				}
				for end := time.Now().Add(4 * time.Second); !formOpen(); time.Sleep(10 * time.Millisecond) {
					if time.Now().After(end) {
						t.Fatal("upstream's window does not open")
					}
				}
				formMu.Lock()
				f := formCur
				done, onDone := make(chan struct{}), f.OnDone
				f.OnDone = func(b int, d *formDef) { onDone(b, d); close(done) }
				formMu.Unlock()
				if f.val("biz") != "Ocean Bar" || f.val("from") != "Ray Reyes (the owner)" || f.val("price") != "$4,000,000" || strings.Join(f.Buttons, "|") != "Purchase|Cancel" {
					t.Errorf("window %+v", f)
				}
				finishForm(btn)
				saveAskEnds(t, done)
				biz236Wait(t, id, func(x WRAcquisition) bool { return x.Status == status && (status != "completed" || x.Notified) })
			})
		}
	}
}

func Test_PAD_25_AnotherQuestionOnTheScreen(t *testing.T) {
	for name, c := range map[string]struct{ start, end func(t *testing.T) }{
		"the companion menu": {func(*testing.T) { onCompanionMenuUp([]byte(`{"t":"pmenu_on","on":true}`)) }, func(*testing.T) { companionMenuReset() }},
		"a form": {func(t *testing.T) {
			if !openForm(&formDef{Title: "Hire NPC"}) {
				t.Fatal("no form opens")
			}
		}, func(*testing.T) { finishForm(-1) }},
		"a companion's options": {func(*testing.T) {
			nuiMu.Lock()
			ctxOptsFor = "someone"
			nuiMu.Unlock()
		}, func(*testing.T) {
			nuiMu.Lock()
			ctxOptsFor = ""
			nuiMu.Unlock()
		}},
	} {
		t.Run(name, func(t *testing.T) {
			speaker, id := purchaseAskOffer(t, "ru")
			c.start(t)
			t.Cleanup(func() { c.end(t) })
			purchaseAskYes(t, speaker)
			purchaseAskNothing(t, 5*time.Second)
			c.end(t)
			saveAskReply(purchaseAskShown(t), "2")
			purchaseAskEnded(t)
			if a := purchaseAskState(id); a.Status != "declined" {
				t.Errorf("status %q", a.Status)
			}
		})
	}
	t.Run("the question about an earlier save", func(t *testing.T) {
		speaker, id := purchaseAskOffer(t, "ru")
		pending := saveAskPending(t)
		purchaseAskGameRuns()
		done := saveAskStart(pending)
		save := purchaseAskShown(t)
		purchaseAskYes(t, speaker)
		purchaseAskNothing(t, 3*time.Second)
		saveAskReply(save, "1")
		saveAskEnds(t, done)
		q := purchaseAskShown(t)
		pending = saveAskPending(t)
		purchaseAskGameRuns()
		if saveAskShow(pending) {
			t.Error("the question about a save shows over the purchase")
		}
		saveAskReply(q, "2")
		purchaseAskEnded(t)
		if a := purchaseAskState(id); a.Status != "declined" {
			t.Errorf("status %q", a.Status)
		}
	})
	t.Run("the other one stays", func(t *testing.T) {
		speaker, id := purchaseAskOffer(t, "ru")
		if !openForm(&formDef{Title: "Hire NPC"}) {
			t.Fatal("no form opens")
		}
		t.Cleanup(func() { finishForm(-1) })
		purchaseAskYes(t, speaker)
		purchaseAskNothing(t, 20*time.Second)
		purchaseAskEnded(t)
		purchaseAskAsBefore(t, id)
	})
}

func Test_PAD_26_TalkingWhileThePurchaseIsAsked(t *testing.T) {
	speaker, _ := purchaseAskOffer(t, "ru")
	withKeys(t, func(c *Config) { c.KeyPTT, c.KeyTalk = vkTriangle, l1Triangle })
	purchaseAskYes(t, speaker)
	q := purchaseAskShown(t)
	pad(vkTriangle, true)
	if !pttHeld {
		t.Error("push-to-talk does not start")
	}
	pad(vkTriangle, false)
	if pttHeld {
		t.Error("push-to-talk does not stop")
	}
	pad(vkL1, true)
	pad(vkTriangle, true)
	uiMu.Lock()
	typing := menuOpen && cur() == pgType
	uiMu.Unlock()
	if !typing {
		t.Error("the talk key does not open the text box")
	}
	pad(vkTriangle, false)
	pad(vkL1, false)
	saveAskReply(q, "2")
	purchaseAskEnded(t)
}

func Test_PAD_27_OneQuestionForPriceAndYes(t *testing.T) {
	for _, pick := range []string{"1", "0"} {
		t.Run("pick "+pick, func(t *testing.T) {
			speaker, bid := purchaseAskGame(t, "ru", false, false)
			noteSaleOffer(speaker, "how much is the bar?", "The price is $4,000,000.")
			q := purchaseAskShown(t)
			wrMu.Lock()
			a := openSaleLocked(bid)
			wrMu.Unlock()
			if a == nil || a.PlayerAccepted {
				t.Fatalf("not asked before the yes: %+v", a)
			}
			purchaseAskYes(t, speaker)
			purchaseAskNothing(t, 2500*time.Millisecond)
			saveAskReply(q, pick)
			purchaseAskEnded(t)
			if pick == "1" {
				biz236Wait(t, a.ID, func(x WRAcquisition) bool { return x.Status == "completed" && x.Notified })
				return
			}
			purchaseAskAsBefore(t, a.ID)
			purchaseAskNothing(t, 2*time.Second)
			purchaseAskYes(t, speaker)
			saveAskReply(purchaseAskShown(t), "2")
			purchaseAskEnded(t)
		})
	}
}
