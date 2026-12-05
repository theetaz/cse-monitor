package alerts

import (
	"fmt"
	"math"
	"strings"
)

// Snapshot is everything the evaluator knows about one stock in one pass.
// Pointer fields are nil when the value is not available (never zero-filled).
type Snapshot struct {
	Symbol    string
	Name      string
	Price     float64 // last traded price; 0 = no trade data
	PrevClose float64
	PctChange float64 // day change % vs previous close
	Turnover  float64

	TurnoverSurge *float64 // today's turnover ÷ 20-session median
	High52W       *float64
	Low52W        *float64
	RSI14         *float64
	SMA50         *float64
	SMA200        *float64
	CrossState    string // golden_cross | death_cross | above | below
	CrossDate     string // YYYY-MM-DD of the latest SMA-50/200 cross
	TechAsOf      string

	PE       *float64
	PB       *float64
	DY       *float64
	PEMedian *float64 // official-sector median P/E
	PBMedian *float64
	Sector   string

	GrahamNumber    *float64
	GrahamIntrinsic *float64

	CrossingVolume int64
	CrossingValue  float64
}

// Result is the outcome of checking one rule against one snapshot.
type Result struct {
	// Hit reports whether the condition holds now.
	Hit bool
	// Level is the round-number band (price ÷ step, floored) for KindRoundLevel.
	Level *float64
	// EventKey identifies a discrete occurrence (the date of a golden cross).
	EventKey string
	// Value is the measured value that met the condition (price, %, RSI …).
	Value   float64
	Title   string
	Message string
	// TitleKey and TitleArgs identify the title for clients that show it in another
	// language: a stable key under alerts.ntf.* and its arguments. Title stays English.
	TitleKey  string
	TitleArgs map[string]string
	// Unavailable explains why the rule could not be checked (missing data).
	Unavailable string
	Symbol      string
}

func f2(v float64) string { return fmt.Sprintf("%.2f", v) }

// Check evaluates a market-condition rule against a snapshot. Event-driven
// kinds (announcement, filing) are matched with MatchItem instead.
func Check(r Rule, s Snapshot) Result {
	res := check(r, s)
	res.Symbol = s.Symbol
	return res
}

func check(r Rule, s Snapshot) Result {
	if s.Price <= 0 && r.Kind != KindCrossing {
		return Result{Unavailable: "no trade price"}
	}
	sym := s.Symbol
	px := "LKR " + f2(s.Price)
	switch r.Kind {
	case KindPrice, KindLevel:
		hit := false
		switch r.Condition {
		case "above":
			hit = s.Price >= r.Threshold
		case "below":
			hit = s.Price <= r.Threshold
		}
		title := fmt.Sprintf("%s price %s %s", sym, r.Condition, f2(r.Threshold))
		key, args := "price_"+r.Condition, map[string]string{"symbol": sym, "level": f2(r.Threshold)}
		cond := "≥"
		if r.Condition == "below" {
			cond = "≤"
		}
		msg := fmt.Sprintf("%s at %s (target %s LKR %s)", sym, px, cond, f2(r.Threshold))
		if r.Kind == KindLevel {
			what := "resistance"
			if r.Condition == "below" {
				what = "support"
			}
			if r.Params.Label != "" {
				what += " (" + r.Params.Label + ")"
			}
			title = fmt.Sprintf("%s broke %s", sym, what)
			key = "level_resistance"
			if r.Condition == "below" {
				key = "level_support"
			}
			if r.Params.Label != "" {
				key += "_label"
				args["label"] = r.Params.Label
			}
			msg = fmt.Sprintf("%s at %s broke %s at LKR %s", sym, px, what, f2(r.Threshold))
		}
		return Result{Hit: hit, Value: s.Price, Title: title, Message: msg, TitleKey: key, TitleArgs: args}

	case KindRoundLevel:
		if r.Threshold <= 0 {
			return Result{Unavailable: "no step"}
		}
		band := math.Floor(s.Price/r.Threshold + 1e-9)
		return Result{Level: &band, Value: s.Price}

	case KindPctMove:
		if s.PrevClose <= 0 {
			return Result{Unavailable: "no previous close"}
		}
		p := s.PctChange
		hit := false
		switch r.Condition {
		case "up":
			hit = p >= r.Threshold
		case "down":
			hit = p <= -r.Threshold
		default:
			hit = math.Abs(p) >= r.Threshold
		}
		return Result{Hit: hit, Value: p, Title: fmt.Sprintf("%s %+.2f%% today", sym, p),
			TitleKey: "pct_move", TitleArgs: map[string]string{"symbol": sym, "pct": fmt.Sprintf("%+.2f", p)},
			Message: fmt.Sprintf("%s at %s, %+.2f%% vs previous close LKR %s", sym, px, p, f2(s.PrevClose))}

	case KindVolumeSpike:
		if s.TurnoverSurge == nil {
			return Result{Unavailable: "no 20-session turnover median"}
		}
		v := *s.TurnoverSurge
		return Result{Hit: s.Turnover > 0 && v >= r.Threshold, Value: v,
			Title:    fmt.Sprintf("%s volume spike %.1f×", sym, v),
			TitleKey: "volume_spike", TitleArgs: map[string]string{"symbol": sym, "x": fmt.Sprintf("%.1f", v)},
			Message: fmt.Sprintf("%s turnover LKR %s is %.1f× its 20-session median (price %s)", sym, fmtBig(s.Turnover), v, px)}

	case KindHigh52W:
		if s.High52W == nil {
			return Result{Unavailable: "no 52-week range"}
		}
		return Result{Hit: s.Price > *s.High52W, Value: s.Price, Title: sym + " new 52-week high",
			TitleKey: "high_52w", TitleArgs: map[string]string{"symbol": sym},
			Message: fmt.Sprintf("%s at %s, above the 52-week high of LKR %s", sym, px, f2(*s.High52W))}

	case KindLow52W:
		if s.Low52W == nil {
			return Result{Unavailable: "no 52-week range"}
		}
		return Result{Hit: s.Price < *s.Low52W, Value: s.Price, Title: sym + " new 52-week low",
			TitleKey: "low_52w", TitleArgs: map[string]string{"symbol": sym},
			Message: fmt.Sprintf("%s at %s, below the 52-week low of LKR %s", sym, px, f2(*s.Low52W))}

	case KindMACross:
		return checkMA(r, s, px)

	case KindRSI:
		if s.RSI14 == nil {
			return Result{Unavailable: "no RSI"}
		}
		v := *s.RSI14
		hit := v >= r.Threshold
		if r.Condition == "below" {
			hit = v <= r.Threshold
		}
		label := ""
		switch {
		case v >= 70:
			label = " (overbought zone)"
		case v <= 30:
			label = " (oversold zone)"
		}
		return Result{Hit: hit, Value: v, Title: fmt.Sprintf("%s RSI %.1f", sym, v),
			TitleKey: "rsi", TitleArgs: map[string]string{"symbol": sym, "v": fmt.Sprintf("%.1f", v)},
			Message: fmt.Sprintf("%s RSI(14) %.1f%s, price %s", sym, v, label, px)}

	case KindGraham:
		val, model, gkey := s.GrahamNumber, "Graham number", "graham_number"
		if r.Condition == "intrinsic" {
			val, model, gkey = s.GrahamIntrinsic, "Graham intrinsic value", "graham_intrinsic"
		}
		if val == nil || *val <= 0 {
			return Result{Unavailable: "no " + model}
		}
		g := *val
		gap := (s.Price/g - 1) * 100
		return Result{Hit: s.Price <= g*(1+r.Threshold/100), Value: gap,
			Title:    fmt.Sprintf("%s near %s", sym, model),
			TitleKey: gkey, TitleArgs: map[string]string{"symbol": sym},
			Message: fmt.Sprintf("%s at %s vs %s LKR %s (%+.1f%%). Heuristic, not advice.", sym, px, model, f2(g), gap)}

	case KindPEBelow, KindPBBelow:
		v, m := s.PE, "P/E"
		if r.Kind == KindPBBelow {
			v, m = s.PB, "P/B"
		}
		if v == nil || *v <= 0 {
			return Result{Unavailable: "no " + m}
		}
		return Result{Hit: *v <= r.Threshold, Value: *v, Title: fmt.Sprintf("%s %s %.2f", sym, m, *v),
			TitleKey: "ratio_value", TitleArgs: map[string]string{"symbol": sym, "metric": m, "v": fmt.Sprintf("%.2f", *v)},
			Message: fmt.Sprintf("%s %s %.2f (threshold %s), price %s", sym, m, *v, fmtNum(r.Threshold), px)}

	case KindPESector, KindPBSector:
		v, med, m := s.PE, s.PEMedian, "P/E"
		if r.Kind == KindPBSector {
			v, med, m = s.PB, s.PBMedian, "P/B"
		}
		if v == nil || *v <= 0 {
			return Result{Unavailable: "no " + m}
		}
		if med == nil || *med <= 0 {
			return Result{Unavailable: "no sector median"}
		}
		limit := *med * r.Threshold
		return Result{Hit: *v < limit, Value: *v,
			Title:    fmt.Sprintf("%s %s below sector median", sym, m),
			TitleKey: "below_sector_median", TitleArgs: map[string]string{"symbol": sym, "metric": m},
			Message: fmt.Sprintf("%s %s %.2f vs %s sector median %.2f, price %s", sym, m, *v, s.Sector, *med, px)}

	case KindDYAbove:
		if s.DY == nil {
			return Result{Unavailable: "no dividend yield"}
		}
		return Result{Hit: *s.DY >= r.Threshold, Value: *s.DY, Title: fmt.Sprintf("%s yield %.2f%%", sym, *s.DY),
			TitleKey: "dy", TitleArgs: map[string]string{"symbol": sym, "v": fmt.Sprintf("%.2f", *s.DY)},
			Message: fmt.Sprintf("%s trailing dividend yield %.2f%% (threshold %s%%), price %s", sym, *s.DY, fmtNum(r.Threshold), px)}

	case KindCrossing:
		hit := s.CrossingVolume > 0 && s.CrossingValue >= r.Threshold
		return Result{Hit: hit, Value: s.CrossingValue, Title: sym + " crossing",
			TitleKey: "crossing", TitleArgs: map[string]string{"symbol": sym},
			Message: fmt.Sprintf("%s crossing today: %d shares, about LKR %s", sym, s.CrossingVolume, fmtBig(s.CrossingValue))}
	}
	return Result{Unavailable: "not a market-condition rule"}
}

func checkMA(r Rule, s Snapshot, px string) Result {
	sym := s.Symbol
	switch r.Condition {
	case "golden_cross", "death_cross":
		if s.CrossState == "" {
			return Result{Unavailable: "no SMA-50/200 history"}
		}
		hit := s.CrossState == r.Condition && s.CrossDate != ""
		name := "Golden cross"
		if r.Condition == "death_cross" {
			name = "Death cross"
		}
		return Result{Hit: hit, EventKey: s.CrossDate, Value: s.Price, Title: fmt.Sprintf("%s %s", sym, strings.ToLower(name)),
			TitleKey: r.Condition, TitleArgs: map[string]string{"symbol": sym},
			Message: fmt.Sprintf("%s: %s on %s (SMA-50 crossed SMA-200), price %s", sym, name, s.CrossDate, px)}
	}
	var avg *float64
	name := "SMA-50"
	if strings.HasSuffix(r.Condition, "sma200") {
		avg, name = s.SMA200, "SMA-200"
	} else {
		avg = s.SMA50
	}
	if avg == nil || *avg <= 0 {
		return Result{Unavailable: "no " + name}
	}
	above := strings.HasPrefix(r.Condition, "price_above")
	hit := s.Price > *avg
	dir := "above"
	if !above {
		hit = s.Price < *avg
		dir = "below"
	}
	return Result{Hit: hit, Value: s.Price, Title: fmt.Sprintf("%s crossed %s %s", sym, dir, name),
		TitleKey: "ma_" + dir, TitleArgs: map[string]string{"symbol": sym, "ma": name},
		Message: fmt.Sprintf("%s at %s crossed %s its %s (LKR %s)", sym, px, dir, name, f2(*avg))}
}

// State is the persisted evaluation state of one (rule, symbol) pair.
type State struct {
	Known bool // a state row exists
	Hit   bool
	Level *float64
	Seq   int
}

// Decision says whether to notify and what to persist.
type Decision struct {
	Fire bool
	// Key distinguishes this occurrence; combined with rule id and symbol it
	// forms the per-user de-duplication key.
	Key     string
	State   State
	Changed bool // State must be written back
	Title   string
	Message string
	// TitleKey and TitleArgs carry the title's translation key; see Result.
	TitleKey  string
	TitleArgs map[string]string
}

// Decide turns a check result into a notification decision according to the
// rule's repeat mode. tradeDate is the session date of the data (not the wall
// clock), so a stale weekend snapshot cannot fire a "daily" rule again.
func Decide(r Rule, res Result, prev State, tradeDate, createdDate string) Decision {
	d := Decision{State: prev, Title: res.Title, Message: res.Message, TitleKey: res.TitleKey, TitleArgs: res.TitleArgs}
	if res.Unavailable != "" {
		return d
	}

	if r.Kind == KindRoundLevel {
		if res.Level == nil {
			return d
		}
		cur := *res.Level
		d.State.Known = true
		d.State.Level = &cur
		if prev.Level == nil {
			d.Changed = true // first sighting only records the band
			return d
		}
		old := *prev.Level
		if cur == old {
			return d
		}
		d.Changed = true
		up := cur > old
		if (r.Condition == "up" && !up) || (r.Condition == "down" && up) {
			return d
		}
		boundary := cur * r.Threshold
		dir := "above"
		if !up {
			boundary = (cur + 1) * r.Threshold
			dir = "below"
		}
		d.Title = fmt.Sprintf("%s crossed %s LKR %s", res.Symbol, dir, fmtNum(boundary))
		d.TitleKey, d.TitleArgs = "round_"+dir, map[string]string{"symbol": res.Symbol, "level": fmtNum(boundary)}
		d.Message = fmt.Sprintf("%s at LKR %s crossed %s the round level LKR %s", res.Symbol, f2(res.Value), dir, fmtNum(boundary))
		d.Fire, d.Key = true, repeatKey(r.Repeat, tradeDate, "", prev.Seq)
		if r.Repeat == RepeatEvery {
			d.State.Seq++
		}
		return d
	}

	// Discrete events: only occurrences dated on or after the rule's creation count.
	if res.EventKey != "" || (r.Kind == KindMACross && (r.Condition == "golden_cross" || r.Condition == "death_cross")) {
		if !res.Hit || res.EventKey == "" || res.EventKey < createdDate {
			return d
		}
		d.Fire, d.Key = true, repeatKey(r.Repeat, tradeDate, "x:"+res.EventKey, prev.Seq)
		return d
	}

	d.State.Known = true
	d.State.Hit = res.Hit
	d.Changed = !prev.Known || prev.Hit != res.Hit
	if !res.Hit {
		return d
	}
	switch r.Repeat {
	case RepeatEvery:
		if r.Kind == KindCrossing {
			// A crossing is a once-a-day fact: key it by session date.
			d.Fire, d.Key = true, "d:"+tradeDate
			return d
		}
		if prev.Hit {
			return d
		}
		d.Fire, d.Key = true, fmt.Sprintf("e:%d", prev.Seq+1)
		d.State.Seq = prev.Seq + 1
		d.Changed = true
	default:
		d.Fire, d.Key = true, repeatKey(r.Repeat, tradeDate, "", prev.Seq)
	}
	return d
}

func repeatKey(repeat, tradeDate, eventKey string, seq int) string {
	switch repeat {
	case RepeatOnce:
		return "once"
	case RepeatDaily:
		return "d:" + tradeDate
	}
	if eventKey != "" {
		return eventKey
	}
	return fmt.Sprintf("e:%d", seq+1)
}

// DedupeKey is the per-user unique key of a rule firing.
func DedupeKey(ruleID int64, symbol, key string) string {
	return fmt.Sprintf("a:%d:%s:%s", ruleID, strings.ToUpper(symbol), key)
}
