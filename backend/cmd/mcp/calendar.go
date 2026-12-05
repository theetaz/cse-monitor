package main

import (
	"context"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/store"
)

var calendarTool = map[string]any{
	"name": "cse_events_calendar",
	"description": "Forward corporate events calendar for CSE companies: dividend XD, record and payment dates, rights issues, " +
		"sub-divisions, bonus issues, AGMs and EGMs, listings and debenture issues from CSE announcements, plus estimated " +
		"quarterly results dates (estimated=true, from each company's filing lag capped at the Listing Rule 7.4 deadline; " +
		"not company announcements). Filter by date window, event types and symbols. Needs DATABASE_URL.",
	"inputSchema": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"from":    map[string]any{"type": "string", "description": "YYYY-MM-DD, default today (Asia/Colombo)"},
			"to":      map[string]any{"type": "string", "description": "YYYY-MM-DD, default from + 90 days (window at most 400 days)"},
			"types":   map[string]any{"type": "string", "description": "comma-separated: dividend, rights, split, bonus, agm, egm, ipo, debenture, results (default all)"},
			"symbols": map[string]any{"type": "string", "description": "comma-separated CSE symbols, e.g. JKH.N0000,COMB.N0000 (default all companies)"},
			"limit":   map[string]any{"type": "number", "description": "maximum events returned (default 200)"},
		},
	},
}

func argString(args map[string]any, key string) string {
	v, _ := args[key].(string)
	return strings.TrimSpace(v)
}

func argList(args map[string]any, key string) []string {
	var out []string
	for _, p := range strings.Split(argString(args, key), ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// callCalendar serves the cse_events_calendar tool.
func callCalendar(ctx context.Context, st *store.MarketStore, args map[string]any) (any, error) {
	if err := ensureFinancialsData(ctx, st); err != nil {
		return nil, err
	}
	syms := argList(args, "symbols")
	for i := range syms {
		syms[i] = strings.ToUpper(syms[i])
	}
	p, err := st.ForwardCalendar(ctx, store.CalendarQuery{
		From: argString(args, "from"), To: argString(args, "to"), Types: argList(args, "types"), Symbols: syms,
	})
	if err != nil {
		return nil, err
	}
	limit := 200
	if v, ok := args["limit"].(float64); ok && v >= 1 && v <= 2000 {
		limit = int(v)
	}
	total := len(p.Events)
	if total > limit {
		p.Events = p.Events[:limit]
		p.Notes = append(p.Notes, "Truncated to the first events by date; narrow the window or filter by type or symbol.")
	}
	return map[string]any{"total": total, "calendar": p}, nil
}
