package worldmkt

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"sync"
)

// SriLankaM49 is Sri Lanka's UN M49 / Comtrade reporter code.
const SriLankaM49 = 144

// Trade flow and breakdown kinds.
const (
	FlowExport = "X"
	FlowImport = "M"

	KindPartner = "partner"
	KindProduct = "product"
)

//go:embed comtrade_reference.json
var comtradeRefJSON []byte

type comtradeRef struct {
	Partners map[string]struct {
		Name  string `json:"name"`
		ISO3  string `json:"iso3"`
		Group bool   `json:"group"`
	} `json:"partners"`
	HS2 map[string]string `json:"hs2"`
}

var (
	refOnce sync.Once
	ref     comtradeRef
)

func reference() *comtradeRef {
	refOnce.Do(func() { _ = json.Unmarshal(comtradeRefJSON, &ref) })
	return &ref
}

// PartnerName returns the Comtrade name and ISO3 code of a partner area and
// whether it is a country (not a group or "areas nes").
func PartnerName(code int) (name, iso3 string, country bool) {
	p, ok := reference().Partners[strconv.Itoa(code)]
	if !ok {
		return fmt.Sprintf("Area %d", code), "", false
	}
	return p.Name, p.ISO3, !p.Group && len(p.ISO3) == 3 && p.ISO3[0] != '_' && p.ISO3[0] != 'X'
}

// HSChapterName returns the HS 2-digit chapter description.
func HSChapterName(code string) string {
	if n, ok := reference().HS2[code]; ok {
		return n
	}
	return "HS " + code
}

// TradeRow is one annual trade value of Sri Lanka by partner or HS chapter.
type TradeRow struct {
	Year  int     `json:"year"`
	Flow  string  `json:"flow"` // "X" exports, "M" imports
	Kind  string  `json:"kind"` // "partner" or "product"
	Code  string  `json:"code"` // partner M49 code or HS chapter ("09")
	Name  string  `json:"name"`
	ISO3  string  `json:"iso3,omitempty"`
	Value float64 `json:"valueUsd"`
}

type comtradeResp struct {
	Count int    `json:"count"`
	Error string `json:"error"`
	Data  []struct {
		RefYear      int     `json:"refYear"`
		FlowCode     string  `json:"flowCode"`
		PartnerCode  int     `json:"partnerCode"`
		CmdCode      string  `json:"cmdCode"`
		PrimaryValue float64 `json:"primaryValue"`
	} `json:"data"`
}

// ParseComtrade reads a Comtrade preview response. For KindPartner the
// world total (partner 0) is returned as code "0" and non-country areas are
// kept but named; for KindProduct the rows are HS chapters with partner 0.
func ParseComtrade(raw []byte, kind string) ([]TradeRow, error) {
	var r comtradeResp
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("comtrade: %w", err)
	}
	if r.Error != "" {
		return nil, fmt.Errorf("comtrade: %s", r.Error)
	}
	var out []TradeRow
	for _, d := range r.Data {
		if d.PrimaryValue <= 0 {
			continue
		}
		row := TradeRow{Year: d.RefYear, Flow: d.FlowCode, Kind: kind, Value: d.PrimaryValue}
		switch kind {
		case KindPartner:
			if d.CmdCode != "TOTAL" {
				continue
			}
			row.Code = strconv.Itoa(d.PartnerCode)
			if d.PartnerCode == 0 {
				row.Name = "World"
			} else {
				row.Name, row.ISO3, _ = PartnerName(d.PartnerCode)
			}
		case KindProduct:
			if d.PartnerCode != 0 || len(d.CmdCode) != 2 {
				continue
			}
			row.Code, row.Name = d.CmdCode, HSChapterName(d.CmdCode)
		default:
			return nil, fmt.Errorf("comtrade: unknown kind %q", kind)
		}
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Value > out[j].Value })
	return out, nil
}

// FetchComtrade fetches Sri Lanka's annual trade for one year, flow and
// breakdown. One request (the preview API returns at most 500 rows, enough
// for every partner or every HS chapter).
func (c *Client) FetchComtrade(ctx context.Context, year int, flow, kind string) ([]TradeRow, error) {
	q := url.Values{}
	q.Set("reporterCode", strconv.Itoa(SriLankaM49))
	q.Set("period", strconv.Itoa(year))
	q.Set("flowCode", flow)
	q.Set("customsCode", "C00")
	q.Set("motCode", "0")
	q.Set("partner2Code", "0")
	switch kind {
	case KindPartner:
		q.Set("cmdCode", "TOTAL")
	case KindProduct:
		q.Set("cmdCode", "AG2")
		q.Set("partnerCode", "0")
	default:
		return nil, errors.New("comtrade: unknown kind")
	}
	raw, err := c.do(ctx, http.MethodGet, withQuery(c.urls.ComtradePreview, q), nil, 8<<20)
	if err != nil {
		return nil, err
	}
	return ParseComtrade(raw, kind)
}
