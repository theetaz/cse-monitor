package worldmkt

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

// sheetRows reads every row of one named worksheet of an .xlsx workbook as
// cell text keyed by column letters ("A", "BR"). Shared strings and inline
// strings are resolved; numbers are returned as written in the file.
func sheetRows(xlsx []byte, sheetName string) ([]map[string]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(xlsx), int64(len(xlsx)))
	if err != nil {
		return nil, fmt.Errorf("xlsx: %w", err)
	}
	read := func(name string) ([]byte, error) {
		for _, f := range zr.File {
			if f.Name == name {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				return io.ReadAll(io.LimitReader(rc, 64<<20))
			}
		}
		return nil, fmt.Errorf("xlsx: part %s not found", name)
	}
	part, err := sheetPart(read, sheetName)
	if err != nil {
		return nil, err
	}
	var shared []string
	if raw, err := read("xl/sharedStrings.xml"); err == nil {
		var sst struct {
			SI []struct {
				T string `xml:"t"`
				R []struct {
					T string `xml:"t"`
				} `xml:"r"`
			} `xml:"si"`
		}
		if err := xml.Unmarshal(raw, &sst); err != nil {
			return nil, fmt.Errorf("xlsx shared strings: %w", err)
		}
		for _, si := range sst.SI {
			s := si.T
			for _, r := range si.R {
				s += r.T
			}
			shared = append(shared, s)
		}
	}
	raw, err := read(part)
	if err != nil {
		return nil, err
	}
	var ws struct {
		Rows []struct {
			Cells []struct {
				Ref string `xml:"r,attr"`
				T   string `xml:"t,attr"`
				V   string `xml:"v"`
				IS  struct {
					T string `xml:"t"`
				} `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal(raw, &ws); err != nil {
		return nil, fmt.Errorf("xlsx sheet: %w", err)
	}
	out := make([]map[string]string, 0, len(ws.Rows))
	for _, row := range ws.Rows {
		m := make(map[string]string, len(row.Cells))
		for _, c := range row.Cells {
			col := strings.TrimRight(c.Ref, "0123456789")
			v := c.V
			switch c.T {
			case "s":
				var idx int
				if _, err := fmt.Sscanf(c.V, "%d", &idx); err == nil && idx >= 0 && idx < len(shared) {
					v = shared[idx]
				}
			case "inlineStr":
				v = c.IS.T
			}
			if v != "" {
				m[col] = v
			}
		}
		out = append(out, m)
	}
	return out, nil
}

func sheetPart(read func(string) ([]byte, error), name string) (string, error) {
	wb, err := read("xl/workbook.xml")
	if err != nil {
		return "", err
	}
	var book struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			RID  string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := xml.Unmarshal(wb, &book); err != nil {
		return "", fmt.Errorf("xlsx workbook: %w", err)
	}
	rid := ""
	for _, s := range book.Sheets {
		if strings.EqualFold(strings.TrimSpace(s.Name), name) {
			rid = s.RID
		}
	}
	if rid == "" {
		return "", fmt.Errorf("xlsx: sheet %q not found", name)
	}
	rels, err := read("xl/_rels/workbook.xml.rels")
	if err != nil {
		return "", err
	}
	var rs struct {
		Rel []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := xml.Unmarshal(rels, &rs); err != nil {
		return "", fmt.Errorf("xlsx rels: %w", err)
	}
	for _, r := range rs.Rel {
		if r.ID == rid {
			t := strings.TrimPrefix(r.Target, "/")
			if !strings.HasPrefix(t, "xl/") {
				t = path.Join("xl", t)
			}
			return t, nil
		}
	}
	return "", errors.New("xlsx: sheet relationship not found")
}
