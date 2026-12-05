package store

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/llm"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
)

// Market-level fact packs: the grounding of the market-wide chat on the AI desk (3.2) and the
// shared part of the morning brief and news digest (3.5). Every value comes from the live feed
// snapshot, CSE daily statistics or the official macro ticker, with its source and date.

// sessionDate is the Colombo date of the snapshot's session.
func snapshotDate(ov cse.MarketOverview) string {
	if ov.TradeDateMs > 0 {
		return time.UnixMilli(ov.TradeDateMs).In(marketcal.Colombo).Format("2006-01-02")
	}
	if !ov.CapturedAt.IsZero() {
		return ov.CapturedAt.In(marketcal.Colombo).Format("2006-01-02")
	}
	return ""
}

func moverLine(q cse.StockQuote) string {
	return fmt.Sprintf("%s (%s) %s at %s, turnover %s", q.Symbol, q.Name, llm.SignedPct(q.Pct), llm.PerShare(q.Price), llm.LKR(q.Turnover))
}

// macroValue formats a macro ticker value by unit.
func macroValue(it MacroTickerItem) string {
	if it.Value == nil {
		return ""
	}
	v := *it.Value
	var s string
	switch it.Unit {
	case "pct":
		s = llm.Pct(v)
	case "lkr_per_usd":
		s = "LKR " + fmtNum(v) + " per USD"
	case "usd_mn":
		s = "USD " + fmtNum(v) + " mn"
	case "usd_bbl":
		s = "USD " + fmtNum(v) + " per barrel"
	case "lkr":
		s = llm.LKR(v)
	case "x":
		s = llm.Times(v)
	default:
		s = fmtNum(v)
	}
	if it.Change != nil && *it.Change != 0 {
		switch it.ChangeUnit {
		case "bps":
			s += fmt.Sprintf(" (%+.0f bps)", *it.Change)
		default:
			s += " (" + strings.TrimSpace(fmt.Sprintf("%+.2f", *it.Change)) + ")"
		}
	}
	return s
}

type marketPackOptions struct {
	sessionLabel string // "Last session" or "Today's session"
	movers       int
	macro        bool
	foreign      bool
}

// addMarketFacts adds the session, movers, sectors, foreign flow and macro facts.
func (s *MarketStore) addMarketFacts(p *llm.FactPack, o marketPackOptions) {
	ov := s.Overview()
	date := snapshotDate(ov)
	label := firstNonEmpty(o.sessionLabel, "Session")
	src := "CSE market data"
	if ov.ASPI.Value > 0 {
		p.AddVolatile("Market", label+": market status", firstNonEmpty(ov.MarketStatus, "n/a"), src, date)
		p.AddVolatile("Market", label+": ASPI", fmtNum(ov.ASPI.Value)+" ("+llm.SignedPct(ov.ASPI.Pct)+")", src, date)
		if ov.SNP.Value > 0 {
			p.AddVolatile("Market", label+": S&P SL20", fmtNum(ov.SNP.Value)+" ("+llm.SignedPct(ov.SNP.Pct)+")", src, date)
		}
		if ov.Turnover > 0 {
			p.AddVolatile("Market", label+": turnover", llm.LKR(ov.Turnover)+fmt.Sprintf(" across %d trades", ov.Trades), src, date)
		}
		b := ov.Breadth
		if b.Advancers+b.Decliners+b.Unchanged > 0 {
			p.AddVolatile("Market", label+": breadth", fmt.Sprintf("%d advancers, %d decliners, %d unchanged", b.Advancers, b.Decliners, b.Unchanged), src, date)
		}
	} else {
		p.Gap("Market", "no market snapshot loaded")
	}
	if o.movers > 0 {
		mv := s.Movers(o.movers)
		for _, q := range mv.Gainers {
			p.AddVolatile("Movers", "Top gainer", moverLine(q), src, date)
		}
		for _, q := range mv.Losers {
			p.AddVolatile("Movers", "Top loser", moverLine(q), src, date)
		}
		for _, q := range mv.Active {
			p.AddVolatile("Movers", "Most active by turnover", moverLine(q), src, date)
		}
		secs := s.Sectors()
		sort.Slice(secs, func(i, j int) bool { return secs[i].Pct > secs[j].Pct })
		if n := len(secs); n >= 2 && secs[0].Value > 0 {
			p.AddVolatile("Movers", "Best sector index", secs[0].Name+" "+llm.SignedPct(secs[0].Pct), src, date)
			p.AddVolatile("Movers", "Worst sector index", secs[n-1].Name+" "+llm.SignedPct(secs[n-1].Pct), src, date)
		}
	}
	if o.foreign {
		st := s.MarketStats(10)
		if l := st.Latest; l != nil {
			fsrc := firstNonEmpty(st.Source, "CSE daily market statistics")
			if l.ForeignPurchases != nil && l.ForeignSales != nil {
				p.AddVolatile("Foreign flow", "Foreign purchases / sales", llm.LKR(*l.ForeignPurchases)+" / "+llm.LKR(*l.ForeignSales), fsrc, l.TradeDate)
			}
			if l.NetForeign != nil {
				p.AddVolatile("Foreign flow", "Net foreign flow", signedLKR(*l.NetForeign), fsrc, l.TradeDate)
			}
			if l.ForeignSharePct != nil {
				p.AddVolatile("Foreign flow", "Foreign share of equity turnover", llm.Pct(*l.ForeignSharePct), fsrc, l.TradeDate)
			}
			var sum float64
			n := 0
			for i := len(st.History) - 1; i >= 0 && n < 5; i-- {
				if st.History[i].NetForeign != nil {
					sum += *st.History[i].NetForeign
					n++
				}
			}
			if n >= 2 {
				p.AddVolatile("Foreign flow", fmt.Sprintf("Net foreign flow, last %d sessions", n), signedLKR(sum), fsrc, l.TradeDate)
			}
			if l.MarketPE != nil {
				p.AddVolatile("Market", "Market P/E (CSE)", llm.Times(*l.MarketPE), fsrc, l.TradeDate)
			}
		} else {
			p.Gap("Foreign flow", firstNonEmpty(st.Reason, "CSE daily statistics not loaded"))
		}
	}
	if o.macro {
		mt := s.MacroTicker()
		for _, it := range mt.Items {
			if v := macroValue(it); v != "" {
				p.AddVolatile("Macro", it.Label, v, firstNonEmpty(it.Source, "official source"), it.AsOf)
			}
		}
		if len(mt.Items) == 0 {
			p.Gap("Macro", "macro ticker not loaded")
		}
	}
}

func signedLKR(v float64) string {
	if v > 0 {
		return "+" + llm.LKR(v)
	}
	return llm.LKR(v)
}

// MarketFactPack is the grounding of the market-wide chat.
func (s *MarketStore) MarketFactPack(ctx context.Context) *llm.FactPack {
	p := llm.NewFactPack("CSE", "Colombo Stock Exchange market")
	label := "Last session"
	if s.IsMarketOpen() {
		label = "Today's session"
	}
	s.addMarketFacts(p, marketPackOptions{sessionLabel: label, movers: 3, macro: true, foreign: true})
	today := marketcal.DateString(time.Now())
	if cal, err := s.ForwardCalendar(ctx, CalendarQuery{From: today, To: today}); err == nil {
		n := 0
		for _, e := range cal.Events {
			if e.Estimated {
				continue
			}
			p.Add("Events", "Today: "+e.DateLabel, firstNonEmpty(e.Symbol, e.Company)+" · "+e.Title, firstNonEmpty(e.Source, "CSE announcements"), e.Date)
			if n++; n >= 8 {
				break
			}
		}
	}
	return p
}
