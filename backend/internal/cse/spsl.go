package cse

import (
	"context"
	"errors"
	"strings"
)

// IndexConstituent is one security in an index basket.
type IndexConstituent struct {
	ID     int64  `json:"id"`
	Symbol string `json:"symbol"`
	Name   string `json:"name"`
}

// SPSL20SourceURL is the endpoint behind the S&P SL20 table on cse.lk's Indices
// page (https://www.cse.lk/listed-entities/indices).
const SPSL20SourceURL = "https://www.cse.lk/api/spsl"

// spslRow is one row of the spsl response.
type spslRow struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Symbol string `json:"symbol"`
}

// SPSL20Constituents fetches the current S&P Sri Lanka 20 constituents from CSE
// (one request). A company with two listed share classes in the index appears
// once per class, so the list can be longer than 20.
func (c *Client) SPSL20Constituents(ctx context.Context) ([]IndexConstituent, error) {
	var raw struct {
		ReqSNPIndices []spslRow `json:"reqSNPIndices"`
	}
	if err := c.postForm(ctx, "spsl", nil, &raw); err != nil {
		return nil, err
	}
	return parseConstituents(raw.ReqSNPIndices)
}

func parseConstituents(rows []spslRow) ([]IndexConstituent, error) {
	seen := map[string]bool{}
	out := make([]IndexConstituent, 0, len(rows))
	for _, r := range rows {
		sym := strings.ToUpper(strings.TrimSpace(r.Symbol))
		if sym == "" || seen[sym] {
			continue
		}
		seen[sym] = true
		out = append(out, IndexConstituent{ID: r.ID, Symbol: sym, Name: strings.TrimSpace(r.Name)})
	}
	if len(out) == 0 {
		return nil, errors.New("spsl: no constituents in response")
	}
	return out, nil
}
