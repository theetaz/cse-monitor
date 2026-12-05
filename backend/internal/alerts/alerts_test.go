package alerts

import (
	"errors"
	"strings"
	"testing"
)

func fp(v float64) *float64 { return &v }

func TestNormalizeDefaultsAndValidation(t *testing.T) {
	r := Rule{Kind: "", Symbol: " jkh.n0000 ", Condition: "above", Threshold: 200}
	if err := Normalize(&r); err != nil {
		t.Fatal(err)
	}
	if r.Kind != KindPrice || r.Scope != ScopeSymbol || r.Repeat != RepeatOnce || r.Symbol != "JKH.N0000" {
		t.Fatalf("defaults not applied: %+v", r)
	}

	bad := []Rule{
		{Kind: "nope", Symbol: "A"},
		{Kind: KindPrice, Symbol: "", Condition: "above", Threshold: 1},
		{Kind: KindPrice, Symbol: "A", Condition: "sideways", Threshold: 1},
		{Kind: KindPrice, Symbol: "A", Condition: "above", Threshold: 0},
		{Kind: KindPrice, Scope: ScopeWatchlist, Condition: "above", Threshold: 1},
		{Kind: KindRSI, Symbol: "A", Condition: "above", Threshold: 120},
		{Kind: KindPctMove, Scope: ScopeMarket, Threshold: 5},
		{Kind: KindCrossing, Scope: ScopeMarket, Threshold: 10},
		{Kind: KindPctMove, Symbol: "A", Threshold: 5, Repeat: "hourly"},
	}
	for i, b := range bad {
		if err := Normalize(&b); !errors.Is(err, ErrInvalid) {
			t.Errorf("case %d: want ErrInvalid, got %v", i, err)
		}
	}

	bulk := Rule{Kind: KindPctMove, Scope: ScopePortfolio, Symbol: "IGNORED", Threshold: 5}
	if err := Normalize(&bulk); err != nil {
		t.Fatal(err)
	}
	if bulk.Symbol != "" || bulk.Condition != "either" || bulk.Repeat != RepeatDaily {
		t.Fatalf("bulk normalisation wrong: %+v", bulk)
	}

	g := Rule{Kind: KindGraham, Symbol: "A", Threshold: 0}
	if err := Normalize(&g); err != nil || g.Threshold != 0 || g.Condition != "number" {
		t.Fatalf("graham with zero tolerance must stay zero: %+v %v", g, err)
	}
}

func TestCheckPriceAndLevels(t *testing.T) {
	s := Snapshot{Symbol: "JKH.N0000", Price: 215.5, PrevClose: 200, PctChange: 7.75}
	if res := Check(Rule{Kind: KindPrice, Condition: "above", Threshold: 215}, s); !res.Hit ||
		res.Message != "JKH.N0000 at LKR 215.50 (target ≥ LKR 215.00)" {
		t.Fatalf("price above: %+v", res)
	}
	if res := Check(Rule{Kind: KindPrice, Condition: "below", Threshold: 215}, s); res.Hit {
		t.Fatal("price below should not hit")
	}
	if res := Check(Rule{Kind: KindLevel, Condition: "below", Threshold: 216, Params: Params{Label: "March low"}}, s); !res.Hit ||
		!strings.Contains(res.Message, "support (March low)") {
		t.Fatalf("support break: %+v", res)
	}
	if res := Check(Rule{Kind: KindPrice, Condition: "above", Threshold: 1}, Snapshot{Symbol: "X"}); res.Unavailable == "" {
		t.Fatal("no price must be unavailable, not a hit")
	}
}

func TestCheckTechnicals(t *testing.T) {
	s := Snapshot{Symbol: "A", Price: 105, PrevClose: 100, PctChange: 5, Turnover: 9e6,
		TurnoverSurge: fp(4.5), High52W: fp(104), Low52W: fp(60), RSI14: fp(72),
		SMA50: fp(100), SMA200: fp(110), CrossState: "golden_cross", CrossDate: "2026-12-01"}
	cases := []struct {
		r    Rule
		want bool
	}{
		{Rule{Kind: KindPctMove, Condition: "up", Threshold: 5}, true},
		{Rule{Kind: KindPctMove, Condition: "down", Threshold: 5}, false},
		{Rule{Kind: KindPctMove, Condition: "either", Threshold: 5.01}, false},
		{Rule{Kind: KindVolumeSpike, Threshold: 3}, true},
		{Rule{Kind: KindVolumeSpike, Threshold: 5}, false},
		{Rule{Kind: KindHigh52W}, true},
		{Rule{Kind: KindLow52W}, false},
		{Rule{Kind: KindRSI, Condition: "above", Threshold: 70}, true},
		{Rule{Kind: KindRSI, Condition: "below", Threshold: 30}, false},
		{Rule{Kind: KindMACross, Condition: "price_above_sma50"}, true},
		{Rule{Kind: KindMACross, Condition: "price_above_sma200"}, false},
		{Rule{Kind: KindMACross, Condition: "price_below_sma200"}, true},
		{Rule{Kind: KindMACross, Condition: "golden_cross"}, true},
		{Rule{Kind: KindMACross, Condition: "death_cross"}, false},
	}
	for _, c := range cases {
		if got := Check(c.r, s); got.Hit != c.want || got.Unavailable != "" {
			t.Errorf("%s/%s: hit=%v unavailable=%q, want %v", c.r.Kind, c.r.Condition, got.Hit, got.Unavailable, c.want)
		}
	}
	if res := Check(Rule{Kind: KindRSI, Condition: "above", Threshold: 70}, Snapshot{Symbol: "B", Price: 1}); res.Unavailable == "" {
		t.Fatal("missing RSI must be unavailable")
	}
}

func TestCheckValuation(t *testing.T) {
	// Hand-worked: EPS 10, BVPS 90 → Graham number √(22.5 × 10 × 90) = √20250 = 142.30.
	s := Snapshot{Symbol: "V", Price: 148, GrahamNumber: fp(142.30), PE: fp(6), PB: fp(0.9),
		DY: fp(7.2), PEMedian: fp(8), PBMedian: fp(0.8), Sector: "Banks"}
	if res := Check(Rule{Kind: KindGraham, Condition: "number", Threshold: 5}, s); !res.Hit {
		t.Fatalf("148 is within 5%% of 142.30 (limit 149.42): %+v", res)
	}
	if res := Check(Rule{Kind: KindGraham, Condition: "number", Threshold: 0}, s); res.Hit {
		t.Fatal("148 is above the Graham number")
	}
	if res := Check(Rule{Kind: KindGraham, Condition: "intrinsic", Threshold: 0}, s); res.Unavailable == "" {
		t.Fatal("missing intrinsic value must be unavailable")
	}
	if !Check(Rule{Kind: KindPEBelow, Threshold: 6}, s).Hit || Check(Rule{Kind: KindPBBelow, Threshold: 0.8}, s).Hit {
		t.Fatal("P/E / P/B thresholds wrong")
	}
	if !Check(Rule{Kind: KindPESector, Threshold: 1}, s).Hit {
		t.Fatal("P/E 6 < median 8")
	}
	if Check(Rule{Kind: KindPBSector, Threshold: 1}, s).Hit {
		t.Fatal("P/B 0.9 is above median 0.8")
	}
	if !Check(Rule{Kind: KindPESector, Threshold: 0.8}, s).Hit || Check(Rule{Kind: KindPESector, Threshold: 0.7}, s).Hit {
		t.Fatal("P/E 6 hits 0.8 × 8 = 6.4 but not 0.7 × 8 = 5.6")
	}
	if !Check(Rule{Kind: KindDYAbove, Threshold: 7}, s).Hit {
		t.Fatal("yield 7.2 ≥ 7")
	}
	loss := Snapshot{Symbol: "L", Price: 10, PE: fp(-4)}
	if res := Check(Rule{Kind: KindPEBelow, Threshold: 10}, loss); res.Hit || res.Unavailable == "" {
		t.Fatal("a negative P/E must never match")
	}
}

func TestDecideRepeatModes(t *testing.T) {
	r := Rule{ID: 7, Kind: KindPrice, Condition: "above", Threshold: 100}
	hit := Result{Hit: true, Value: 101, Title: "t", Message: "m"}
	miss := Result{Hit: false}

	r.Repeat = RepeatOnce
	if d := Decide(r, hit, State{}, "2026-12-04", "2026-12-01"); !d.Fire || d.Key != "once" {
		t.Fatalf("once: %+v", d)
	}

	r.Repeat = RepeatDaily
	if d := Decide(r, hit, State{}, "2026-12-04", "2026-12-01"); !d.Fire || d.Key != "d:2026-12-04" {
		t.Fatalf("daily: %+v", d)
	}

	// Every cross: fire on the rising edge only, with a fresh sequence number.
	r.Repeat = RepeatEvery
	d1 := Decide(r, hit, State{}, "2026-12-04", "")
	if !d1.Fire || d1.Key != "e:1" || !d1.Changed || d1.State.Seq != 1 || !d1.State.Hit {
		t.Fatalf("first edge: %+v", d1)
	}
	d2 := Decide(r, hit, d1.State, "2026-12-04", "")
	if d2.Fire || d2.Changed {
		t.Fatalf("still above must not fire or write: %+v", d2)
	}
	d3 := Decide(r, miss, d2.State, "2026-12-04", "")
	if d3.Fire || !d3.Changed || d3.State.Hit {
		t.Fatalf("falling edge: %+v", d3)
	}
	d4 := Decide(r, hit, d3.State, "2026-12-04", "")
	if !d4.Fire || d4.Key != "e:2" {
		t.Fatalf("second rising edge: %+v", d4)
	}

	if d := Decide(r, Result{Unavailable: "no RSI"}, d4.State, "2026-12-04", ""); d.Fire || d.Changed {
		t.Fatalf("unavailable must be a no-op: %+v", d)
	}
}

func TestDecideRoundLevel(t *testing.T) {
	r := Rule{ID: 1, Kind: KindRoundLevel, Condition: "either", Threshold: 10, Repeat: RepeatEvery}
	check := func(price float64) Result { return Check(r, Snapshot{Symbol: "R", Price: price}) }

	d := Decide(r, check(198), State{}, "2026-12-04", "")
	if d.Fire || !d.Changed || d.State.Level == nil || *d.State.Level != 19 {
		t.Fatalf("first sighting only records: %+v", d)
	}
	d = Decide(r, check(203), d.State, "2026-12-04", "")
	if !d.Fire || d.Title != "R crossed above LKR 200" || d.Key != "e:1" {
		t.Fatalf("crossing up 200: %+v", d)
	}
	d = Decide(r, check(201), d.State, "2026-12-04", "")
	if d.Fire || d.Changed {
		t.Fatalf("same band: %+v", d)
	}
	d = Decide(r, check(189.5), d.State, "2026-12-04", "")
	if !d.Fire || d.Title != "R crossed below LKR 190" || d.Key != "e:2" {
		t.Fatalf("crossing down two bands reports the furthest level crossed: %+v", d)
	}

	up := Rule{ID: 2, Kind: KindRoundLevel, Condition: "up", Threshold: 10, Repeat: RepeatEvery}
	st := State{Known: true, Level: fp(20)}
	if d := Decide(up, Check(up, Snapshot{Symbol: "R", Price: 195}), st, "d", ""); d.Fire || !d.Changed {
		t.Fatalf("down move on an up-only rule records but does not fire: %+v", d)
	}
}

func TestDecideGoldenCrossIgnoresOldCrosses(t *testing.T) {
	r := Rule{ID: 3, Kind: KindMACross, Condition: "golden_cross", Repeat: RepeatEvery}
	s := Snapshot{Symbol: "G", Price: 50, CrossState: "golden_cross", CrossDate: "2026-11-20"}
	if d := Decide(r, Check(r, s), State{}, "2026-12-04", "2026-12-01"); d.Fire {
		t.Fatalf("a cross before the rule existed must not fire: %+v", d)
	}
	s.CrossDate = "2026-12-03"
	d := Decide(r, Check(r, s), State{}, "2026-12-04", "2026-12-01")
	if !d.Fire || d.Key != "x:2026-12-03" {
		t.Fatalf("new cross: %+v", d)
	}
}

func TestDecideCrossingIsDaily(t *testing.T) {
	r := Rule{ID: 4, Kind: KindCrossing, Threshold: 0, Repeat: RepeatEvery}
	s := Snapshot{Symbol: "C", Price: 10, CrossingVolume: 1000, CrossingValue: 10000}
	d := Decide(r, Check(r, s), State{Known: true, Hit: true}, "2026-12-04", "")
	if !d.Fire || d.Key != "d:2026-12-04" {
		t.Fatalf("crossing keyed by session: %+v", d)
	}
	if d := Decide(r, Check(r, Snapshot{Symbol: "C", Price: 10}), State{}, "2026-12-04", ""); d.Fire {
		t.Fatal("no crossing, no fire")
	}
}

func TestClassify(t *testing.T) {
	cases := map[string]string{
		"CASH DIVIDEND":                                 CatDividend,
		"DEALINGS BY DIRECTORS":                         CatDirectorDealing,
		"RIGHTS ISSUE":                                  CatRights,
		"SUB-DIVISION OF SHARES":                        CatRights,
		"INTERIM FINANCIAL STATEMENTS":                  CatFinancials,
		"TRANSFER TO WATCH LIST":                        CatRegulatory,
		"INITIAL PUBLIC OFFERING":                       CatListing,
		"ANNUAL GENERAL MEETING":                        CatAGM,
		"CHANGES TO THE BOARD":                          CatOther,
		"Notice of Extraordinary General Meeting (EGM)": CatAGM,
	}
	for in, want := range cases {
		if got := Classify(in); got != want {
			t.Errorf("Classify(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestMatchItem(t *testing.T) {
	ann := Item{Source: SourceAnnouncement, ID: 9, Symbol: "JKH.N0000", Category: CatDividend, Title: "CASH DIVIDEND"}
	r := Rule{ID: 1, Kind: KindAnnouncement, Scope: ScopeSymbol, Symbol: "JKH.X0000", Condition: CatDividend, Repeat: RepeatEvery}
	if sym, ok := MatchItem(r, ann, []string{r.Symbol}); !ok || sym != "JKH.X0000" {
		t.Fatalf("same issuer, other share class should match: %v %v", sym, ok)
	}
	r.Condition = CatRights
	if _, ok := MatchItem(r, ann, []string{"JKH.X0000"}); ok {
		t.Fatal("category filter ignored")
	}
	r.Condition = CatAny
	if _, ok := MatchItem(r, ann, []string{"COMB.N0000"}); ok {
		t.Fatal("other issuer matched")
	}
	m := Rule{Kind: KindAnnouncement, Scope: ScopeMarket, Condition: CatDividend}
	if sym, ok := MatchItem(m, ann, nil); !ok || sym != "JKH.N0000" {
		t.Fatal("market scope should match any symbol")
	}
	fil := Item{Source: SourceFiling, ID: 3, Symbol: "COMB.N0000", Category: "annual"}
	f := Rule{Kind: KindFiling, Scope: ScopePortfolio, Condition: "quarterly"}
	if _, ok := MatchItem(f, fil, []string{"COMB.N0000"}); ok {
		t.Fatal("quarterly rule matched an annual report")
	}
	f.Condition = CatAny
	if _, ok := MatchItem(f, fil, []string{"COMB.N0000"}); !ok {
		t.Fatal("any-report rule should match")
	}
	if _, ok := MatchItem(f, ann, []string{"JKH.N0000"}); ok {
		t.Fatal("filing rule matched an announcement")
	}
	if k := ItemKey(Rule{Repeat: RepeatEvery}, fil, "2026-12-04"); k != "fin:3" {
		t.Fatalf("item key %s", k)
	}
	if !TopicMatches(CatFinancials, fil) || TopicMatches(CatFinancials, Item{Source: SourceAnnouncement, Category: CatFinancials}) {
		t.Fatal("financials topic must use the filings feed only")
	}
}

func TestDescribe(t *testing.T) {
	cases := map[string]Rule{
		"JKH.N0000 ≥ LKR 215":                            {Kind: KindPrice, Scope: ScopeSymbol, Symbol: "JKH.N0000", Condition: "above", Threshold: 215},
		"any holding moves up or down 5% today":          {Kind: KindPctMove, Scope: ScopePortfolio, Condition: "either", Threshold: 5},
		"Crossing in any stock worth ≥ LKR 25mn":         {Kind: KindCrossing, Scope: ScopeMarket, Threshold: 25e6},
		"COMB.N0000 P/E below its sector median":         {Kind: KindPESector, Scope: ScopeSymbol, Symbol: "COMB.N0000", Threshold: 1},
		"Dividend announcement from any watchlist stock": {Kind: KindAnnouncement, Scope: ScopeWatchlist, Condition: CatDividend},
	}
	for want, r := range cases {
		if got := Describe(r); got != want {
			t.Errorf("Describe = %q, want %q", got, want)
		}
	}
}

func TestTitleKeysForTranslation(t *testing.T) {
	s := Snapshot{Symbol: "JKH.N0000", Price: 215.5, PrevClose: 200, PctChange: 7.75}
	res := Check(Rule{Kind: KindLevel, Condition: "below", Threshold: 216, Params: Params{Label: "March low"}}, s)
	if res.TitleKey != "level_support_label" || res.TitleArgs["symbol"] != "JKH.N0000" || res.TitleArgs["label"] != "March low" || res.TitleArgs["level"] != "216.00" {
		t.Fatalf("level key: %q %v", res.TitleKey, res.TitleArgs)
	}
	if res := Check(Rule{Kind: KindPctMove, Condition: "up", Threshold: 5}, s); res.TitleKey != "pct_move" || res.TitleArgs["pct"] != "+7.75" {
		t.Fatalf("pct key: %q %v", res.TitleKey, res.TitleArgs)
	}
	d := Decide(Rule{Kind: KindPrice, Condition: "above", Threshold: 215, Repeat: RepeatOnce}, Check(Rule{Kind: KindPrice, Condition: "above", Threshold: 215}, s), State{}, "2026-12-04", "")
	if d.TitleKey != "price_above" || d.TitleArgs["level"] != "215.00" || d.Title != "JKH.N0000 price above 215.00" {
		t.Fatalf("decision carries the key and keeps the English title: %+v", d)
	}

	r := Rule{ID: 1, Kind: KindRoundLevel, Condition: "either", Threshold: 10, Repeat: RepeatEvery}
	d = Decide(r, Check(r, Snapshot{Symbol: "R", Price: 203}), State{Known: true, Level: fp(19)}, "2026-12-04", "")
	if !d.Fire || d.TitleKey != "round_above" || d.TitleArgs["level"] != "200" {
		t.Fatalf("round level key: %+v", d)
	}
}
