package pdf

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
)

var (
	// Comparative financial statement row patterns: label followed by current & prior numeric columns.
	numTokenRe = regexp.MustCompile(`(\(?-?[0-9]{1,3}(?:,[0-9]{3})+(?:\.[0-9]+)?\)?|\(?-?[0-9]+\.[0-9]+\)?)`)
	revLineRe  = regexp.MustCompile(`(?im)^\s*(?:revenue|turnover|interest\s+income|gross\s+income|total\s+operating\s+income)\b(.*)$`)
	gpLineRe   = regexp.MustCompile(`(?im)^\s*(?:gross\s+profit|net\s+interest\s+income|net\s+operating\s+income)\b(.*)$`)
	pbtLineRe  = regexp.MustCompile(`(?im)^\s*(?:profit(?:\s*/\s*\(?loss\)?)?\s+before\s+(?:income\s+)?tax(?:ation)?)\b(.*)$`)
	npLineRe   = regexp.MustCompile(`(?im)^\s*(?:profit(?:\s*/\s*\(?loss\)?)?\s+for\s+the\s+(?:period|year)|profit\s+after\s+tax|net\s+profit(?:\s+for\s+the\s+period)?)\b(.*)$`)
	epsLineRe      = regexp.MustCompile(`(?im)^\s*(?:basic(?:\s*/\s*diluted)?\s+)?earnings\s+per\s+share\b(.*)$`)
	epsMultiLineRe = regexp.MustCompile(`(?im)earnings\s+per\s+share[^\n]*\r?\n\s*basic(?:\s*/\s*diluted)?\b([^\n]+)`)
	navLineRe      = regexp.MustCompile(`(?im)^\s*net\s+assets?(?:\s+value)?\s+per\s+(?:ordinary\s+)?share\b(.*)$`)

	// Unit scale detection (SLFRS interim reports typically state Rs. '000, Rs. ’000, or Rs. Mn).
	scaleThousandRe = regexp.MustCompile(`(?i)(?:rs\.?|lkr)\s*['’` + "`" + `‘]?\s*000s?\b|in\s+thousands`)
	scaleMillionRe  = regexp.MustCompile(`(?i)(?:rs\.?|lkr)\s*(?:mn|million|m\b)|in\s+millions`)

	// Top 20 Largest Shareholders header and row matcher (supports both 1-period and comparative 2-period tables).
	shHeaderRe = regexp.MustCompile(`(?i)(?:20|twenty)\s+(?:largest|major)\s+shareholders|major\s+shareholders\s+of\s+the\s+company`)
	shRowRe    = regexp.MustCompile(`^\s*(\d{1,2})\.?\s+(.+?)\s{2,}([0-9][0-9,]{2,})\s+([0-9]{1,2}(?:\.[0-9]{1,4})?)\s*%?(?:\s+[0-9][0-9,]{2,}\s+[0-9]{1,2}(?:\.[0-9]{1,4})?\s*%?)?\s*$`)
)

// DeepParseResult holds both quarterly financial figures (with YoY deltas) and Top 20 shareholders.
type DeepParseResult struct {
	Financial    db.QuarterlyFinancial  `json:"financial"`
	Shareholders []db.ShareholderRecord `json:"shareholders"`
	TextExcerpt  string                 `json:"textExcerpt"`
}

// ClassifyDocType categorizes a CSE filing title into "quarterly", "annual", or "other".
func ClassifyDocType(title string) string {
	low := strings.ToLower(title)
	if strings.Contains(low, "annual report") || strings.Contains(low, "annual financial") {
		return "annual"
	}
	if strings.Contains(low, "interim") || strings.Contains(low, "quarter") || strings.Contains(low, "3 months") ||
		strings.Contains(low, "6 months") || strings.Contains(low, "9 months") || strings.Contains(low, "financial statement") {
		return "quarterly"
	}
	return "other"
}

// DeepParseCSEPDF downloads an official CSE PDF from cdn.cse.lk, extracts up to 24 pages,
// and parses comparative financial statement metrics, YoY growth %, and Top 20 shareholders.
func DeepParseCSEPDF(ctx context.Context, symbol, title, filingDate, uploadedDate, pdfURL string) (*DeepParseResult, error) {
	if !strings.HasPrefix(pdfURL, "https://cdn.cse.lk/") {
		return nil, fmt.Errorf("only official https://cdn.cse.lk/ report URLs are allowed")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pdfURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; CSEMonitor/1.0)")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download pdf: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download pdf http %d", resp.StatusCode)
	}

	pdfBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxPDFBytes))
	if err != nil {
		return nil, fmt.Errorf("read pdf: %w", err)
	}

	text, err := extractTextPages(ctx, pdfBytes, 36)
	if err != nil {
		return nil, err
	}

	res := ParseFilingText(symbol, title, filingDate, uploadedDate, pdfURL, text)
	return res, nil
}

// ParseFilingText extracts structured financials, YoY percentages, and Top 20 shareholders from raw PDF text.
func ParseFilingText(symbol, title, filingDate, uploadedDate, pdfURL, text string) *DeepParseResult {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	mult := detectScaleMultiplier(text)

	revCur, revPrior := extractComparativePair(revLineRe, text)
	gpCur, _ := extractComparativePair(gpLineRe, text)
	pbtCur, pbtPrior := extractComparativePair(pbtLineRe, text)
	npCur, npPrior := extractComparativePair(npLineRe, text)
	epsCur, epsPrior := extractComparativePair(epsLineRe, text)
	if epsCur == nil {
		epsCur, epsPrior = extractComparativePair(epsMultiLineRe, text)
	}
	navCur, _ := extractComparativePair(navLineRe, text)

	if epsCur == nil {
		epsCur = matchMetric(epsRe, text)
	}
	if navCur == nil {
		navCur = matchMetric(navRe, text)
	}

	// Sanity filter EPS, NAV, and Revenue (avoid matching stray footnotes or tiny single-digit numbers).
	if epsCur != nil && math.Abs(*epsCur) > 50000 {
		epsCur = nil
		epsPrior = nil
	}
	if navCur != nil && math.Abs(*navCur) > 250000 {
		navCur = nil
	}
	if revCur != nil && math.Abs(*revCur*mult) < 100_000 {
		revCur = nil
		revPrior = nil
	}

	scale := func(p *float64) *float64 {
		if p == nil {
			return nil
		}
		v := math.Round((*p*mult)*100) / 100
		return &v
	}

	revScaled := scale(revCur)
	gpScaled := scale(gpCur)
	pbtScaled := scale(pbtCur)
	npScaled := scale(npCur)

	var gpMargin, npMargin *float64
	if revScaled != nil && *revScaled > 0 {
		if gpScaled != nil {
			v := math.Round((*gpScaled / *revScaled * 100)*100) / 100
			if v >= -100 && v <= 100 {
				gpMargin = &v
			}
		}
		if npScaled != nil {
			v := math.Round((*npScaled / *revScaled * 100)*100) / 100
			if v >= -250 && v <= 250 {
				npMargin = &v
			}
		}
	}

	var roePtr *float64
	if epsCur != nil && navCur != nil && *navCur > 0 {
		// Annualize quarterly EPS conservatively only if title says 3 months, otherwise direct ratio.
		factor := 1.0
		lowT := strings.ToLower(title)
		if strings.Contains(lowT, "3 months") || strings.Contains(lowT, "first quarter") || strings.Contains(lowT, "q1") {
			factor = 4.0
		} else if strings.Contains(lowT, "6 months") || strings.Contains(lowT, "second quarter") || strings.Contains(lowT, "q2") {
			factor = 2.0
		} else if strings.Contains(lowT, "9 months") || strings.Contains(lowT, "third quarter") || strings.Contains(lowT, "q3") {
			factor = 4.0 / 3.0
		}
		roe := math.Round(((*epsCur*factor)/(*navCur)*100)*100) / 100
		if roe >= -200 && roe <= 200 {
			roePtr = &roe
		}
	}

	fin := db.QuarterlyFinancial{
		Symbol:         sym,
		PDFURL:         pdfURL,
		DocType:        ClassifyDocType(title),
		Title:          strings.TrimSpace(title),
		FilingDate:     filingDate,
		UploadedDate:   uploadedDate,
		RevenueLKR:     revScaled,
		GrossProfitLKR: gpScaled,
		PBTLKR:         pbtScaled,
		NetProfitLKR:   npScaled,
		GPMarginPct:    gpMargin,
		NPMarginPct:    npMargin,
		EPS:            epsCur,
		NAV:            navCur,
		ROEPct:         roePtr,
		RevYoYPct:      calcYoY(revCur, revPrior),
		PBTYoYPct:      calcYoY(pbtCur, pbtPrior),
		NPYoYPct:       calcYoY(npCur, npPrior),
		EPSYoYPct:      calcYoY(epsCur, epsPrior),
		SummaryText:    buildDeterministicSummary(sym, title, epsCur, navCur, text),
		ParsedAt:       time.Now().UTC(),
	}

	shareholders := extractTopShareholders(sym, filingDate, pdfURL, text)

	excerpt := compactWhitespace(text)
	if len(excerpt) > 1600 {
		excerpt = excerpt[:1600] + "…"
	}

	return &DeepParseResult{
		Financial:    fin,
		Shareholders: shareholders,
		TextExcerpt:  excerpt,
	}
}

func extractTextPages(ctx context.Context, pdfBytes []byte, maxPage int) (string, error) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		return "", fmt.Errorf("pdftotext not found on PATH (install poppler)")
	}
	cmd := exec.CommandContext(ctx, "pdftotext", "-f", "1", "-l", strconv.Itoa(maxPage), "-layout", "-", "-")
	cmd.Stdin = bytes.NewReader(pdfBytes)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("pdftotext failed: %v (%s)", err, strings.TrimSpace(errBuf.String()))
	}
	return out.String(), nil
}

func detectScaleMultiplier(text string) float64 {
	// Inspect first 24000 chars so group commentary pages don't push the income statement scale header out of view.
	head := text
	if len(head) > 24000 {
		head = head[:24000]
	}
	if scaleThousandRe.MatchString(head) {
		return 1000.0
	}
	if scaleMillionRe.MatchString(head) {
		return 1_000_000.0
	}
	return 1.0
}

func extractComparativePair(re *regexp.Regexp, text string) (*float64, *float64) {
	matches := re.FindAllStringSubmatch(text, 6)
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		tail := m[1]
		tokens := numTokenRe.FindAllString(tail, 6)
		var vals []float64
		for _, tok := range tokens {
			if v, ok := parseAccountingNumber(tok); ok {
				vals = append(vals, v)
			}
		}
		if len(vals) >= 2 {
			c, p := vals[0], vals[1]
			return &c, &p
		}
		if len(vals) == 1 {
			c := vals[0]
			return &c, nil
		}
	}
	return nil, nil
}

func parseAccountingNumber(tok string) (float64, bool) {
	raw := strings.ReplaceAll(strings.TrimSpace(tok), ",", "")
	neg := false
	if strings.HasPrefix(raw, "(") && strings.HasSuffix(raw, ")") {
		neg = true
		raw = strings.TrimSuffix(strings.TrimPrefix(raw, "("), ")")
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, false
	}
	if neg {
		v = -v
	}
	return v, true
}

func calcYoY(cur, prior *float64) *float64 {
	if cur == nil || prior == nil || math.Abs(*prior) < 1e-6 {
		return nil
	}
	pct := ((*cur - *prior) / math.Abs(*prior)) * 100
	if pct > 999 || pct < -999 {
		return nil
	}
	rounded := math.Round(pct*10) / 10
	return &rounded
}

func extractTopShareholders(symbol, asOfLabel, pdfURL, text string) []db.ShareholderRecord {
	loc := shHeaderRe.FindStringIndex(text)
	if loc == nil {
		return nil
	}
	section := text[loc[0]:]
	if len(section) > 8000 {
		section = section[:8000]
	}

	lines := strings.Split(section, "\n")
	var out []db.ShareholderRecord
	seenRank := make(map[int]bool)

	for _, line := range lines {
		m := shRowRe.FindStringSubmatch(line)
		if len(m) < 5 {
			continue
		}
		rank, err := strconv.Atoi(m[1])
		if err != nil || rank < 1 || rank > 25 || seenRank[rank] {
			continue
		}
		name := compactWhitespace(m[2])
		if len(name) < 3 || strings.HasPrefix(strings.ToLower(name), "total") {
			continue
		}
		sharesRaw := strings.ReplaceAll(m[3], ",", "")
		shares, err := strconv.ParseInt(sharesRaw, 10, 64)
		if err != nil || shares <= 0 {
			continue
		}
		pct, err := strconv.ParseFloat(m[4], 64)
		if err != nil || pct <= 0 || pct > 100 {
			continue
		}

		seenRank[rank] = true
		out = append(out, db.ShareholderRecord{
			Symbol:          symbol,
			AsOfLabel:       asOfLabel,
			Rank:            rank,
			ShareholderName: name,
			Shares:          shares,
			PctHolding:      math.Round(pct*100) / 100,
			SourcePDFURL:    pdfURL,
			UpdatedAt:       time.Now().UTC(),
		})
		if len(out) >= 20 {
			break
		}
	}
	return out
}
