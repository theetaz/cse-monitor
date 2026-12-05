package portfolio

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
)

// IsXLSX reports whether data looks like an Office Open XML workbook (a zip).
func IsXLSX(data []byte) bool {
	return len(data) > 4 && bytes.Equal(data[:4], []byte("PK\x03\x04"))
}

// ReadXLSXRows returns the cell text of the first worksheet, row by row.
// Numbers are returned as written in the file (Excel dates stay serial
// numbers; parseDateCell converts them). Only the standard library is used.
func ReadXLSXRows(data []byte) ([][]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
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
		if f.UncompressedSize64 > 32<<20 {
			return nil, errors.New("xlsx part too large")
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(io.LimitReader(rc, 32<<20))
	}

	sheet, err := firstSheetPart(read)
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
			return nil, fmt.Errorf("shared strings: %w", err)
		}
		for _, si := range sst.SI {
			if si.T != "" || len(si.R) == 0 {
				shared = append(shared, si.T)
				continue
			}
			var b strings.Builder
			for _, r := range si.R {
				b.WriteString(r.T)
			}
			shared = append(shared, b.String())
		}
	}
	raw, err := read(sheet)
	if err != nil {
		return nil, err
	}
	var ws struct {
		Rows []struct {
			R     int `xml:"r,attr"`
			Cells []struct {
				Ref string `xml:"r,attr"`
				T   string `xml:"t,attr"`
				V   string `xml:"v"`
				Is  struct {
					T string `xml:"t"`
				} `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal(raw, &ws); err != nil {
		return nil, fmt.Errorf("worksheet: %w", err)
	}
	var out [][]string
	for _, row := range ws.Rows {
		for row.R > len(out)+1 {
			out = append(out, nil) // keep empty rows so row numbers match the file
		}
		var cells []string
		for i, c := range row.Cells {
			col := i
			if c.Ref != "" {
				col = columnIndex(c.Ref)
			}
			for len(cells) < col {
				cells = append(cells, "")
			}
			v := c.V
			switch c.T {
			case "s":
				if n, err := strconv.Atoi(c.V); err == nil && n >= 0 && n < len(shared) {
					v = shared[n]
				}
			case "inlineStr":
				v = c.Is.T
			case "b":
				if v == "1" {
					v = "TRUE"
				} else {
					v = "FALSE"
				}
			}
			if col < len(cells) {
				cells[col] = v
			} else {
				cells = append(cells, v)
			}
		}
		out = append(out, cells)
	}
	return out, nil
}

// columnIndex converts a cell reference such as "C12" to a zero-based column.
func columnIndex(ref string) int {
	n := 0
	for _, r := range ref {
		if r < 'A' || r > 'Z' {
			break
		}
		n = n*26 + int(r-'A'+1)
	}
	return n - 1
}

func firstSheetPart(read func(string) ([]byte, error)) (string, error) {
	wb, err := read("xl/workbook.xml")
	if err != nil {
		return "", err
	}
	var w struct {
		Sheets []struct {
			RID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := xml.Unmarshal(wb, &w); err != nil {
		return "", fmt.Errorf("workbook: %w", err)
	}
	if len(w.Sheets) == 0 {
		return "", errors.New("workbook has no sheets")
	}
	rels, err := read("xl/_rels/workbook.xml.rels")
	if err != nil {
		return "xl/worksheets/sheet1.xml", nil
	}
	var r struct {
		Rel []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := xml.Unmarshal(rels, &r); err != nil {
		return "", fmt.Errorf("workbook rels: %w", err)
	}
	for _, rel := range r.Rel {
		if rel.ID == w.Sheets[0].RID {
			t := strings.TrimPrefix(rel.Target, "/")
			if !strings.HasPrefix(t, "xl/") {
				t = path.Join("xl", t)
			}
			return t, nil
		}
	}
	return "xl/worksheets/sheet1.xml", nil
}
