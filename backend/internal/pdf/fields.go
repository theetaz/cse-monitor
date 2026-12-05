package pdf

import (
	"regexp"
	"strings"
)

// Field names stored in filing_facts. Monetary fields are in LKR; per-share fields in LKR per share.
const (
	FieldRevenue          = "revenue"
	FieldGrossIncome      = "gross_income"        // banks / finance companies
	FieldNetInterest      = "net_interest_income" // banks / finance companies
	FieldGWP              = "gross_written_premium"
	FieldNetEarnedPremium = "net_earned_premium"
	FieldGrossProfit      = "gross_profit"
	FieldOperatingProfit  = "operating_profit"
	FieldPBT              = "profit_before_tax"
	FieldProfit           = "profit_for_period"
	FieldProfitParent     = "profit_attributable_to_owners"
	FieldEPSBasic         = "eps_basic"
	FieldEPSDiluted       = "eps_diluted"
	FieldNAVPS            = "nav_per_share"
	FieldEquityParent     = "equity_attributable_to_owners"
	FieldTotalEquity      = "total_equity"
	FieldNCI              = "non_controlling_interest"
	FieldTotalAssets      = "total_assets"
)

// PerShareField reports whether a field is quoted per share (and therefore never scaled by Rs.'000).
func PerShareField(f string) bool {
	return f == FieldEPSBasic || f == FieldEPSDiluted || f == FieldNAVPS
}

// IsBalanceField reports whether a field is a point-in-time (statement of financial position) value.
func IsBalanceField(f string) bool {
	switch f {
	case FieldNAVPS, FieldEquityParent, FieldTotalEquity, FieldNCI, FieldTotalAssets:
		return true
	}
	return false
}

var (
	rsParenRe    = regexp.MustCompile(`\(\s*(?:rs|lkr)\.?\s*(?:'?000s?)?\s*\)`)
	rsTailRe     = regexp.MustCompile(`\s(?:rs|lkr)\.?\s*$`)
	lossParenRe  = regexp.MustCompile(`\s*/?\s*\(\s*loss(?:es)?\s*\)\s*/?\s*`)
	lossSlashRe  = regexp.MustCompile(`\b(profit|earnings?)\s*/\s*loss\b|\bloss\s*/\s*(profit|earnings?)\b`)
	leadNoiseRe  = regexp.MustCompile(`^(?:less|add|add\s*/\s*\(?less\)?|add/less)\s*:\s*|^[-–•*]+\s*`)
	noteRefRe    = regexp.MustCompile(`\s*\(\s*note\s*\d+[a-z.]*\s*\)`)
	multiSpaceRe = regexp.MustCompile(`\s+`)
)

// normLabel lower-cases a statement row label and strips currency markers, "(loss)" qualifiers
// and leading "Less:" style prefixes so label variants collapse to one canonical form.
func normLabel(label string) string {
	s := strings.ToLower(label)
	s = strings.NewReplacer("’", "'", "‘", "'", "`", "'", "&", " and ", "–", "-", "—", "-").Replace(s)
	s = rsParenRe.ReplaceAllString(s, " ")
	s = noteRefRe.ReplaceAllString(s, " ")
	s = lossParenRe.ReplaceAllString(s, " ")
	s = lossSlashRe.ReplaceAllStringFunc(s, func(m string) string {
		if strings.HasPrefix(m, "loss") {
			return strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(m, "loss"), "/"))
		}
		return strings.TrimSpace(strings.SplitN(m, "/", 2)[0])
	})
	s = multiSpaceRe.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	s = leadNoiseRe.ReplaceAllString(s, "")
	s = rsTailRe.ReplaceAllString(s, "")
	s = strings.Trim(s, " :;,.-")
	s = multiSpaceRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

type labelRule struct {
	re       *regexp.Regexp
	priority int
}

func rules(pairs ...any) []labelRule {
	var out []labelRule
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, labelRule{re: regexp.MustCompile(pairs[i].(string)), priority: pairs[i+1].(int)})
	}
	return out
}

// statementField describes which statement a field lives in and how its row labels look.
type statementField struct {
	Name  string
	Kind  string // "income" | "balance"
	Rules []labelRule
}

var statementFields = []statementField{
	{FieldRevenue, "income", rules(
		`^total revenue$`, 0,
		`^(?:net )?revenue$`, 0,
		`^(?:net )?turnover$`, 0,
		`^revenue from operations$`, 0,
		`^gross revenue$`, 0,
		`^(?:revenue ?/ ?turnover|turnover ?/ ?revenue)$`, 0,
		`^(?:net )?sales$`, 1,
		`^revenue from contracts? with customers$`, 2,
		`^insurance revenue$`, 3,
		`^total income$`, 4,
	)},
	{FieldGrossIncome, "income", rules(`^(?:total )?gross income$`, 0)},
	{FieldNetInterest, "income", rules(`^net interest income$`, 0)},
	{FieldGWP, "income", rules(`^gross written premiums?$`, 0, `^gross written premiums? \(gwp\)$`, 0)},
	{FieldNetEarnedPremium, "income", rules(`^net earned premiums?$`, 0)},
	{FieldGrossProfit, "income", rules(`^gross profit$`, 0)},
	{FieldOperatingProfit, "income", rules(
		`^(?:results|profit|loss) from operating activities$`, 0,
		`^operating profit$`, 0,
		`^(?:profit|loss) from operations$`, 1,
	)},
	{FieldPBT, "income", rules(
		`^(?:net )?(?:profit|loss) before (?:income )?tax(?:ation|es)?(?: expenses?)?(?: for the (?:period|year))?$`, 0,
		`^(?:net )?(?:profit|loss) before (?:income )?tax(?:ation|es)?(?: expenses?)?(?: for the (?:period|year))? from continuing operations$`, 1,
	)},
	{FieldProfit, "income", rules(
		`^(?:net )?(?:profit|loss) for the (?:period|year|quarter|half[- ]year|three months|six months|nine months)$`, 0,
		`^(?:net )?(?:profit|loss) for the (?:period|year|quarter|half[- ]year|three months|six months|nine months) from continuing operations$`, 1,
		`^(?:net )?(?:profit|loss) after (?:income )?tax(?:ation|es)?(?: expenses?)?(?: for the (?:period|year|quarter))?$`, 0,
		`^net (?:profit|loss)$`, 2,
	)},
	{FieldProfitParent, "income", rules(
		`^(?:net )?(?:profit|loss)(?: for the (?:period|year))? attributable to (?:the )?(?:equity holders|owners|shareholders|equity shareholders) of (?:the )?(?:parent|company|bank|holding company)$`, 0,
	)},
	{FieldEPSBasic, "income", nil},   // matched by matchEPS
	{FieldEPSDiluted, "income", nil}, // matched by matchEPS
	{FieldNAVPS, "balance", rules(
		`net assets?(?: value)? per (?:ordinary )?share`, 0,
		`^nav per share$`, 0,
	)},
	{FieldEquityParent, "balance", rules(
		`^(?:total )?(?:equity|capital and reserves|shareholders' funds) attributable to (?:the )?(?:equity holders|owners|shareholders|equity shareholders) of (?:the )?(?:parent|company|bank|holding company)$`, 0,
		`^total equity attributable to (?:the )?(?:equity holders|owners|shareholders)$`, 0,
		`^(?:total )?shareholders'? funds$`, 1,
	)},
	{FieldTotalEquity, "balance", rules(`^total equity$`, 0, `^total shareholders'? equity$`, 0)},
	{FieldNCI, "balance", rules(`^non[- ]?controlling interests?$`, 0, `^minority interests?$`, 0)},
	{FieldTotalAssets, "balance", rules(`^total assets$`, 0)},
}

var (
	epsPhraseRe     = regexp.MustCompile(`\b(?:earnings?|profit|loss|eps)\b.*\bper\b.*\bshare\b|^(?:basic |diluted )?eps\b|\beps\)?$`)
	epsBareBasicRe  = regexp.MustCompile(`^(?:basic|basic ?/ ?diluted|basic and diluted|basic/ diluted)(?: eps| earnings per share)?$`)
	epsBareDilRe    = regexp.MustCompile(`^diluted(?: eps| earnings per share)?$`)
	epsBlockRowRe   = regexp.MustCompile(`^(basic|diluted)\b[ ,/-]*(?:and diluted\b)?[ ,]*(?:profit|loss|earnings)\b`)
	ownersRowRe     = regexp.MustCompile(`^(?:the )?(?:equity )?(?:holders|owners|shareholders|equity shareholders)(?: of)? (?:the )?(?:parent|company|bank|holding company)(?: plc)?$`)
	attributableRe  = regexp.MustCompile(`\battributable\b`)
	comprehensiveRe = regexp.MustCompile(`\bcomprehensive\b`)
)

// matchEPS classifies earnings-per-share labels. It returns the field, priority and whether the
// label is only a heading (e.g. "Earnings per share" followed by "Basic"/"Diluted" rows).
func matchEPS(norm string, inEPSBlock bool) (string, int, bool) {
	if strings.Contains(norm, "dividend") || strings.Contains(norm, "net asset") || strings.Contains(norm, "nav") {
		return "", 0, false
	}
	if inEPSBlock {
		// "Basic, profit for the period attributable to ordinary equity holders of the parent"
		if m := epsBlockRowRe.FindStringSubmatch(norm); m != nil {
			prio := 0
			if strings.Contains(norm, "continuing") || strings.Contains(norm, "discontinued") {
				prio = 1
			}
			if m[1] == "diluted" {
				return FieldEPSDiluted, prio, true
			}
			return FieldEPSBasic, prio, true
		}
		if epsBareBasicRe.MatchString(norm) {
			return FieldEPSBasic, 0, true
		}
		if epsBareDilRe.MatchString(norm) {
			return FieldEPSDiluted, 0, true
		}
	}
	if !epsPhraseRe.MatchString(norm) {
		return "", 0, false
	}
	hasBasic := strings.Contains(norm, "basic")
	hasDil := strings.Contains(norm, "diluted")
	switch {
	case hasBasic:
		return FieldEPSBasic, 0, true
	case hasDil:
		return FieldEPSDiluted, 0, true
	default:
		return FieldEPSBasic, 1, true
	}
}

// matchStatementField returns the field and priority for a normalised label within a statement kind.
func matchStatementField(norm, kind string) (string, int, bool) {
	if norm == "" {
		return "", 0, false
	}
	for _, f := range statementFields {
		if f.Rules == nil {
			continue
		}
		if f.Kind != kind && !(f.Name == FieldNAVPS) {
			continue
		}
		for _, r := range f.Rules {
			if r.re.MatchString(norm) {
				if f.Name == FieldPBT && strings.Contains(norm, "financial services") {
					continue
				}
				return f.Name, r.priority, true
			}
		}
	}
	return "", 0, false
}
