package newsintel

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"
)

// realHeadlines are real headlines from the configured feeds and Google News relays, collected
// on 2026-12-05. group names the story each belongs to (hand-labelled); "" means the headline is
// its own story. Tickers are what the tagger finds for the debenture listings.
var realHeadlines = []struct {
	group, source, at, title string
	tickers                  []string
}{
	{"imf", "Reuters", "2026-12-03T09:10:00Z", "IMF approves $340 million program funding for Sri Lanka - Reuters", nil},
	{"imf", "Rediff", "2026-12-03T12:00:00Z", "IMF Approves $340M for Sri Lanka Bailout, Total Reaches $2.7B - Rediff MoneyWiz", nil},
	{"imf", "Social News XYZ", "2026-12-03T13:20:00Z", "IMF board unlocks $340 million for Sri Lanka after seventh review - Social News XYZ", nil},
	{"imf", "Fibre2Fashion", "2026-12-04T05:00:00Z", "Sri Lanka secures $340 mn IMF tranche after seventh EFF review - Fibre2Fashion", nil},
	{"imf", "Tamil Guardian", "2026-12-03T18:00:00Z", "IMF releases US$340 million to Sri Lanka despite missed reserve target - Tamil Guardian", nil},
	{"imf", "Lanka Business Online", "2026-12-04T03:00:00Z", "IMF Unlocks USD 340Mn Disbursement; Urges Sri Lanka to Accelerate Reforms to Protect Hard-Won Gains", nil},
	{"imf", "Free Malaysia Today", "2026-12-03T15:00:00Z", "IMF hands Sri Lanka US$340mil loan instalment under bailout plan - Free Malaysia Today", nil},
	{"imf", "EconomyNext", "2026-12-03T10:30:00Z", "IMF approves $340mn for Sri Lanka despite reserve target miss - EconomyNext", nil},
	{"imf", "South Asian Herald", "2026-12-03T16:00:00Z", "IMF Board Unlocks $340 Million for Sri Lanka after Seventh Review - South Asian Herald", nil},
	{"fake", "Newswire", "2026-12-02T08:00:00Z", "Central Bank warns of fake AI-generated videos impersonating CBSL Governor - Newswire", nil},
	{"fake", "Ceylon Daily News", "2026-12-02T11:00:00Z", "CBSL warns public against AI-generated fake videos impersonating governor - Ceylon Daily News", nil},
	{"cpi", "Ceylon Daily News", "2026-11-28T09:00:00Z", "Sri Lanka's inflation climbs to 9.4% in November, nearly double the Central Bank's target - Ceylon Daily News", nil},
	{"cpi", "TradingView", "2026-11-28T06:00:00Z", "Sri Lanka's Colombo inflation tops forecasts at 9.4% as food, fuel costs climb - TradingView", nil},
	{"hanke", "Newswire", "2026-12-01T07:00:00Z", "Inflation hits 8.5%: Economist Steve Hanke takes aim at Sri Lanka's Central Bank - Newswire", nil},
	{"hanke", "Hiru News", "2026-12-01T10:00:00Z", "Economist Steve Hanke criticises Central Bank as Sri Lanka's inflation rises to 8.5% - Hiru News", nil},
	{"budget", "Bloomberg", "2026-11-14T09:00:00Z", "Sri Lanka Budget Targets Growth With IMF Bailout Nearing End - Bloomberg.com", nil},
	{"budget", "TradingView", "2026-11-14T10:00:00Z", "Sri Lanka Budget Seeks Growth as $3 Billion IMF Bailout Nears End - TradingView", nil},
	{"budget", "Bloomberg", "2026-11-14T13:00:00Z", "Sri Lanka Budget Targets Growth, Investment After Debt Crisis - Bloomberg", nil},
	{"rate", "Bloomberg", "2026-11-20T08:00:00Z", "Sri Lanka Raises Policy Rate to Ensure Inflation Reaches Target - Bloomberg", nil},
	{"rate", "TradingView", "2026-11-20T09:30:00Z", "Sri Lanka's central bank lifts key rate in surprise move as inflation spikes - TradingView", nil},
	{"", "EconomyNext", "2026-12-04T05:00:00Z", "Sri Lanka rupee at 333.05/25 to US dollar spot, bond yields steady - EconomyNext", nil},
	{"", "Daily FT", "2026-12-02T02:00:00Z", "Foreign investors pull $ 175 m from CSE in 10 months, most since 2021 | Daily FT - newspaper - Magzter", nil},
	{"", "Hiru News", "2026-12-02T09:00:00Z", "CSE approves listing of CBC Finance's Rs. 1 Bn debenture issue - Hiru News", []string{"CFIN.N0000"}},
	{"", "Hiru News", "2026-12-02T09:30:00Z", "CSE approves listing of Merchant Bank's Rs. 1 Bn debenture issue - Hiru News", []string{"MBSL.N0000"}},
	{"", "Hiru News", "2026-12-03T09:30:00Z", "CSE approves listing of Rs. 5 Bn debenture issue of Asia Asset Finance - Hiru News", []string{"AAF.N0000"}},
	{"", "Hiru News", "2026-12-03T11:00:00Z", "L B Finance PLC plans Rs. 7 billion debenture issue - Hiru News", []string{"LFIN.N0000"}},
	{"", "The Morning", "2026-12-02T04:00:00Z", "WindForce to raise Rs 5.5 b in rights issue to fund clean energy expansion - The Morning", []string{"WIND.N0000"}},
	{"", "Ada Derana", "2026-12-02T12:00:00Z", "Fuel import expenditure rises by 73.8% in October - Ada Derana", nil},
	{"", "Ada Derana", "2026-12-04T12:00:00Z", "Govt tax revenue rises 15.4% to Rs. 4,655 billion in first ten months", nil},
	{"", "IntelliNews", "2026-12-04T08:00:00Z", "Sri Lanka's IMF safety net frays as reserves fall short - IntelliNews", nil},
	{"", "Asia Times", "2026-12-04T07:00:00Z", "Ready or not, Sri Lanka tightens up for an IMF exit - Asia Times", nil},
	{"", "Ada Derana", "2026-12-04T13:00:00Z", "Train derails between Maradana and Fort railway stations", nil},
	{"", "Daily Mirror", "2026-12-04T03:00:00Z", "Tea auction offerings fall to 5.1 M/Kgs after Deepavali break", nil},
	{"", "Island", "2026-12-04T03:30:00Z", "Lankem Developments to acquire controlling stake in Kotagala Plantations", nil},
	{"", "Daily Mirror", "2026-12-04T04:00:00Z", "Backs rate rise; urges CBSL to stay ready to tighten", nil},
}

func realDocs(t *testing.T) []Doc {
	t.Helper()
	docs := make([]Doc, len(realHeadlines))
	for i, h := range realHeadlines {
		at, err := time.Parse(time.RFC3339, h.at)
		if err != nil {
			t.Fatal(err)
		}
		docs[i] = Doc{ID: fmt.Sprintf("d%02d", i), Title: h.title, Published: at, Tickers: h.tickers}
	}
	return docs
}

func TestClusterRealHeadlines(t *testing.T) {
	docs := realDocs(t)
	keys := Cluster(docs, ClusterOptions{})
	// pairwise precision and recall against the hand labels
	var tp, fp, fn int
	for i := range docs {
		for j := i + 1; j < len(docs); j++ {
			same := realHeadlines[i].group != "" && realHeadlines[i].group == realHeadlines[j].group
			got := keys[docs[i].ID] == keys[docs[j].ID]
			switch {
			case same && got:
				tp++
			case !same && got:
				fp++
				t.Errorf("false merge: %q + %q", docs[i].Title, docs[j].Title)
			case same && !got:
				fn++
				t.Logf("missed pair: %q + %q", docs[i].Title, docs[j].Title)
			}
		}
	}
	recall := float64(tp) / float64(tp+fn)
	t.Logf("pairs: tp=%d fp=%d fn=%d recall=%.2f", tp, fp, fn, recall)
	if recall < 0.9 {
		t.Errorf("pairwise recall %.2f below 0.9", recall)
	}
	// every labelled story is one cluster
	groups := map[string]map[string]bool{}
	for i, h := range realHeadlines {
		if h.group == "" {
			continue
		}
		if groups[h.group] == nil {
			groups[h.group] = map[string]bool{}
		}
		groups[h.group][keys[docs[i].ID]] = true
	}
	var names []string
	for g := range groups {
		names = append(names, g)
	}
	sort.Strings(names)
	for _, g := range names {
		if len(groups[g]) != 1 {
			t.Errorf("story %q split into %d clusters", g, len(groups[g]))
		}
	}
}

func TestClusterStableAndWindowed(t *testing.T) {
	docs := realDocs(t)
	first := Cluster(docs, ClusterOptions{})
	// re-running with the keys preset changes nothing, and a new relay joins the existing story
	for i := range docs {
		docs[i].ClusterKey = first[docs[i].ID]
	}
	at, _ := time.Parse(time.RFC3339, "2026-12-04T09:00:00Z")
	docs = append(docs, Doc{ID: "new", Title: "IMF approves USD 340 million for Sri Lanka after seventh review - Daily FT", Published: at})
	second := Cluster(docs, ClusterOptions{})
	for id, k := range first {
		if second[id] != k {
			t.Fatalf("key of %s changed from %s to %s", id, k, second[id])
		}
	}
	if second["new"] != first["d00"] {
		t.Errorf("new relay did not join the IMF story: %s vs %s", second["new"], first["d00"])
	}

	// the same weekly headline a week apart is two stories
	a, _ := time.Parse(time.RFC3339, "2026-11-27T12:00:00Z")
	b := a.Add(7 * 24 * time.Hour)
	k := Cluster([]Doc{{ID: "w1", Title: "Week ends in a mixed note", Published: a}, {ID: "w2", Title: "Week ends in a mixed note", Published: b}}, ClusterOptions{})
	if k["w1"] == k["w2"] {
		t.Errorf("weekly headline a week apart was merged")
	}
	// the same link always joins inside the window
	k = Cluster([]Doc{{ID: "l1", Title: "Alpha beta gamma", Link: "ft.lk/x/1", Published: a},
		{ID: "l2", Title: "Completely different words", Link: "ft.lk/x/1", Published: a.Add(time.Hour)}}, ClusterOptions{})
	if k["l1"] != k["l2"] {
		t.Errorf("same link not merged")
	}
}

func TestSimilarityTokens(t *testing.T) {
	got := strings.Join(SimilarityTokens("IMF hands Sri Lanka US$340mil loan instalment under bailout plan - Free Malaysia Today"), " ")
	for _, want := range []string{"imf", "340", "fund", "approve"} {
		if !strings.Contains(" "+got+" ", " "+want+" ") {
			t.Errorf("tokens %q missing %q", got, want)
		}
	}
	if strings.Contains(got, "malaysia") {
		t.Errorf("publisher tail not stripped: %q", got)
	}
}
