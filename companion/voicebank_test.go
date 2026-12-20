package main

import (
	"strings"
	"testing"
)

func TestVoiceBankTable(t *testing.T) {
	b := voiceBanks()
	if len(b) < 700 {
		t.Fatalf("only %d banks", len(b))
	}
	// the table's voice hash is the joaat of the bank name (VISE: 0466_..._shouter_01 -> 0x851AB458)
	for h, r := range b {
		if joaat(strings.ToLower(r.Bank)) != h {
			t.Fatalf("%s: %08X is not joaat(bank)", r.Bank, h)
		}
	}
	if !strings.Contains(bankName(0xA3DA7309), "drunk") {
		t.Error(bankName(0xA3DA7309))
	}
}

func TestDriveDirect(t *testing.T) {
	got := driveDirect("https://drive.google.com/file/d/1Aobajk8TGGW1MHp78_T8xdUSaqUsRTEP/view?usp=sharing")
	if got != "https://drive.usercontent.google.com/download?id=1Aobajk8TGGW1MHp78_T8xdUSaqUsRTEP&export=download&confirm=t" {
		t.Error(got)
	}
	if driveDirect("https://example.com/a.zip") != "https://example.com/a.zip" {
		t.Error("non-drive changed")
	}
}
