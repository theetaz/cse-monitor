package foreign

import "time"

// Quality flags on a stored holding.
const (
	QualityOK            = "ok"
	QualityNegative      = "negative"       // CSE printed a negative balance; % is withheld
	QualityExceedsListed = "exceeds_listed" // foreign shares above listed shares; % is withheld
	QualityNoListed      = "no_listed"      // no listed-shares figure in section 05
	QualityAboveCDS      = "above_cds"      // foreign shares above Quantity in CDS (valid: e.g. CTC's parent)
)

// UsableQuality reports whether a holding can feed % and flow figures.
func UsableQuality(q string) bool { return q == QualityOK || q == QualityAboveCDS }

// Holding is one stored foreign-holding observation.
type Holding struct {
	Symbol         string  `json:"symbol"`
	TradeDate      string  `json:"tradeDate"` // report date, YYYY-MM-DD
	ForeignShares  int64   `json:"foreignShares"`
	CDSQuantity    int64   `json:"cdsQuantity"`
	ListedShares   int64   `json:"listedShares"` // 0 when unknown
	Close          float64 `json:"close"`
	LastTradedDate string  `json:"lastTradedDate"`
	Turnover       float64 `json:"turnover"`
	Quality        string  `json:"quality"`
	ReportName     string  `json:"reportName"`
	ShareType      string  `json:"shareType"`
	MatchMethod    string  `json:"matchMethod"`
	ReportPath     string  `json:"reportPath"`
}

// Pct is foreign shares over listed shares, or nil when the row's quality
// does not allow it.
func (h Holding) Pct() *float64 {
	if !UsableQuality(h.Quality) || h.ListedShares <= 0 {
		return nil
	}
	v := float64(h.ForeignShares) / float64(h.ListedShares) * 100
	return &v
}

// QualityOf flags a row. Listed shares (section 05) are the denominator,
// never Quantity in CDS.
func QualityOf(foreignShares, listed, cds int64) string {
	switch {
	case foreignShares < 0:
		return QualityNegative
	case listed <= 0:
		return QualityNoListed
	case foreignShares > listed:
		return QualityExceedsListed
	case cds > 0 && foreignShares > cds:
		return QualityAboveCDS
	}
	return QualityOK
}

// HoldingsFromMatches turns matched rows into holdings for one report.
func HoldingsFromMatches(matches []Match, reportDate, reportPath string) []Holding {
	var out []Holding
	for _, m := range matches {
		if m.Symbol == "" {
			continue
		}
		out = append(out, Holding{Symbol: m.Symbol, TradeDate: reportDate, ForeignShares: m.ForeignShares,
			CDSQuantity: m.CDSQuantity, ListedShares: m.ListedShares, Close: m.Close, LastTradedDate: m.LastTradedDate,
			Turnover: m.Turnover, Quality: QualityOf(m.ForeignShares, m.ListedShares, m.CDSQuantity),
			ReportName: m.Name, ShareType: m.Type, MatchMethod: m.Method, ReportPath: reportPath})
	}
	return out
}

// ReportRecord is the stored collection status of one daily report.
type ReportRecord struct {
	SourcePath  string     `json:"sourcePath"`
	ReportID    int64      `json:"reportId"`
	ReportDate  string     `json:"reportDate"`
	URL         string     `json:"url"`
	FileText    string     `json:"fileText"`
	UploadedAt  *time.Time `json:"uploadedAt,omitempty"`
	FetchedAt   time.Time  `json:"fetchedAt"`
	Status      string     `json:"status"` // ok | failed
	Bytes       int64      `json:"bytes"`
	RowsParsed  int        `json:"rowsParsed"`
	RowsMatched int        `json:"rowsMatched"`
	RowsSkipped int        `json:"rowsSkipped"`
	Unmatched   []string   `json:"unmatched"`
	Error       string     `json:"error,omitempty"`
	Attempts    int        `json:"attempts"`
}

// Report statuses.
const (
	ReportOK     = "ok"
	ReportFailed = "failed"
)
