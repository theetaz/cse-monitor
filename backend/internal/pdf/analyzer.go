package pdf

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/prabhavalabs/cse-monitor/backend/internal/db"
	"github.com/prabhavalabs/cse-monitor/backend/internal/llm"
)

const maxPDFBytes = 25 << 20 // 25 MiB cap

var (
	epsRe = regexp.MustCompile(`(?i)(?:basic\s+)?earnings\s+per\s+share(?:\s*\([^)\n]{1,12}\))?[^0-9\-\(\n]{0,35}(\(?-?[0-9]+(?:\.[0-9]+)?\)?)`)
	navRe = regexp.MustCompile(`(?i)net\s+assets?(?:\s+value)?\s+per\s+share(?:\s*\([^)\n]{1,12}\))?[^0-9\-\(\n]{0,35}(\(?-?[0-9]+(?:,[0-9]{3})*(?:\.[0-9]+)?\)?)`)
)

// AnalysisResult returns extracted financial metrics and a plain-English report summary.
type AnalysisResult struct {
	Record      db.FundamentalRecord `json:"record"`
	PagesRead   int                  `json:"pagesRead"`
	UsedLLM     bool                 `json:"usedLlm"`
	TextExcerpt string               `json:"textExcerpt"`
}

// AnalyzeCSEPDF downloads an official CSE filing from cdn.cse.lk, extracts text via pdftotext,
// parses key SLFRS interim ratios (EPS, NAV), and optionally generates a plain-English LLM teardown.
func AnalyzeCSEPDF(ctx context.Context, symbol, title, pdfURL string, llmCfg llm.Config) (*AnalysisResult, error) {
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

	text, err := extractTextWithPoppler(ctx, pdfBytes)
	if err != nil {
		return nil, err
	}

	eps := matchMetric(epsRe, text)
	nav := matchMetric(navRe, text)

	excerpt := compactWhitespace(text)
	if len(excerpt) > 1400 {
		excerpt = excerpt[:1400] + "…"
	}

	periodLabel := strings.TrimSpace(title)
	if periodLabel == "" {
		periodLabel = "CSE Filing " + time.Now().Format("2006-01-02")
	}

	summary := buildDeterministicSummary(symbol, periodLabel, eps, nav, text)
	usedLLM := false

	resolvedCfg := llm.ResolveConfig(llmCfg)
	if resolvedCfg.Enabled() && len(text) > 100 {
		snippet := text
		if len(snippet) > 12000 {
			snippet = snippet[:12000]
		}
		reply, err := llm.Complete(ctx, resolvedCfg, []llm.Message{
			{
				Role: "system",
				Content: "You are a Sri Lanka Colombo Stock Exchange (CSE) financial analyst explaining quarterly/annual filings in clear, plain English for a non-finance investor. Never invent figures; cite only numbers present in the filing excerpt. Highlight: (1) Revenue & profit direction, (2) EPS & Net Asset Value per share, (3) Key risks or catalysts, (4) Clear note that this is informational, not financial advice.",
			},
			{
				Role:    "user",
				Content: fmt.Sprintf("Summarize this CSE filing for %s (%s):\n\n%s", symbol, periodLabel, snippet),
			},
		})
		if err == nil && reply != "" {
			summary = reply
			usedLLM = true
		}
	}

	rec := db.FundamentalRecord{
		Symbol:       strings.ToUpper(symbol),
		PeriodLabel:  periodLabel,
		EPSTTM:       eps,
		NAVPerShare:  nav,
		Summary:      summary,
		SourcePDFURL: pdfURL,
		UpdatedAt:    time.Now().UTC(),
	}

	return &AnalysisResult{
		Record:      rec,
		PagesRead:   10,
		UsedLLM:     usedLLM,
		TextExcerpt: excerpt,
	}, nil
}

func extractTextWithPoppler(ctx context.Context, pdfBytes []byte) (string, error) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		return "", fmt.Errorf("pdftotext not found on PATH (install poppler)")
	}
	cmd := exec.CommandContext(ctx, "pdftotext", "-f", "1", "-l", "10", "-layout", "-", "-")
	cmd.Stdin = bytes.NewReader(pdfBytes)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("pdftotext failed: %v (%s)", err, strings.TrimSpace(errBuf.String()))
	}
	return out.String(), nil
}

func matchMetric(re *regexp.Regexp, text string) *float64 {
	m := re.FindStringSubmatch(text)
	if len(m) < 2 {
		return nil
	}
	raw := strings.ReplaceAll(strings.TrimSpace(m[1]), ",", "")
	neg := false
	if strings.HasPrefix(raw, "(") && strings.HasSuffix(raw, ")") {
		neg = true
		raw = strings.TrimSuffix(strings.TrimPrefix(raw, "("), ")")
	}
	val, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return nil
	}
	if neg {
		val = -val
	}
	return &val
}

func buildDeterministicSummary(symbol, period string, eps, nav *float64, text string) string {
	var parts []string
	parts = append(parts, fmt.Sprintf("Parsed official CSE filing for %s (%s).", symbol, period))
	if eps != nil {
		parts = append(parts, fmt.Sprintf("Detected Earnings Per Share (EPS): LKR %.2f.", *eps))
	}
	if nav != nil {
		parts = append(parts, fmt.Sprintf("Detected Net Asset Value (NAV) per share: LKR %.2f.", *nav))
	}
	if eps == nil && nav == nil {
		parts = append(parts, fmt.Sprintf("Extracted %d characters of filing text. Add a BYOK LLM key in the AI Desk to generate a full narrative earnings breakdown.", len(text)))
	} else {
		parts = append(parts, "Add a BYOK LLM key in the AI Desk settings (or .env) for a deeper narrative breakdown of revenue drivers, debt, and management outlook.")
	}
	return strings.Join(parts, " ")
}

func compactWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
