package store

import (
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/holders"
)

// capitalOwnership feeds the screener's foreign % and free-float columns from
// the ownership index (ownership.go). It is the default ownership provider
// when none has been set with SetOwnershipProvider.
func (s *MarketStore) capitalOwnership(symbol string) (Ownership, bool) {
	s.ensureOwnership()
	s.own.mu.RLock()
	defer s.own.mu.RUnlock()
	cl := s.own.lines[strings.ToUpper(symbol)]
	if cl == nil || (cl.FloatPct == nil && cl.ForeignPct == nil) {
		return Ownership{}, false
	}
	o := Ownership{AsOf: cl.Top20AsOf, Basis: cl.FloatSource}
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
