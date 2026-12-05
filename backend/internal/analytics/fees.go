package analytics

import "math"

// CSE equity transaction costs, charged on each side of a trade (buy and sell)
// as a percentage of consideration. Source: Colombo Stock Exchange, "Be a part
// of Sri Lanka's Growth story... Invest with the Colombo Stock Exchange"
// investor guide, section "Fees for Share transactions"
// (https://cdn.cse.lk/pdf/investor-portal/invest-sri-lanka-en.pdf, read
// 2026-12-05). The lower rate applies to the part of a trade above
// LKR 100 million, as in the worked example of Invest Sri Lanka's trading
// information page (https://www.investsrilanka.biz/trading-information.html:
// LKR 102 million costs 1.12% of the first 100 million plus 0.6125% of the
// remaining 2 million). Above LKR 100 million brokerage is negotiable with a
// 0.20% floor, so the upper tier is a lower bound.
const (
	CSEFeeTierLKR = 100_000_000

	feeBrokerageT1 = 0.640
	feeCSET1       = 0.084
	feeCDST1       = 0.024
	feeSECT1       = 0.072
	feeSTLT1       = 0.300

	feeBrokerageT2 = 0.2000
	feeCSET2       = 0.0525
	feeCDST2       = 0.0150
	feeSECT2       = 0.0450
	feeSTLT2       = 0.3000

	// CSEFeePctRetail is the all-in per-side rate up to the tier boundary.
	CSEFeePctRetail = feeBrokerageT1 + feeCSET1 + feeCDST1 + feeSECT1 + feeSTLT1 // 1.12
	// CSEFeePctLarge is the minimum per-side rate on consideration above it.
	CSEFeePctLarge = feeBrokerageT2 + feeCSET2 + feeCDST2 + feeSECT2 + feeSTLT2 // 0.6125
)

// CSEFeeSource cites the schedule applied by CSEFees.
const CSEFeeSource = "CSE investor guide, Fees for Share transactions (cdn.cse.lk/pdf/investor-portal/invest-sri-lanka-en.pdf): " +
	"1.12% per side up to LKR 100 Mn (brokerage 0.64%, CSE 0.084%, CDS 0.024%, SEC cess 0.072%, share transaction levy 0.30%); " +
	"0.6125% minimum on the part above LKR 100 Mn (brokerage floor 0.20%, CSE 0.0525%, CDS 0.015%, SEC 0.045%, STL 0.30%)."

// FeeBreakdown is the cost of one side of a trade in LKR.
type FeeBreakdown struct {
	Consideration float64 `json:"consideration"`
	Brokerage     float64 `json:"brokerage"`
	CSE           float64 `json:"cse"`
	CDS           float64 `json:"cds"`
	SEC           float64 `json:"secCess"`
	STL           float64 `json:"shareTransactionLevy"`
	Total         float64 `json:"total"`
	EffectivePct  float64 `json:"effectivePct"`
}

// CSEFees returns the statutory cost of buying or selling shares worth
// consideration LKR on the CSE, rounded to cents.
func CSEFees(consideration float64) FeeBreakdown {
	b := FeeBreakdown{Consideration: round2(consideration)}
	if consideration <= 0 {
		return b
	}
	t1 := math.Min(consideration, CSEFeeTierLKR)
	t2 := math.Max(0, consideration-CSEFeeTierLKR)
	part := func(r1, r2 float64) float64 { return round2(t1*r1/100 + t2*r2/100) }
	b.Brokerage = part(feeBrokerageT1, feeBrokerageT2)
	b.CSE = part(feeCSET1, feeCSET2)
	b.CDS = part(feeCDST1, feeCDST2)
	b.SEC = part(feeSECT1, feeSECT2)
	b.STL = part(feeSTLT1, feeSTLT2)
	b.Total = round2(t1*CSEFeePctRetail/100 + t2*CSEFeePctLarge/100)
	b.EffectivePct = math.Round(b.Total/consideration*100*10000) / 10000
	return b
}

// TradeFees returns the per-side cost: the CSE schedule when flatPct is nil,
// otherwise a flat percentage of consideration (a custom override).
func TradeFees(consideration float64, flatPct *float64) float64 {
	if consideration <= 0 {
		return 0
	}
	if flatPct != nil {
		return round2(consideration * math.Max(0, *flatPct) / 100)
	}
	return CSEFees(consideration).Total
}
