package cbsl

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// RatePoint is a dated value from a CBSL historical rates workbook.
type RatePoint struct {
	Date  string  // YYYY-MM-DD (effective date)
	Value float64 // per cent
}

// ParseHistoricalPolicyRates reads the CBSL historical_policy_interest_rates.xlsx
// workbook and returns the dated rows of the named sheet ("OPR" or "SRR"),
// oldest first. Only the standard library is used (xlsx is zipped XML).
func ParseHistoricalPolicyRates(xlsx []byte, sheetName string) ([]RatePoint, error) {
	zr, err := zip.NewReader(bytes.NewReader(xlsx), int64(len(xlsx)))
	if err != nil {
		return nil, fmt.Errorf("open xlsx: %w", err)
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	read := func(name string) ([]byte, error) {
		f, ok := files[name]
		if !ok {
			return nil, fmt.Errorf("xlsx part %s missing", name)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(io.LimitReader(rc, 8<<20))
	}

	shared, err := readSharedStrings(read)
	if err != nil {
		return nil, err
	}
	sheetPath, err := sheetPartByName(read, sheetName)
	if err != nil {
		return nil, err
	}
	raw, err := read(sheetPath)
	if err != nil {
		return nil, err
	}

	var ws struct {
		Rows []struct {
			Cells []struct {
				Ref  string `xml:"r,attr"`
				Type string `xml:"t,attr"`
				V    string `xml:"v"`
				IS   struct {
					T string `xml:"t"`
				} `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal(raw, &ws); err != nil {
		return nil, fmt.Errorf("parse sheet %s: %w", sheetName, err)
	}

	var out []RatePoint
	for _, row := range ws.Rows {
		var dateStr string
		var val *float64
		for _, c := range row.Cells {
			text := c.V
			switch c.Type {
			case "s":
				if i, err := strconv.Atoi(c.V); err == nil && i >= 0 && i < len(shared) {
					text = shared[i]
				}
			case "inlineStr":
				text = c.IS.T
			}
			text = strings.TrimSpace(text)
			col := strings.TrimRight(c.Ref, "0123456789")
			switch col {
			case "B":
				dateStr = text
			case "C":
				if v, err := strconv.ParseFloat(strings.Fields(text + " x")[0], 64); err == nil {
					val = &v
				}
			}
		}
		if val == nil || dateStr == "" {
			continue
		}
		d, ok := parseDottedOrSerialDate(dateStr)
		if !ok {
			continue
		}
		out = append(out, RatePoint{Date: d, Value: *val})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	if len(out) == 0 {
		return nil, fmt.Errorf("sheet %s: no dated rows", sheetName)
	}
	return out, nil
}

var dottedDateRe = regexp.MustCompile(`^(\d{2})\.(\d{2})\.(\d{4})$`)

func parseDottedOrSerialDate(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if m := dottedDateRe.FindStringSubmatch(s); m != nil {
		t, err := time.Parse("02.01.2006", s)
		if err != nil {
			return "", false
		}
		return t.Format("2006-01-02"), true
	}
	// Excel serial date (days since 1899-12-30).
	if n, err := strconv.ParseFloat(s, 64); err == nil && n > 20000 && n < 80000 {
		t := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(n))
		return t.Format("2006-01-02"), true
	}
	return "", false
}

func readSharedStrings(read func(string) ([]byte, error)) ([]string, error) {
	raw, err := read("xl/sharedStrings.xml")
	if err != nil {
		return nil, nil // workbooks without shared strings are valid
	}
	var sst struct {
		SI []struct {
			T string `xml:"t"`
			R []struct {
				T string `xml:"t"`
			} `xml:"r"`
		} `xml:"si"`
	}
	if err := xml.Unmarshal(raw, &sst); err != nil {
		return nil, fmt.Errorf("parse shared strings: %w", err)
	}
	out := make([]string, len(sst.SI))
	for i, si := range sst.SI {
		if si.T != "" {
			out[i] = si.T
			continue
		}
		var b strings.Builder
		for _, r := range si.R {
			b.WriteString(r.T)
		}
		out[i] = b.String()
	}
	return out, nil
}

func sheetPartByName(read func(string) ([]byte, error), name string) (string, error) {
	wbRaw, err := read("xl/workbook.xml")
	if err != nil {
		return "", err
	}
	var wb struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			RID  string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := xml.Unmarshal(wbRaw, &wb); err != nil {
		return "", fmt.Errorf("parse workbook: %w", err)
	}
	rid := ""
	for _, s := range wb.Sheets {
		if strings.EqualFold(strings.TrimSpace(s.Name), name) {
			rid = s.RID
			break
		}
	}
	if rid == "" {
		return "", fmt.Errorf("sheet %q not found", name)
	}
	relRaw, err := read("xl/_rels/workbook.xml.rels")
	if err != nil {
		return "", err
	}
	var rels struct {
		Rel []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := xml.Unmarshal(relRaw, &rels); err != nil {
		return "", fmt.Errorf("parse workbook rels: %w", err)
	}
	for _, r := range rels.Rel {
		if r.ID == rid {
			t := r.Target
			if strings.HasPrefix(t, "/") {
				return strings.TrimPrefix(t, "/"), nil
			}
			return path.Join("xl", t), nil
		}
	}
	return "", errors.New("sheet relationship not found")
}
