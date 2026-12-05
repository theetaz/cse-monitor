package store

import (
	"reflect"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
)

func testTagger() *macro.Tagger {
	return macro.NewTagger([]cse.Security{
		{Symbol: "JKH.N0000", CompanyCode: "JKH", CompanyName: "JOHN KEELLS HOLDINGS PLC", ShareClass: "N", ListingStatus: cse.ListingActive},
		{Symbol: "COMB.N0000", CompanyCode: "COMB", CompanyName: "COMMERCIAL BANK OF CEYLON PLC", ShareClass: "N", ListingStatus: cse.ListingActive},
		{Symbol: "COMB.X0000", CompanyCode: "COMB", CompanyName: "COMMERCIAL BANK OF CEYLON PLC", ShareClass: "X", ListingStatus: cse.ListingActive},
		{Symbol: "HAYL.N0000", CompanyCode: "HAYL", CompanyName: "HAYLEYS PLC", ShareClass: "N", ListingStatus: cse.ListingActive},
	})
}

func TestSearchNames(t *testing.T) {
	got := searchNames("JOHN KEELLS HOLDINGS PLC", []string{"John Keells"})
	want := []string{"John Keells Holdings", "John Keells"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("searchNames = %v, want %v", got, want)
	}
	if got := searchNames("", nil); len(got) != 0 {
		t.Fatalf("empty legal name gave %v", got)
	}
}

func TestTagNewsItems(t *testing.T) {
	tg := testTagger()
	items := TagNewsItems(tg, []cse.NewsItem{
		{Title: "ComBank posts record profit", Summary: "The bank, along with John Keells, led turnover."},
		{Title: "Rupee steady", Summary: "No company named."},
	}, "wire")
	if len(items) != 2 {
		t.Fatalf("got %d items", len(items))
	}
	if len(items[0].Tags) != 2 || items[0].Tags[0].Symbol != "COMB.N0000" || items[0].Tags[0].In != "headline" ||
		items[0].Tags[1].Symbol != "JKH.N0000" || items[0].Tags[1].In != "summary" {
		t.Fatalf("tags = %+v", items[0].Tags)
	}
	if items[1].Tags == nil || len(items[1].Tags) != 0 {
		t.Fatalf("untagged item should have an empty, non-nil tag list: %+v", items[1].Tags)
	}
	if !itemHasCompany(items[0], "JKH") || itemHasCompany(items[1], "JKH") {
		t.Fatal("itemHasCompany")
	}
}

func TestSortTickerCounts(t *testing.T) {
	list := []TickerCount{{Symbol: "B", Count: 1}, {Symbol: "A", Count: 3}, {Symbol: "C", Count: 3}}
	sortTickerCounts(list)
	if list[0].Symbol != "A" || list[1].Symbol != "C" || list[2].Symbol != "B" {
		t.Fatalf("order = %+v", list)
	}
}
