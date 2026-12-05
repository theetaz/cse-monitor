package events

import (
	"fmt"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// Company identifies the issuer an event belongs to.
type Company struct {
	Code   string // company code, e.g. JKH
	Symbol string // preferred line, e.g. JKH.N0000
	Name   string
}

func periodLabel(pt string) string {
	if pt == "" {
		return ""
	}
	s := strings.ReplaceAll(pt, "_", " ")
	return strings.ToUpper(s[:1]) + s[1:]
}

// FromDividend turns one parsed dividend into its XD, record and payment date events.
func FromDividend(c Company, d cse.DividendEvent) []Event {
	kind := "cash"
	if d.Kind == "scrip" {
		kind = "scrip"
	}
	name := strings.TrimSpace(periodLabel(d.PeriodType) + " " + kind + " dividend")
	facts := map[string]string{}
	amount := ""
	if d.VotingDPS != nil {
		amount = "LKR " + fmtLKR(*d.VotingDPS) + " per share"
		facts["Voting DPS (LKR)"] = fmtLKR(*d.VotingDPS)
	}
	if d.NonVotingDPS != nil {
		facts["Non-voting DPS (LKR)"] = fmtLKR(*d.NonVotingDPS)
		if amount == "" {
			amount = "LKR " + fmtLKR(*d.NonVotingDPS) + " per non-voting share"
		}
	}
	if d.ScripVotingRatio != nil {
		facts["Scrip ratio (voting)"] = fmtLKR(*d.ScripVotingRatio)
	}
	if d.FinancialYear != "" {
		facts["Financial year"] = d.FinancialYear
	}
	if d.WHTPct != nil {
		facts["WHT %"] = fmtLKR(*d.WHTPct)
	}
	if d.XDDate != "" {
		facts["XD date"] = d.XDDate
	}
	if d.PaymentDate != "" {
		facts["Payment date"] = d.PaymentDate
	}
	if d.RecordDate != "" {
		facts["Record date"] = d.RecordDate
	}
	var srcID int64
	if len(d.SourceIDs) > 0 {
		srcID = d.SourceIDs[0]
	}
	detail := name
	if amount != "" {
		detail += ", " + amount
	}
	mk := func(kindKey, label, date string) Event {
		return Event{
			ID:             fmt.Sprintf("div:%s:%s:%s", c.Code, d.EventKey, kindKey),
			Type:           TypeDividend,
			DateKind:       kindKey,
			DateLabel:      label,
			Date:           date,
			Symbol:         c.Symbol,
			CompanyCode:    c.Code,
			Company:        c.Name,
			Title:          fmt.Sprintf("%s: %s", label, strings.ToLower(name[:1])+name[1:]),
			Detail:         detail,
			Facts:          facts,
			Source:         "CSE dividend announcement",
			AnnouncementID: srcID,
			AnnouncedOn:    d.AnnouncedOn,
		}
	}
	var out []Event
	if d.XDDate != "" {
		out = append(out, mk("xd", "XD date", d.XDDate))
	}
	if d.RecordDate != "" && d.RecordDate != d.XDDate {
		out = append(out, mk("record", "Record date", d.RecordDate))
	}
	if d.PaymentDate != "" {
		out = append(out, mk("payment", "Payment date", d.PaymentDate))
	}
	if d.AGMDate != "" {
		e := mk("agm", "AGM", d.AGMDate)
		e.Type = TypeAGM
		e.Title = "AGM (dividend approval)"
		out = append(out, e)
	}
	return out
}

// FromSplit turns a parsed sub-division into a "trading on the new basis" event.
func FromSplit(c Company, s cse.ShareSplit) []Event {
	if s.EffectiveOn == "" {
		return nil
	}
	facts := map[string]string{}
	if s.Proportion != "" {
		facts["Proportion"] = s.Proportion
	}
	if s.VotingFactor > 0 {
		facts["Voting factor"] = fmtLKR(s.VotingFactor)
	}
	label := "Sub-division"
	if s.VotingFactor > 0 && s.VotingFactor < 1 {
		label = "Consolidation"
	}
	return []Event{{
		ID:             fmt.Sprintf("split:%s:%d", c.Code, s.AnnouncementID),
		Type:           TypeSplit,
		DateKind:       "trading",
		DateLabel:      "Trading on new basis",
		Date:           s.EffectiveOn,
		Symbol:         c.Symbol,
		CompanyCode:    c.Code,
		Company:        c.Name,
		Title:          label + ": trading commences on the new basis",
		Detail:         strings.TrimSpace(label + " " + s.Proportion),
		Facts:          facts,
		Source:         "CSE sub-division announcement",
		AnnouncementID: s.AnnouncementID,
		AnnouncedOn:    s.AnnouncedOn,
	}}
}
