package papertrade

import (
	"strings"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
)

var cal = marketcal.New([]marketcal.Holiday{{Date: "2026-12-25", Name: "Christmas Day"}}, []int{2026})

func at(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, marketcal.Colombo)
	if err != nil {
		panic(err)
	}
	return t
}

func quote(now time.Time, price float64, vol int64) cse.StockQuote {
	return cse.StockQuote{Symbol: "JKH.N0000", Price: price, PrevClose: 100, High: 104, Low: 98, Volume: vol,
		LastTradedTime: now.Add(-time.Minute).UnixMilli()}
}

func TestDecideOnlyInSession(t *testing.T) {
	o := Order{Side: "BUY", Type: "market", Shares: 100, Validity: "day"}
	for _, ts := range []string{"2026-12-02 09:29", "2026-12-02 14:30", "2026-12-05 11:00", "2026-12-25 11:00"} {
		now := at(ts)
		if d := Decide(o, quote(now, 101, 10_000), now, cal, 10); d.Fill || !strings.Contains(d.Reason, "market closed") {
			t.Fatalf("%s: %+v", ts, d)
		}
	}
	now := at("2026-12-02 10:15")
	if d := Decide(o, quote(now, 101, 10_000), now, cal, 10); !d.Fill || d.Price != 101 {
		t.Fatalf("in session: %+v", d)
	}
}

func TestDecideStaleQuoteVolumeAndLimit(t *testing.T) {
	now := at("2026-12-02 10:15")
	q := quote(now, 101, 10_000)
	q.LastTradedTime = at("2026-12-01 14:00").UnixMilli() // yesterday's trade
	if d := Decide(Order{Side: "BUY", Type: "market", Shares: 1}, q, now, cal, 10); d.Fill {
		t.Fatal("stale quote filled")
	}
	q = quote(now, 101, 50)
	if d := Decide(Order{Side: "BUY", Type: "market", Shares: 100}, q, now, cal, 10); d.Fill || !strings.Contains(d.Reason, "volume") {
		t.Fatalf("larger than volume: %+v", d)
	}
	q = quote(now, 101, 10_000)
	if d := Decide(Order{Side: "BUY", Type: "limit", Shares: 100, Limit: 100.5}, q, now, cal, 10); d.Fill {
		t.Fatal("buy limit below last filled")
	}
	if d := Decide(Order{Side: "BUY", Type: "limit", Shares: 100, Limit: 101}, q, now, cal, 10); !d.Fill || d.Price != 101 {
		t.Fatalf("buy limit at last: %+v", d)
	}
	if d := Decide(Order{Side: "SELL", Type: "limit", Shares: 100, Limit: 102}, q, now, cal, 10); d.Fill {
		t.Fatal("sell limit above last filled")
	}
	q.Price = 111 // outside the ±10% band and the reported range
	q.High = 111
	if d := Decide(Order{Side: "BUY", Type: "market", Shares: 1}, q, now, cal, 10); d.Fill || !strings.Contains(d.Reason, "band") {
		t.Fatalf("outside band: %+v", d)
	}
}

func TestValidate(t *testing.T) {
	q := cse.StockQuote{Price: 101, PrevClose: 100}
	cases := []struct {
		o   Order
		bad string
	}{
		{Order{Side: "BUY", Type: "market", Shares: 10.5, Validity: "day"}, "whole number"},
		{Order{Side: "BUY", Type: "market", Shares: 0, Validity: "day"}, "whole number"},
		{Order{Side: "BUY", Type: "limit", Shares: 10, Limit: 111, Validity: "day"}, "price band"},
		{Order{Side: "SELL", Type: "limit", Shares: 10, Limit: 89.99, Validity: "gtc"}, "price band"},
		{Order{Side: "BUY", Type: "market", Shares: 10, Validity: "gtc"}, "day orders"},
		{Order{Side: "HOLD", Type: "market", Shares: 10, Validity: "day"}, "side"},
	}
	for _, c := range cases {
		if err := Validate(c.o, q, 10); err == nil || !strings.Contains(err.Error(), c.bad) {
			t.Fatalf("%+v: %v", c.o, err)
		}
	}
	if err := Validate(Order{Side: "BUY", Type: "limit", Shares: 10, Limit: 110, Validity: "gtc"}, q, 10); err != nil {
		t.Fatalf("limit at the band edge: %v", err)
	}
	if lo, hi, _ := Band(q, 10); lo != 90 || hi != 110 {
		t.Fatalf("band %v %v", lo, hi)
	}
}

func TestExpiry(t *testing.T) {
	// Placed on Friday evening: first eligible session is Monday, expires at Monday's close.
	s, e := Expiry(cal, at("2026-12-04 18:00"), "day")
	if marketcal.DateString(s) != "2026-12-07" || !e.Equal(at("2026-12-07 14:30")) {
		t.Fatalf("day order: %v %v", s, e)
	}
	// Placed in session: today.
	s, e = Expiry(cal, at("2026-12-02 11:00"), "day")
	if marketcal.DateString(s) != "2026-12-02" || !e.Equal(at("2026-12-02 14:30")) {
		t.Fatalf("in-session: %v %v", s, e)
	}
	_, e = Expiry(cal, at("2026-12-02 11:00"), "gtc")
	if !e.Equal(at("2027-01-01 11:00")) {
		t.Fatalf("gtc: %v", e)
	}
}
