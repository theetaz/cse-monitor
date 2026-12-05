package announce

import "testing"

func TestClassifyCategories(t *testing.T) {
	cases := []struct {
		cat, remarks, side string
		event, sentiment   string
	}{
		{"CASH DIVIDEND", "", "", "cash_dividend", Positive},
		{"DIVIDEND ANNOUNCEMENT", "", "", "cash_dividend", Positive},
		{"SCRIP DIVIDEND (DATES)", "", "", "scrip_dividend", Neutral},
		{"RIGHTS ISSUE", "", "", "rights_issue", Negative},
		{"SUB-DIVISION OF SHARES", "", "", "bonus_split", Neutral},
		{"WATCH LIST - TRANSFERRED IN", "", "", "watch_list_in", Negative},
		{"WATCH LIST - TRANSFERRED OUT", "", "", "watch_list_out", Positive},
		{"TRADING HALTED", "", "", "trading_halt", Negative},
		{"TRADING HALT LIFTED", "", "", "trading_halt_lifted", Neutral},
		{"ERRATA TO THE FINANCIAL STATEMENT", "", "", "errata", Negative},
		{"DEALINGS BY DIRECTORS", "", "buy", "director_dealing", Positive},
		{"DEALINGS BY DIRECTORS", "", "sell", "director_dealing", Negative},
		{"DEALINGS BY DIRECTORS", "", "other", "director_dealing", Neutral},
		{"DEALINGS BY DIRECTORS", "Purchase of Shares by Director, Ms. M. M. Page", "", "director_dealing", Positive},
		{"DEALINGS BY DIRECTORS", "DEALINGS BY DIRECTOR", "", "director_dealing", Neutral},
		{"RATING REVIEW", "Fitch upgrades XYZ to A(lka); outlook stable", "", "rating", Positive},
		{"RATING REVIEW", "ICRA downgrades the issuer rating", "", "rating", Negative},
		{"RATING REVIEW", "Rating affirmed", "", "rating", Neutral},
		{"RESIGNATION OF CHAIRPERSON", "", "", "key_resignation", Negative},
		{"RETIREMENT OF THE CHIEF EXECUTIVE OFFICER", "", "", "key_resignation", Negative},
		{"APPOINTMENT OF CHIEF EXECUTIVE OFFICER", "", "", "board_change", Neutral},
		{"RESIGNATION OF DIRECTORS", "", "", "board_change", Neutral},
		{"EXTRAORDINARY GENERAL MEETING (INITIAL)", "", "", "meeting", Neutral},
		{"DEBENTURE ISSUE", "", "", "debt_issue", Neutral},
		{"NET ASSET VALUE", "", "", "results", Neutral},
		{"CORPORATE DISCLOSURE", "", "", "disclosure", Neutral},
		{"RELATED PARTY TRANSACTION", "", "", "related_party", Neutral},
		{"MANDATORY OFFER", "", "", "takeover_offer", Positive},
		{"SHARE REPURCHASE", "", "", "share_buyback", Positive},
		{"SOMETHING NEW", "", "", "other", Neutral},
	}
	for _, c := range cases {
		l := Classify(c.cat, c.remarks, c.side)
		if l.EventType != c.event || l.Sentiment != c.sentiment {
			t.Errorf("Classify(%q, %q, %q) = %s/%s, want %s/%s", c.cat, c.remarks, c.side, l.EventType, l.Sentiment, c.event, c.sentiment)
		}
		if l.Rule == "" || !l.Heuristic || l.Event == "" {
			t.Errorf("Classify(%q) missing rule/event: %+v", c.cat, l)
		}
	}
}

func TestRulesTableIsShowable(t *testing.T) {
	for _, ru := range Rules() {
		if ru.Event == "" || ru.Reason == "" || ru.Match == "" {
			t.Errorf("incomplete rule %+v", ru)
		}
	}
}
