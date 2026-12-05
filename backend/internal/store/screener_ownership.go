package store

import (
	"math"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/filings"
	"github.com/theetaz/cse-monitor/backend/internal/foreign"
	"github.com/theetaz/cse-monitor/backend/internal/holders"
)

func flowLKR(f *foreign.Flow) *float64 {
	if f == nil || f.LKR == nil {
		return nil
	}
	v := *f.LKR
	return &v
}

// capitalOwnership feeds the screener's foreign % and free-float columns from
// the ownership index (ownership.go). It is the default ownership provider
// when none has been set with SetOwnershipProvider.
func (s *MarketStore) capitalOwnership(symbol string) (Ownership, bool) {
	s.ensureOwnership()
	s.own.mu.RLock()
	defer s.own.mu.RUnlock()
	cl := s.own.lines[strings.ToUpper(symbol)]
	if cl == nil || (cl.FloatPct == nil && cl.ForeignPct == nil && cl.ForeignSource != ForeignSourceDaily) {
		return Ownership{}, false
	}
	if cl.ForeignSource != ForeignSourceDaily && !filings.OrdinaryClass("", symbol) {
		return Ownership{}, false // the top-20 table describes the voting ordinary line
	}
	o := Ownership{AsOf: cl.Top20AsOf, Basis: cl.FloatSource, ForeignSource: cl.ForeignSource, ForeignAsOf: cl.ForeignAsOf}
	if cl.ForeignSource == ForeignSourceDaily {
		o.NetForeign1DLKR = flowLKR(cl.ForeignNet1D)
		o.NetForeign5DLKR = flowLKR(cl.ForeignNet5D)
		o.NetForeign20DLKR = flowLKR(cl.ForeignNet20D)
		if f := cl.ForeignNet20D; f != nil && f.Shares != nil && cl.ForeignListedShares > 0 {
			v := math.Round(float64(*f.Shares)/float64(cl.ForeignListedShares)*100*10000) / 10000
			o.NetForeign20DPct = &v
		}
	}
	if cl.FloatPct != nil {
		v := *cl.FloatPct
		o.FloatPct = &v
		if o.AsOf == "" {
			o.AsOf = cl.FloatAsOf
		}
	}
	if cl.ForeignPct != nil {
		v := *cl.ForeignPct
		o.ForeignPct = &v
		if o.Basis == "" {
			o.Basis = holders.FloatSourceTop20
		}
	}
	return o, true
}
