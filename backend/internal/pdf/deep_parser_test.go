package pdf

import (
	"math"
	"testing"
)

func TestParseFilingTextFinancialsAndShareholders(t *testing.T) {
	sample := `
JOHN KEELLS PLC
INTERIM FINANCIAL STATEMENTS FOR THE QUARTER ENDED 30TH SEPTEMBER 2026
(Rs. '000)

                                                  2026           2025
Revenue                                        504,180        615,290
Gross Profit                                   210,500        280,100
Profit before income tax                        78,400        185,200
Profit for the period                           50,420        133,350
Basic Earnings per Share (Rs.)                    0.40           1.25
Net Assets per Share (Rs.)                       64.20          61.10

20 LARGEST SHAREHOLDERS OF THE COMPANY
No.  Name                                         No. of Shares      %
 1   John Keells Holdings PLC                        52,834,784     86.90%
 2   Employees Provident Fund                         2,140,000      3.52%      1,950,000      3.21
 3   Bank of Ceylon No. 1 Account                     1,050,500      1.73       1,050,500      1.73
`
	res := ParseFilingText("JKL.N0000", "Interim Financial Statements for the Quarter ended 30th Sep 2026", "2026-09-30", "2026-11-02", "https://cdn.cse.lk/test.pdf", sample)
	if res == nil {
		t.Fatal("expected non-nil DeepParseResult")
	}
	if res.Financial.DocType != "quarterly" {
		t.Fatalf("expected quarterly docType, got %s", res.Financial.DocType)
	}
	if res.Financial.RevenueLKR == nil || math.Abs(*res.Financial.RevenueLKR-504_180_000) > 1 {
		t.Fatalf("unexpected revenue: %v", res.Financial.RevenueLKR)
	}
	if res.Financial.EPS == nil || math.Abs(*res.Financial.EPS-0.40) > 0.001 {
		t.Fatalf("unexpected EPS: %v", res.Financial.EPS)
	}
	if res.Financial.NAV == nil || math.Abs(*res.Financial.NAV-64.20) > 0.001 {
		t.Fatalf("unexpected NAV: %v", res.Financial.NAV)
	}
	if res.Financial.EPSYoYPct == nil || math.Abs(*res.Financial.EPSYoYPct-(-68.0)) > 0.5 {
		t.Fatalf("expected EPS YoY around -68%%, got %v", res.Financial.EPSYoYPct)
	}
	if len(res.Shareholders) != 3 {
		t.Fatalf("expected 3 parsed shareholders, got %d", len(res.Shareholders))
	}
	if res.Shareholders[0].ShareholderName != "John Keells Holdings PLC" || res.Shareholders[0].PctHolding != 86.9 {
		t.Fatalf("unexpected top shareholder: %+v", res.Shareholders[0])
	}
}

func TestParseMultiLineSLFRSEPS(t *testing.T) {
	sample := `
JOHN KEELLS HOLDINGS PLC
(Rs. ’000)
                                        2026/27     2025/26
Revenue                             142,090,000 144,760,000
Earnings per share
Basic                                      0.29        0.09
Diluted                                    0.29        0.09
`
	res := ParseFilingText("JKH.N0000", "Interim Q2", "2026-09-30", "2026-11-03", "https://cdn.cse.lk/jkh.pdf", sample)
	if res.Financial.EPS == nil || math.Abs(*res.Financial.EPS-0.29) > 0.001 {
		t.Fatalf("expected multi-line Basic EPS 0.29, got %v", res.Financial.EPS)
	}
	if res.Financial.RevenueLKR == nil || *res.Financial.RevenueLKR < 1e11 {
		t.Fatalf("expected scaled Revenue >= 100B, got %v", res.Financial.RevenueLKR)
	}
}
