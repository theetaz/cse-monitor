package cse

import (
	"errors"
	"os"
	"testing"
)

func TestParseDirectorDealingPurchase(t *testing.T) {
	b, err := os.ReadFile("testdata/director_dealing_38463.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := ParseDirectorDealing(b)
	if err != nil {
		t.Fatal(err)
	}
	if d.Symbol != "JKH" || d.Director != "Mr. K N J Balendra" || d.Account != "own" || d.Nature != "Executive Director" {
		t.Errorf("header = %+v", d)
	}
	if d.AnnouncedISO != "2026-08-13" || d.NotifiedISO != "2026-08-13" {
		t.Errorf("dates = %s %s", d.AnnouncedISO, d.NotifiedISO)
	}
	if len(d.Transactions) != 4 {
		t.Fatalf("transactions = %d", len(d.Transactions))
	}
	tx := d.Transactions[0]
	if tx.Side != DealingBuy || tx.DateISO != "2026-08-12" || tx.Quantity != 1127659 || tx.Price != 12.17 || tx.LineID != 22383 {
		t.Errorf("tx = %+v", tx)
	}
	if d.DocumentURL != "https://cdn.cse.lk/cmt/announcement_portal_prod/CSE%20Announcement%20New_9492580183993174.pdf" {
		t.Errorf("doc = %s", d.DocumentURL)
	}
}

func TestParseDirectorDealingDisposalRelatedInterest(t *testing.T) {
	for _, f := range []string{"testdata/director_dealing_40368.json", "testdata/director_dealing_40315.json"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		d, err := ParseDirectorDealing(b)
		if err != nil {
			t.Fatal(err)
		}
		if d.Account != "related" || len(d.Transactions) == 0 {
			t.Errorf("%s: %+v", f, d)
		}
		for _, tx := range d.Transactions {
			if tx.Side != DealingSell || tx.Quantity <= 0 || tx.Price <= 0 {
				t.Errorf("%s: tx = %+v", f, tx)
			}
		}
	}
}

func TestParseDirectorDealingRejectsOtherTypes(t *testing.T) {
	b, err := os.ReadFile("testdata/dividend_detail_39867.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseDirectorDealing(b); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestDealingSide(t *testing.T) {
	cases := map[string]string{
		"Purchase of Shares":           DealingBuy,
		"Acquisition":                  DealingBuy,
		"Disposal":                     DealingSell,
		"Disposal of Shares (Voting)":  DealingSell,
		"Sale of shares":               DealingSell,
		"Transfer of shares":           DealingOther,
		"Allotment under ESOS":         DealingOther,
		"Acquisition by way of Rights": DealingOther,
		"Subscription to rights issue": DealingOther,
		"Gift":                         DealingOther,
		"":                             DealingOther,
	}
	for in, want := range cases {
		if got := DealingSide(in); got != want {
			t.Errorf("DealingSide(%q) = %s, want %s", in, got, want)
		}
	}
}
