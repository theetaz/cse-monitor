package newsintel

import "testing"

// labelledHeadlines are real Sri Lankan business headlines (feeds of 2026-11-28 to 2026-12-05)
// labelled by hand for their likely read-through to listed equities. Ambiguous stories are
// labelled neutral.
var labelledHeadlines = []struct {
	text  string
	label string
}{
	{"IMF Unlocks USD 340Mn Disbursement; Urges Sri Lanka to Accelerate Reforms to Protect Hard-Won Gains", "positive"},
	{"IMF approves $340 million program funding for Sri Lanka", "positive"},
	{"Sri Lanka secures $340 mn IMF tranche after seventh EFF review", "positive"},
	{"Five reform benchmarks missed ahead of final IMF review", "negative"},
	{"Backs rate rise; urges CBSL to stay ready to tighten", "negative"},
	{"JXG secures double-notch upgrade to BBB+ investment grade rating from LRA", "positive"},
	{"Foreign investors pull $ 175 m from CSE in 10 months, most since 2021", "negative"},
	{"Sri Lanka's inflation climbs to 9.4% in November, nearly double the Central Bank's target", "negative"},
	{"Inflation hits 8.5%: Economist Steve Hanke takes aim at Sri Lanka's Central Bank", "negative"},
	{"Fuel import expenditure rises by 73.8% in October", "negative"},
	{"Govt tax revenue rises 15.4% to Rs. 4,655 billion in first ten months", "positive"},
	{"ASPI gains 4.8% in November as daily turnover more than doubles", "positive"},
	{"CSE extends recovery as foreign buying returns", "positive"},
	{"CSE ends November on a positive monthly note despite late pullback", "positive"},
	{"Bourse ends volatile week on negative note amid subdued trading", "negative"},
	{"CSE indices close lower as ASPI sheds 82 points", "negative"},
	{"Sanasa Life Insurance debt securities to remain on CSE watch list amid audit and going-concern concerns", "negative"},
	{"Sri Lanka's IMF safety net frays as reserves fall short", "negative"},
	{"Sri Lanka's inflation beast refuses to die as fuel prices surge", "negative"},
	{"Sri Lanka's central bank lifts key rate in surprise move as inflation spikes", "negative"},
	{"Sri Lanka Raises Policy Rate to Ensure Inflation Reaches Target", "negative"},
	{"Sri Lanka's Economic Rebound Holds Steady Amid External Shocks: Payden & Rygel", "positive"},
	{"ComBank retains No. 1 position in Business Today's new Top Corporates ranking", "neutral"},
	{"Lankem Developments to acquire controlling stake in Kotagala Plantations", "neutral"},
	{"CSE approves listing of CBC Finance's Rs. 1 Bn debenture issue", "neutral"},
	{"Sri Lanka rupee at 332.92/97 to US dollar spot, bond yields flat", "neutral"},
	{"Week ends in a mixed note", "neutral"},
	{"Seylan Bank opens 300th 'Pahasara' library in Piliyandala", "neutral"},
	{"IMF Executive Board concludes 2026 Article IV consultation with Sri Lanka", "neutral"},
	{"Sri Lanka unveils 2027 budget, targets 7% economic growth", "positive"},
	{"Deepening poverty and social inequality in Sri Lanka", "negative"},
	{"Sri Lanka: Hundreds of thousands of public sector workers hold sickout", "negative"},
	{"Train derails between Maradana and Fort railway stations", "negative"},
	{"CBSL warns public against AI-generated fake videos impersonating governor", "negative"},
	{"Sri Lanka rupee closes at 332.90/333.00 to US dollar spot, bond yields edge lower", "positive"},
	{"Inflation eases to 4.1% in October as food prices fall", "positive"},
	{"Profit falls 30% on higher finance costs", "negative"},
	{"Bank posts record profit, declares interim dividend", "positive"},
	{"Bank fails to secure approval for rights issue", "negative"},
	{"No power cuts planned this week, says CEB", "positive"},
	{"Tourist arrivals rise sharply in November", "positive"},
	{"Rupee depreciates further against US Dollar", "negative"},
	{"CBSL cuts policy rate by 50 basis points", "positive"},
	{"Government delays fuel price relief", "negative"},
	{"Plantation company swings to loss amid wage hike", "negative"},
	{"Hayleys reports strong growth in quarterly earnings", "positive"},
}

func TestSentimentLabelledSamples(t *testing.T) {
	correct := 0
	for _, c := range labelledHeadlines {
		got := ScoreText(c.text, "")
		if got.Label == c.label {
			correct++
		} else {
			t.Logf("miss: %q want %s got %s (%.2f) %+v", c.text, c.label, got.Label, got.Score, got.Hits)
		}
		if got.Method != SentimentMethod {
			t.Fatalf("method not labelled")
		}
	}
	acc := float64(correct) / float64(len(labelledHeadlines))
	t.Logf("accuracy %.2f on %d labelled headlines", acc, len(labelledHeadlines))
	if acc < 0.85 {
		t.Fatalf("accuracy %.2f below 0.85", acc)
	}
}

func TestSentimentNegationAndPolarity(t *testing.T) {
	cases := []struct {
		text string
		sign int
	}{
		{"Profit rises", 1},
		{"Inflation rises", -1},
		{"Inflation eases", 1},
		{"Company does not expect losses", 1},
		{"Bank fails to secure approval", -1},
		{"Tax revenue rises", 1},
		{"Costs surge sharply", -1},
	}
	for _, c := range cases {
		s := ScoreText(c.text, "").Score
		if (c.sign > 0 && s <= 0) || (c.sign < 0 && s >= 0) {
			t.Errorf("%q: score %.2f has the wrong sign", c.text, s)
		}
	}
	// intensifier and softener scale
	if a, b := ScoreText("Shares fall sharply", ""), ScoreText("Shares fall slightly", ""); a.Score >= b.Score {
		t.Errorf("sharply (%.2f) should be more negative than slightly (%.2f)", a.Score, b.Score)
	}
	// the summary counts less than the headline
	if h, s := ScoreText("Profit surges", ""), ScoreText("Company update", "Profit surges"); s.Score >= h.Score {
		t.Errorf("summary-only score %.2f should be below headline score %.2f", s.Score, h.Score)
	}
	if got := ScoreText("", ""); got.Score != 0 || got.Label != "neutral" {
		t.Errorf("empty text: %+v", got)
	}
}
