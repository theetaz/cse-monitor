package worldmkt

import (
	"sort"
	"strings"
)

// ExposureNote labels every product-to-company link on the trade view.
const ExposureNote = "Editorial mapping: each HS chapter is linked only to listed companies whose main business is producing, exporting, importing or distributing that product (for example tea plantations for chapter 09). It marks plausible exposure; it is not measured from company revenue and is not advice."

// chapterLinks lists, per HS chapter, CSE companies whose core business is
// that product. Chapters without a clear listed producer or user (machinery,
// electronics, pharmaceuticals) are deliberately left out. Symbols missing
// from the live universe are skipped at runtime.
var chapterLinks = map[string]struct {
	Theme   string
	Symbols []string
}{
	"08": {"coconut growers and processors", []string{"MCPL.N0000", "COCO.N0000", "RAL.N0000"}},
	"09": {"tea plantations, packers and brokers", []string{"CTEA.N0000", "KVAL.N0000", "TPL.N0000", "BOPL.N0000", "MASK.N0000", "UDPL.N0000", "AGAL.N0000", "BALA.N0000", "KOTA.N0000", "HPL.N0000", "MADU.N0000", "TSML.N0000", "CTBL.N0000"}},
	"10": {"grain importers and millers", []string{"GRAN.N0000"}},
	"15": {"palm and coconut oil producers", []string{"WATA.N0000", "COCO.N0000", "RAL.N0000", "MCPL.N0000"}},
	"25": {"cement manufacturers", []string{"TKYO.N0000"}},
	"27": {"fuel importers and distributors", []string{"LIOC.N0000"}},
	"40": {"rubber growers and rubber product makers", []string{"DIPD.N0000", "REXP.N0000", "TYRE.N0000", "KGAL.N0000", "NAMU.N0000"}},
	"60": {"knitted fabric makers", []string{"MGT.N0000", "TJL.N0000"}},
	"61": {"apparel and fabric exporters", []string{"TJL.N0000", "HELA.N0000", "MGT.N0000"}},
	"62": {"apparel exporters", []string{"HELA.N0000", "TJL.N0000"}},
	"71": {"gem and jewellery exporters", []string{"RGEM.N0000"}},
	"87": {"vehicle importers and dealers", []string{"UML.N0000", "DIMO.N0000", "SMOT.N0000"}},
}

// ListedCompany is a candidate company for an exposure link.
type ListedCompany struct {
	Symbol    string  `json:"symbol"`
	Name      string  `json:"name"`
	Sector    string  `json:"sector"`
	MarketCap float64 `json:"marketCap"`
}

// Exposure links an HS chapter to listed companies in that business.
type Exposure struct {
	Theme     string          `json:"theme"`
	Companies []ListedCompany `json:"companies"`
}

// ExposureFor returns up to n linked companies of an HS chapter that are in
// the universe, largest market capitalisation first, or nil when the chapter
// has no curated link or none of its companies is listed today.
func ExposureFor(chapter string, universe []ListedCompany, n int) *Exposure {
	link, ok := chapterLinks[chapter]
	if !ok {
		return nil
	}
	want := map[string]bool{}
	for _, s := range link.Symbols {
		want[strings.ToUpper(s)] = true
	}
	var picks []ListedCompany
	for _, c := range universe {
		if want[strings.ToUpper(c.Symbol)] {
			picks = append(picks, c)
		}
	}
	if len(picks) == 0 {
		return nil
	}
	sort.Slice(picks, func(i, j int) bool { return picks[i].MarketCap > picks[j].MarketCap })
	if n > 0 && len(picks) > n {
		picks = picks[:n]
	}
	return &Exposure{Theme: link.Theme, Companies: picks}
}
