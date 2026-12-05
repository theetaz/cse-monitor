package worldmkt

import (
	"sort"
	"strings"
)

// ExposureNote labels every product-to-company link on the trade view.
const ExposureNote = "Editorial mapping from HS chapter to CSE industry group, then the largest listed companies in that group by market capitalisation. It marks where exposure is plausible; it is not measured from company revenue and is not advice."

// chapterGroups maps HS chapters with a clear link to a CSE industry group.
// Chapters without a defensible listed-company link are left out.
var chapterGroups = map[string]struct {
	Group  string
	Reason string
}{
	"03": {"Food, Beverage & Tobacco", "fish and seafood processors"},
	"08": {"Food, Beverage & Tobacco", "coconut and fruit processors, plantations"},
	"09": {"Food, Beverage & Tobacco", "tea plantations and tea exporters"},
	"10": {"Food, Beverage & Tobacco", "rice millers and food processors"},
	"15": {"Food, Beverage & Tobacco", "coconut and palm oil producers"},
	"17": {"Food, Beverage & Tobacco", "sugar users and producers"},
	"19": {"Food, Beverage & Tobacco", "food manufacturers"},
	"22": {"Food, Beverage & Tobacco", "beverage producers"},
	"24": {"Food, Beverage & Tobacco", "tobacco"},
	"27": {"Energy", "fuel importers and distributors"},
	"30": {"Health Care Equipment & Services", "pharmaceutical importers and hospitals"},
	"39": {"Materials", "plastics manufacturers"},
	"40": {"Materials", "rubber product manufacturers"},
	"52": {"Consumer Durables & Apparel", "textile and apparel makers"},
	"55": {"Consumer Durables & Apparel", "textile and apparel makers"},
	"60": {"Consumer Durables & Apparel", "fabric makers"},
	"61": {"Consumer Durables & Apparel", "apparel exporters"},
	"62": {"Consumer Durables & Apparel", "apparel exporters"},
	"64": {"Consumer Durables & Apparel", "footwear makers"},
	"72": {"Materials", "steel users and fabricators"},
	"73": {"Capital Goods", "steel product fabricators"},
	"84": {"Capital Goods", "machinery and engineering"},
	"85": {"Capital Goods", "electrical engineering and cables"},
	"87": {"Retailing", "vehicle importers and dealers"},
	"25": {"Materials", "cement and construction materials"},
	"31": {"Materials", "fertiliser distributors"},
	"48": {"Materials", "paper and packaging"},
}

// ListedCompany is a candidate company for an exposure link.
type ListedCompany struct {
	Symbol    string  `json:"symbol"`
	Name      string  `json:"name"`
	Sector    string  `json:"sector"`
	MarketCap float64 `json:"marketCap"`
}

// Exposure links an HS chapter to a CSE industry group and its largest
// listed companies.
type Exposure struct {
	Group     string          `json:"group"`
	Reason    string          `json:"reason"`
	Companies []ListedCompany `json:"companies"`
}

// ExposureFor returns the exposure link of an HS chapter, picking up to
// `n` companies of the mapped group by market capitalisation, or nil when
// the chapter has no defensible mapping or no company in the group.
func ExposureFor(chapter string, universe []ListedCompany, n int) *Exposure {
	g, ok := chapterGroups[chapter]
	if !ok {
		return nil
	}
	var picks []ListedCompany
	for _, c := range universe {
		if strings.EqualFold(c.Sector, g.Group) && c.MarketCap > 0 {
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
	return &Exposure{Group: g.Group, Reason: g.Reason, Companies: picks}
}
