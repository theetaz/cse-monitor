package screener

import (
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// SL20Lines turns the CSE constituent list into the set of lines flagged as S&P SL20 members, one
// per company. CSE lists both share classes of a company whose voting and non-voting lines are in
// the basket (CIC, COMB and HNB: 23 rows for 20 companies); the voting line stands for the
// company, and the non-voting line is kept only when it is the company's sole listed constituent.
func SL20Lines(symbols []string) map[string]bool {
	voting := map[string]bool{}
	for _, s := range symbols {
		s = strings.ToUpper(strings.TrimSpace(s))
		if cse.ParseShareClass(s).Code == "N" {
			voting[cse.CompanyCode(s)] = true
		}
	}
	out := make(map[string]bool, len(symbols))
	for _, s := range symbols {
		s = strings.ToUpper(strings.TrimSpace(s))
		if s == "" {
			continue
		}
		if cse.ParseShareClass(s).Code != "N" && voting[cse.CompanyCode(s)] {
			continue
		}
		out[s] = true
	}
	return out
}
