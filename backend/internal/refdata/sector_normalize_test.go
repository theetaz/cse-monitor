package refdata

import (
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

func TestNormalizeSectorMapsCSELabels(t *testing.T) {
	cases := []struct {
		name                                      string
		in                                        cse.Security
		wantSector, wantSource, wantLabel, wantMa string
		changed                                   bool
	}{
		{"exact spelling kept", cse.Security{Symbol: "JKH.N0000", ShareClass: "N", CompanyName: "JOHN KEELLS HOLDINGS PLC", Sector: "Capital Goods", SectorSource: cse.SectorSourceCSE},
			"Capital Goods", cse.SectorSourceCSE, "", cse.SectorMappingExact, true},
		{"upper-case variant", cse.Security{Symbol: "DIST.N0000", ShareClass: "N", CompanyName: "DISTILLERIES", Sector: "FOOD BEVERAGE & TOBACCO", SectorSource: cse.SectorSourceCSE},
			"Food, Beverage & Tobacco", cse.SectorSourceCSE, "FOOD BEVERAGE & TOBACCO", cse.SectorMappingExact, true},
		{"legacy label narrowed", cse.Security{Symbol: "HNBF.N0000", ShareClass: "N", CompanyName: "HNB FINANCE PLC", Sector: "Banks Finance & Insurance", SectorSource: cse.SectorSourceCSE},
			"Diversified Financials", cse.SectorSourceCSE, "Banks Finance & Insurance", cse.SectorMappingLegacy, true},
		{"unplaceable legacy label falls back to heuristic", cse.Security{Symbol: "TESS.N0000", ShareClass: "N", CompanyName: "TESS AGRO PLC", Sector: "Trading", SectorSource: cse.SectorSourceCSE},
			"Food, Beverage & Tobacco", cse.SectorSourceHeuristic, "Trading", "", true},
		{"heuristic real estate respelled", cse.Security{Symbol: "ZZ.N0000", ShareClass: "N", CompanyName: "ZZ LAND PLC", Sector: "Real Estate", SectorSource: cse.SectorSourceHeuristic},
			"Real Estate Management&Development", cse.SectorSourceHeuristic, "", "", true},
		{"warrant without CSE sector stays empty", cse.Security{Symbol: "ZZ.W0001", ShareClass: "W", CompanyName: "ZZ PLC"},
			"", "", "", "", false},
	}
	for _, c := range cases {
		sec := c.in
		changed := normalizeSector(&sec)
		if sec.Sector != c.wantSector || sec.SectorSource != c.wantSource || sec.SectorLabel != c.wantLabel || sec.SectorMapping != c.wantMa {
			t.Errorf("%s: got %q/%q/%q/%q", c.name, sec.Sector, sec.SectorSource, sec.SectorLabel, sec.SectorMapping)
		}
		if changed != c.changed {
			t.Errorf("%s: changed = %v", c.name, changed)
		}
		// Idempotent: a second pass changes nothing.
		if normalizeSector(&sec) {
			t.Errorf("%s: second pass changed %+v", c.name, sec)
		}
	}
}
