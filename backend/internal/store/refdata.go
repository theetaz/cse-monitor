package store

import (
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/filings"
	"github.com/theetaz/cse-monitor/backend/internal/refdata"
)

// refDataReloadEvery bounds how stale the in-memory security master and
// dividend metrics may get when a separate process (cmd/backfill) writes them.
const refDataReloadEvery = 15 * time.Minute

// SetRefData attaches the reference-data service (security master, name
// resolver, dividend metrics).
func (s *MarketStore) SetRefData(r *refdata.Service) {
	s.ref = r
}

// RefData returns the reference-data service, or nil.
func (s *MarketStore) RefData() *refdata.Service {
	return s.ref
}

// applySecurityMaster replaces the heuristic sector set by the CSE client
// with the CSE-published industry group when the security master has it,
// and labels the source either way.
func (s *MarketStore) applySecurityMaster(stocks []cse.StockQuote) {
	if s.ref == nil {
		for i := range stocks {
			if stocks[i].Sector != "" && stocks[i].SectorSource == "" {
				stocks[i].SectorSource = cse.SectorSourceHeuristic
			}
		}
		return
	}
	s.ref.ReloadIfStale(refDataReloadEvery)
	for i := range stocks {
		st := &stocks[i]
		sec, ok := s.ref.Security(st.Symbol)
		if ok {
			st.ShareClass = sec.ShareClass
			st.Board = sec.Board
			if sec.Sector != "" {
				st.Sector = sec.Sector
				st.SectorSource = sec.SectorSource
				st.SectorLabel = sec.SectorLabel
				st.SectorMapping = sec.SectorMapping
				continue
			}
		} else {
			st.ShareClass = cse.ParseShareClass(st.Symbol).Code
		}
		if st.Sector != "" && st.SectorSource == "" {
			st.SectorSource = cse.SectorSourceHeuristic
		}
	}
}

// tagAnnouncementSymbols resolves company names on the market-wide wire to symbols.
func (s *MarketStore) tagAnnouncementSymbols(annc []cse.Announcement) {
	if s.ref != nil {
		s.ref.TagAnnouncements(annc)
	}
}

// applyDividendMetrics sets dividend yield from stored trailing-twelve-month
// DPS (CSE announcement details) and the current price. Stocks without a
// dividend sync keep a nil yield, i.e. unavailable rather than zero.
func (s *MarketStore) applyDividendMetrics(out []cse.StockQuote) {
	for i := range out {
		out[i].DividendYield = nil
		if s.ref == nil {
			continue
		}
		if !filings.OrdinaryClass(out[i].ShareClass, out[i].Symbol) {
			continue // rights, warrants, units and other lines: no dividend yield
		}
		m, ok := s.ref.DividendMetrics(out[i].Symbol)
		if !ok {
			continue
		}
		price := out[i].Price
		if price <= 0 {
			price = out[i].PrevClose
		}
		dps := m.DPSTTM
		out[i].DPSTTM = &dps
		out[i].DividendYield = cse.DividendYieldPct(dps, price)
		out[i].DividendYieldAsOf = m.AsOf
		out[i].DividendYieldBasis = m.Basis
		if m.Partial {
			out[i].DividendYieldBasis += " (partial: some notices could not be read)"
		}
	}
}
