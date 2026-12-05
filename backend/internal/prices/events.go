package prices

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// Chart event kinds.
const (
	EventDividendXD  = "dividend_xd"
	EventDividendPay = "dividend_pay"
	EventScripXD     = "scrip_xd"
	EventSplit       = "split"
	EventRights      = "rights"
	EventBonus       = "bonus"
	EventFiling      = "filing"
	EventAGM         = "agm"
	EventEGM         = "egm"
)

// EventField is one labelled detail of a chart event.
type EventField struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// ChartEvent is one corporate action or filing drawn as a chart marker.
type ChartEvent struct {
	ID             string       `json:"id"`
	Date           string       `json:"date"` // YYYY-MM-DD the marker sits on
	Kind           string       `json:"kind"`
	Marker         string       `json:"marker"` // short marker text
	Title          string       `json:"title"`
	Fields         []EventField `json:"fields,omitempty"`
	AnnouncementID int64        `json:"announcementId,omitempty"`
	URL            string       `json:"url,omitempty"` // filing PDF on cdn.cse.lk
	Source         string       `json:"source"`
}

// FilingRef is the part of a stored filing an event needs.
type FilingRef struct {
	PDFURL       string
	Title        string
	DocType      string
	UploadedDate string
	PeriodEnd    string
}

// EventInputs are the stored and cached records chart events are built from.
type EventInputs struct {
	ShareClass    string // "N" voting or "X" non-voting, selects the DPS
	Dividends     []cse.DividendEvent
	Splits        []cse.ShareSplit
	Filings       []FilingRef
	Announcements []cse.Announcement // CSE company announcement list
}

func fmtLKR(v float64) string {
	return "LKR " + strconv.FormatFloat(v, 'f', -1, 64)
}

func humanPeriod(p string) string {
	if p == "" {
		return ""
	}
	return strings.ReplaceAll(p, "_", " ")
}

func addField(fs []EventField, label, value string) []EventField {
	if strings.TrimSpace(value) == "" {
		return fs
	}
	return append(fs, EventField{Label: label, Value: value})
}

// classifyAnnouncement maps a CSE announcement category to a chart event kind
// ("" when the category is not charted). Follow-up "(DATES)" notices of
// rights issues and splits are charted too: they carry the dates that matter.
func classifyAnnouncement(category string) string {
	c := strings.ToUpper(strings.TrimSpace(category))
	switch {
	case c == "":
		return ""
	case strings.HasPrefix(c, "DIVIDEND"), strings.Contains(c, "CASH DIVIDEND"), strings.Contains(c, "SCRIP DIVIDEND"):
		return "" // dividends come from the parsed dividend history
	case strings.Contains(c, "RIGHTS"):
		if strings.HasPrefix(c, "EXTRAORDINARY GENERAL MEETING") {
			return EventEGM
		}
		return EventRights
	case strings.Contains(c, "BONUS"), strings.Contains(c, "CAPITALISATION"), strings.Contains(c, "CAPITALIZATION"):
		return EventBonus
	case strings.Contains(c, "SUB-DIVISION"), strings.Contains(c, "SUB DIVISION"), strings.Contains(c, "SUBDIVISION"),
		strings.Contains(c, "CONSOLIDATION OF SHARES"):
		return EventSplit
	case strings.HasPrefix(c, "ANNUAL GENERAL MEETING"):
		if strings.Contains(c, "INITIAL") {
			return "" // the notice; the meeting itself is charted
		}
		return EventAGM
	case strings.HasPrefix(c, "EXTRAORDINARY GENERAL MEETING"):
		if strings.Contains(c, "INITIAL") {
			return ""
		}
		return EventEGM
	}
	return ""
}

var markerText = map[string]string{
	EventDividendXD: "XD", EventDividendPay: "PAY", EventScripXD: "SCRIP", EventSplit: "SPLIT",
	EventRights: "R", EventBonus: "B", EventFiling: "Q", EventAGM: "AGM", EventEGM: "EGM",
}

// BuildChartEvents merges dividends, splits, filings and charted announcement
// categories into date-sorted chart events on or after from ("" = all).
func BuildChartEvents(in EventInputs, from string) []ChartEvent {
	var out []ChartEvent
	seenAnn := map[int64]bool{}
	agmDates := map[string]bool{}
	add := func(e ChartEvent) {
		if e.Date == "" || len(e.Date) < 10 || (from != "" && e.Date < from) {
			return
		}
		e.Date = e.Date[:10]
		e.Marker = markerText[e.Kind]
		if e.ID == "" {
			e.ID = fmt.Sprintf("%s-%s-%d", e.Kind, e.Date, e.AnnouncementID)
		}
		out = append(out, e)
	}

	for _, d := range in.Dividends {
		var annID int64
		if len(d.SourceIDs) > 0 {
			annID = d.SourceIDs[0]
			for _, id := range d.SourceIDs {
				seenAnn[id] = true
			}
		}
		var title string
		var fields []EventField
		kind := EventDividendXD
		if d.Kind == "scrip" {
			kind = EventScripXD
			title = "Scrip dividend"
			if p := humanPeriod(d.PeriodType); p != "" {
				title = strings.ToUpper(p[:1]) + p[1:] + " scrip dividend"
			}
			ratio, price := d.ScripVotingRatio, d.ScripVotingPrice
			if in.ShareClass == "X" {
				ratio, price = d.ScripNonVotingRatio, d.ScripNonVotingPrice
			}
			if ratio != nil && *ratio > 0 {
				fields = addField(fields, "Ratio", "1 new share for every "+strconv.FormatFloat(*ratio, 'f', -1, 64)+" held")
			}
			if price != nil && *price > 0 {
				fields = addField(fields, "Consideration", fmtLKR(*price)+" per share")
			}
		} else {
			title = "Cash dividend"
			if p := humanPeriod(d.PeriodType); p != "" {
				title = strings.ToUpper(p[:1]) + p[1:] + " cash dividend"
			}
		}
		if dps := d.DPSFor(in.ShareClass); dps != nil && *dps > 0 {
			title += " · " + fmtLKR(*dps) + " per share"
			fields = addField(fields, "Dividend per share", fmtLKR(*dps))
		}
		fields = addField(fields, "Financial year", d.FinancialYear)
		fields = addField(fields, "Announced", d.AnnouncedOn)
		fields = addField(fields, "XD date", d.XDDate)
		fields = addField(fields, "Record date", d.RecordDate)
		fields = addField(fields, "Payment date", d.PaymentDate)
		if d.WHTPct != nil {
			fields = addField(fields, "Withholding tax", strconv.FormatFloat(*d.WHTPct, 'f', -1, 64)+"%")
		}
		fields = addField(fields, "Remarks", d.Remarks)
		add(ChartEvent{ID: "div-xd-" + d.EventKey, Date: d.XDDate, Kind: kind, Title: title, Fields: fields,
			AnnouncementID: annID, Source: "dividend_history"})
		if d.PaymentDate != "" && d.Kind != "scrip" {
			add(ChartEvent{ID: "div-pay-" + d.EventKey, Date: d.PaymentDate, Kind: EventDividendPay,
				Title: strings.Replace(title, "dividend", "dividend paid", 1), Fields: fields,
				AnnouncementID: annID, Source: "dividend_history"})
		}
		if d.AGMDate != "" && !agmDates[d.AGMDate] {
			agmDates[d.AGMDate] = true
			add(ChartEvent{ID: "agm-" + d.AGMDate, Date: d.AGMDate, Kind: EventAGM, Title: "Annual general meeting",
				Fields: addField(nil, "Date from", "dividend notice"), AnnouncementID: annID, Source: "dividend_history"})
		}
	}

	for _, s := range in.Splits {
		seenAnn[s.AnnouncementID] = true
		date := s.EffectiveOn
		if date == "" {
			date = s.AnnouncedOn
		}
		title := "Share sub-division"
		if s.Proportion != "" {
			title += " " + s.Proportion
		}
		var fields []EventField
		if f := s.FactorFor(in.ShareClass); f > 0 {
			fields = addField(fields, "Shares after per share before", strconv.FormatFloat(f, 'f', -1, 64))
		}
		fields = addField(fields, "Announced", s.AnnouncedOn)
		fields = addField(fields, "Trading on new basis", s.EffectiveOn)
		fields = addField(fields, "Remarks", s.Remarks)
		add(ChartEvent{Date: date, Kind: EventSplit, Title: title, Fields: fields, AnnouncementID: s.AnnouncementID, Source: "share_split"})
	}

	for _, f := range in.Filings {
		if f.UploadedDate == "" {
			continue
		}
		title := f.Title
		if title == "" {
			title = "Financial statements"
		}
		var fields []EventField
		fields = addField(fields, "Period ended", f.PeriodEnd)
		fields = addField(fields, "Released", f.UploadedDate)
		add(ChartEvent{ID: "filing-" + f.UploadedDate + "-" + f.PDFURL, Date: f.UploadedDate, Kind: EventFiling,
			Title: title, Fields: fields, URL: f.PDFURL, Source: "filing_documents"})
	}

	for _, a := range in.Announcements {
		kind := classifyAnnouncement(a.Category)
		if kind == "" {
			continue
		}
		id := a.AnnouncementID
		if id > 0 && seenAnn[id] {
			continue
		}
		if kind == EventAGM && agmDates[a.DateISO] {
			continue
		}
		if id > 0 {
			seenAnn[id] = true
		}
		title := titleCase(a.Category)
		var fields []EventField
		fields = addField(fields, "Announcement date", a.DateISO)
		fields = addField(fields, "Remarks", a.Remarks)
		add(ChartEvent{Date: a.DateISO, Kind: kind, Title: title, Fields: fields, AnnouncementID: id, Source: "cse_announcements"})
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].Kind < out[j].Kind
	})
	return out
}

func titleCase(s string) string {
	words := strings.Fields(strings.ToLower(s))
	for i, w := range words {
		if w == "agm" || w == "egm" {
			words[i] = strings.ToUpper(w)
			continue
		}
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}
