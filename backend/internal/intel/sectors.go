package intel

import (
	"math"
	"sort"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/screener"
)

// SectorFundamentalsBasis explains the aggregate columns.
const SectorFundamentalsBasis = "Aggregates are market-cap weighted over ordinary share lines (N and X) in each official CSE " +
	"industry group: P/E = combined market cap ÷ combined TTM earnings (loss-makers included), P/B = combined market cap ÷ " +
	"combined book value, DY = combined trailing dividends ÷ combined market cap, ROE = combined TTM earnings ÷ combined book " +
	"value. Each aggregate uses only lines with the input and shows the share of sector market cap it covers. Medians are the " +
	"screener's per-issuer sector medians. Returns are the S&P/CSE industry group index."

// PEMeaningfulMax is the aggregate P/E above which combined earnings are
// treated as too close to zero for the multiple to mean anything.
const PEMeaningfulMax = 100

// SectorFundamentals is one official industry group.
type SectorFundamentals struct {
	Sector           string   `json:"sector"`
	IndexCode        string   `json:"indexCode,omitempty"`
	Issuers          int      `json:"issuers"`
	Lines            int      `json:"lines"`
	MarketCap        float64  `json:"marketCap"`
	MarketCapPct     *float64 `json:"marketCapPct"` // share of the total across sectors
	Turnover         float64  `json:"turnover"`
	TurnoverPct      *float64 `json:"turnoverPct"`
	TurnoverSource   string   `json:"turnoverSource"`
	PE               *float64 `json:"pe"`
	PECoveragePct    *float64 `json:"peCoveragePct"`    // % of sector market cap with TTM EPS
	PENote           string   `json:"peNote,omitempty"` // why the aggregate P/E should not be read as a multiple
	PEMedian         *float64 `json:"peMedian"`
	PB               *float64 `json:"pb"`
	PBCoveragePct    *float64 `json:"pbCoveragePct"`
	PBMedian         *float64 `json:"pbMedian"`
	DY               *float64 `json:"dy"`
	DYCoveragePct    *float64 `json:"dyCoveragePct"`
	DYMedian         *float64 `json:"dyMedian"`
	ROE              *float64 `json:"roe"`
	ROEMedian        *float64 `json:"roeMedian"`
	ProfitablePct    *float64 `json:"profitablePct"` // issuers with positive TTM EPS among issuers with EPS
	Advancers        int      `json:"advancers"`
	Decliners        int      `json:"decliners"`
	Return1M         *float64 `json:"return1M"`
	Return1Y         *float64 `json:"return1Y"`
	Return1YFrom     string   `json:"return1YFrom,omitempty"` // base date of the 1Y return
	ReturnAsOf       string   `json:"returnAsOf,omitempty"`
	MedianReturn1Y   *float64 `json:"medianReturn1Y"` // median stock 1Y return (screener)
	ValuationPending bool     `json:"valuationPending,omitempty"`
}

// SectorIndex is a sector index's identity and stored closes.
type SectorIndex struct {
	Code     string
	Name     string
	Turnover *float64 // today's sector turnover from allSectors, if known
	Closes   []SeriesPoint
}

// AggregateSectors builds the sector fundamentals table from screener rows,
// the screener's sector medians and the sector indices (keyed by name).
func AggregateSectors(rows []screener.Row, medians map[string]screener.SectorStats, indices map[string]SectorIndex) []SectorFundamentals {
	type acc struct {
		f                                  SectorFundamentals
		issuers, epsIssuers, profitable    map[string]bool
		capE, earn, capB, book, capD, divs float64
		earnROE, bookROE                   float64
	}
	by := map[string]*acc{}
	totalCap, totalTurn := 0.0, 0.0
	for i := range rows {
		r := &rows[i]
		if !r.OfficialSector || r.Sector == "" || !isOrdinary(r.Symbol) {
			continue
		}
		a := by[r.Sector]
		if a == nil {
			a = &acc{issuers: map[string]bool{}, epsIssuers: map[string]bool{}, profitable: map[string]bool{}}
			a.f.Sector = r.Sector
			by[r.Sector] = a
		}
		a.f.Lines++
		a.issuers[r.Issuer()] = true
		if r.MarketCap > 0 {
			a.f.MarketCap += r.MarketCap
		}
		a.f.Turnover += r.Turnover
		if r.Pct > 0 {
			a.f.Advancers++
		} else if r.Pct < 0 {
			a.f.Decliners++
		}
		price := r.Price
		if price <= 0 || r.MarketCap <= 0 {
			continue
		}
		shares := r.MarketCap / price
		var e, b *float64
		if r.EPSTTM != nil && !r.FundamentalsUnverified {
			v := *r.EPSTTM * shares
			e = &v
			a.capE += r.MarketCap
			a.earn += v
			a.epsIssuers[r.Issuer()] = true
			if *r.EPSTTM > 0 {
				a.profitable[r.Issuer()] = true
			}
		}
		if r.NAVPS != nil && *r.NAVPS > 0 && !r.FundamentalsUnverified {
			v := *r.NAVPS * shares
			b = &v
			a.capB += r.MarketCap
			a.book += v
		}
		if e != nil && b != nil {
			a.earnROE += *e
			a.bookROE += *b
		}
		if r.DividendYield != nil && *r.DividendYield >= 0 {
			a.capD += r.MarketCap
			a.divs += r.MarketCap * *r.DividendYield / 100
		}
	}

	out := make([]SectorFundamentals, 0, len(by))
	for name, a := range by {
		f := a.f
		f.Issuers = len(a.issuers)
		if ix, ok := indices[name]; ok {
			f.IndexCode = ix.Code
			if ix.Turnover != nil {
				f.Turnover = *ix.Turnover
				f.TurnoverSource = "S&P/CSE industry group index turnover (CSE allSectors)"
			}
			if len(ix.Closes) > 0 {
				c := Values(ix.Closes)
				f.Return1M = ReturnPct(c, Sessions1M)
				f.Return1Y, f.Return1YFrom = ReturnSincePct(ix.Closes, 1, 0, 0, 7)
				f.ReturnAsOf = ix.Closes[len(ix.Closes)-1].Date
			}
		}
		if f.TurnoverSource == "" {
			f.TurnoverSource = "sum of today's turnover of the sector's ordinary lines"
		}
		switch {
		case a.capE > 0 && a.earn > 0:
			f.PE = ratio2(a.capE, a.earn)
			if f.PE != nil && *f.PE > PEMeaningfulMax {
				f.PENote = "not meaningful: combined earnings are close to zero"
			}
		case a.capE > 0:
			f.PENote = "not meaningful: combined earnings are negative"
		}
		f.PECoveragePct = sharePct(a.capE, f.MarketCap)
		if a.capB > 0 && a.book > 0 {
			f.PB = ratio2(a.capB, a.book)
		}
		f.PBCoveragePct = sharePct(a.capB, f.MarketCap)
		if a.capD > 0 {
			f.DY = ratio2(100*a.divs, a.capD)
		}
		f.DYCoveragePct = sharePct(a.capD, f.MarketCap)
		if a.bookROE > 0 {
			f.ROE = ratio2(100*a.earnROE, a.bookROE)
		}
		if n := len(a.epsIssuers); n > 0 {
			v := round1(100 * float64(len(a.profitable)) / float64(n))
			f.ProfitablePct = &v
		}
		if m, ok := medians[name]; ok {
			f.PEMedian, f.PBMedian, f.DYMedian = statVal(m.PE), statVal(m.PB), statVal(m.DY)
			f.ROEMedian, f.MedianReturn1Y = statVal(m.ROE), statVal(m.Return1Y)
		}
		f.ValuationPending = f.PE == nil && f.PB == nil && f.DY == nil
		totalCap += f.MarketCap
		totalTurn += f.Turnover
		out = append(out, f)
	}
	for i := range out {
		out[i].MarketCapPct = sharePct(out[i].MarketCap, totalCap)
		out[i].TurnoverPct = sharePct(out[i].Turnover, totalTurn)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].MarketCap > out[j].MarketCap })
	return out
}

func isOrdinary(sym string) bool {
	parts := strings.SplitN(strings.ToUpper(sym), ".", 2)
	return len(parts) == 2 && parts[1] != "" && (parts[1][0] == 'N' || parts[1][0] == 'X')
}

func ratio2(a, b float64) *float64 {
	if b == 0 {
		return nil
	}
	v := round2(a / b)
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}

func sharePct(part, whole float64) *float64 {
	if whole <= 0 {
		return nil
	}
	v := round1(100 * part / whole)
	return &v
}

func statVal(s *screener.Stat) *float64 {
	if s == nil {
		return nil
	}
	v := s.Median
	return &v
}
