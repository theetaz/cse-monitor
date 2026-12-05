package worldmkt

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// WFPMarket is the market whose retail prices are kept.
const WFPMarket = "Colombo City"

// WFPSeriesPrefix prefixes the persisted WFP series ids.
const WFPSeriesPrefix = "wfp.colombo."

// FoodPricePoint is one monthly WFP retail price.
type FoodPricePoint struct {
	Commodity string  `json:"commodity"`
	Category  string  `json:"category"`
	Unit      string  `json:"unit"` // "KG", "Unit", "L"
	Date      string  `json:"date"` // YYYY-MM-DD (WFP uses the 15th of the month)
	Price     float64 `json:"price"`
}

// FoodSeriesID returns the persisted series id of a commodity.
func FoodSeriesID(commodity string) string {
	return WFPSeriesPrefix + slug(commodity)
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	return strings.Trim(slugRe.ReplaceAllString(strings.ToLower(s), "_"), "_")
}

// ParseWFPCSV reads the HDX WFP food prices file and returns the retail LKR
// prices of `market` since `from` (YYYY-MM-DD, inclusive), oldest first.
func ParseWFPCSV(r io.Reader, market, from string) ([]FoodPricePoint, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	header, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("wfp csv: %w", err)
	}
	idx := map[string]int{}
	for i, h := range header {
		idx[strings.TrimSpace(strings.ToLower(h))] = i
	}
	for _, need := range []string{"date", "market", "category", "commodity", "unit", "pricetype", "currency", "price"} {
		if _, ok := idx[need]; !ok {
			return nil, fmt.Errorf("wfp csv: column %q missing", need)
		}
	}
	get := func(rec []string, k string) string {
		i := idx[k]
		if i < len(rec) {
			return strings.TrimSpace(rec[i])
		}
		return ""
	}
	var out []FoodPricePoint
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}
		d := get(rec, "date")
		if len(d) != 10 || d[0] == '#' || d < from {
			continue // the HXL tag row starts with '#'
		}
		if !strings.EqualFold(get(rec, "market"), market) || !strings.EqualFold(get(rec, "pricetype"), "Retail") || get(rec, "currency") != "LKR" {
			continue
		}
		p, err := strconv.ParseFloat(get(rec, "price"), 64)
		if err != nil || p <= 0 {
			continue
		}
		out = append(out, FoodPricePoint{Commodity: get(rec, "commodity"), Category: get(rec, "category"), Unit: get(rec, "unit"), Date: d, Price: p})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("wfp csv: no retail LKR prices for %s since %s", market, from)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Commodity != out[j].Commodity {
			return out[i].Commodity < out[j].Commodity
		}
		return out[i].Date < out[j].Date
	})
	return out, nil
}

// FindWFPResource returns the food prices CSV link from an HDX package_show
// response.
func FindWFPResource(raw []byte) (string, string, error) {
	var pkg struct {
		Success bool `json:"success"`
		Result  struct {
			LastModified string `json:"last_modified"`
			Resources    []struct {
				Name string `json:"name"`
				URL  string `json:"url"`
			} `json:"resources"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &pkg); err != nil {
		return "", "", fmt.Errorf("hdx package: %w", err)
	}
	for _, r := range pkg.Result.Resources {
		if strings.HasSuffix(strings.ToLower(r.URL), "wfp_food_prices_lka.csv") {
			return r.URL, pkg.Result.LastModified, nil
		}
	}
	return "", "", errors.New("hdx package: food prices CSV resource not found")
}

// FetchWFP downloads the WFP food prices for Colombo since `from`. Two
// requests (package metadata, then the CSV of about 5 MB).
func (c *Client) FetchWFP(ctx context.Context, from string) ([]FoodPricePoint, string, error) {
	meta, err := c.do(ctx, http.MethodGet, c.urls.WFPPackage, nil, 2<<20)
	if err != nil {
		return nil, "", err
	}
	link, _, err := FindWFPResource(meta)
	if err != nil {
		return nil, "", err
	}
	raw, err := c.do(ctx, http.MethodGet, link, nil, 40<<20)
	if err != nil {
		return nil, "", err
	}
	pts, err := ParseWFPCSV(bytes.NewReader(raw), WFPMarket, from)
	return pts, link, err
}

// FoodUnit maps a WFP unit to the stored unit code.
func FoodUnit(u string) string {
	switch strings.ToLower(strings.TrimSpace(u)) {
	case "kg":
		return "lkr_per_kg"
	case "unit":
		return "lkr_each"
	case "l":
		return "lkr_per_l"
	case "400 g":
		return "lkr_per_400g"
	}
	return "lkr_per_" + slug(u)
}
