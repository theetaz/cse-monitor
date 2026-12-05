package portfolio

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Broker file formats. The column names follow the exports CSE investors
// download: ATrad (used by most CSE brokers) order blotter and portfolio
// views, the JBS holdings CSV, and the CSE / CDS trade history. The layouts
// are matched by header names, not fixed positions, because brokers add and
// reorder columns; the fixed-position ATrad portfolio fallback is used only
// when that format is chosen explicitly and no header is found.
const (
	FormatAuto             = "auto"
	FormatATradBlotter     = "atrad_blotter"
	FormatATradPortfolio   = "atrad_portfolio"
	FormatJBS              = "jbs"
	FormatCSETrades        = "cse_trades"
	FormatTemplateTrades   = "template_trades"
	FormatTemplateHoldings = "template_holdings"
)

// Import kinds.
const (
	KindTrades   = "trades"
	KindHoldings = "holdings"
)

// ImportedTrade is one trade read from a broker file.
type ImportedTrade struct {
	Line          int     `json:"line"`
	Date          string  `json:"date"`
	Symbol        string  `json:"symbol"`
	Side          string  `json:"side"`
	Shares        float64 `json:"shares"`
	Price         float64 `json:"price"`
	Fees          float64 `json:"fees"`
	FeesEstimated bool    `json:"feesEstimated,omitempty"`
	Ref           string  `json:"ref"` // stable identity used for de-duplication
	Note          string  `json:"note,omitempty"`
}

// ImportedHolding is one position read from a holdings snapshot.
type ImportedHolding struct {
	Line      int     `json:"line"`
	Symbol    string  `json:"symbol"`
	Shares    float64 `json:"shares"`
	TotalCost float64 `json:"totalCost"`
	AvgCost   float64 `json:"avgCost"`
}

// SkippedRow is a row that was not imported, with the reason.
type SkippedRow struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

// ParsedFile is the result of reading a broker file.
type ParsedFile struct {
	Format    string            `json:"format"`
	Kind      string            `json:"kind"`
	Trades    []ImportedTrade   `json:"trades"`
	Holdings  []ImportedHolding `json:"holdings"`
	Skipped   []SkippedRow      `json:"skipped"`
	Warnings  []string          `json:"warnings"`
	DateOrder string            `json:"dateOrder,omitempty"` // "dmy" | "mdy" for numeric dates
}

// FormatLabels names the supported formats for the UI.
var FormatLabels = map[string]string{
	FormatATradBlotter:     "ATrad order blotter (daily fills)",
	FormatATradPortfolio:   "ATrad portfolio export (holdings)",
	FormatJBS:              "JBS holdings CSV",
	FormatCSETrades:        "CSE trade history",
	FormatTemplateTrades:   "CSE Monitor trades template",
	FormatTemplateHoldings: "CSE Monitor holdings template",
}

// TemplateTradesCSV and TemplateHoldingsCSV are the downloadable templates.
const TemplateTradesCSV = "Date,Symbol,Side,Quantity,Price,Fees,Note\n" +
	"2025-01-15,JKH.N0000,BUY,1000,19.80,221.76,First lot\n" +
	"2025-03-10,COMB.N0000,BUY,500,118.50,,Fees left blank are estimated at 1.12%\n" +
	"2025-06-02,JKH.N0000,SELL,400,21.40,95.87,\n"

const TemplateHoldingsCSV = "Symbol,Quantity,Total Cost\n" +
	"JKH.N0000,600,12010.00\n" +
	"COMB.N0000,500,59913.60\n"

// ---- table reading ----

// ReadTable returns the rows of a CSV, TSV, semicolon-separated or XLSX file.
func ReadTable(data []byte) ([][]string, error) {
	if IsXLSX(data) {
		return ReadXLSXRows(data)
	}
	text := strings.TrimPrefix(string(data), "\uFEFF")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("the file is empty")
	}
	delim := detectDelimiter(text)
	r := csv.NewReader(strings.NewReader(text))
	r.Comma = delim
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	r.TrimLeadingSpace = true
	rows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("read delimited text: %w", err)
	}
	return rows, nil
}

func detectDelimiter(text string) rune {
	lines := strings.SplitN(text, "\n", 12)
	best, bestN := ',', 0
	for _, d := range []rune{',', '\t', ';', '|'} {
		n := 0
		for _, l := range lines {
			n += strings.Count(l, string(d))
		}
		if n > bestN {
			best, bestN = d, n
		}
	}
	return best
}

func norm(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.Join(strings.Fields(s), " ")
	return s
}

// header maps normalised header names to column indexes.
type header []string

func (h header) find(aliases ...string) int {
	for _, a := range aliases {
		for i, c := range h {
			if c == a {
				return i
			}
		}
	}
	for _, a := range aliases {
		for i, c := range h {
			if c != "" && strings.Contains(c, a) {
				return i
			}
		}
	}
	return -1
}

func (h header) has(aliases ...string) bool { return h.find(aliases...) >= 0 }

// exact reports whether a column is named exactly one of aliases.
func (h header) exact(aliases ...string) bool {
	for _, c := range h {
		for _, a := range aliases {
			if c == a {
				return true
			}
		}
	}
	return false
}

func cell(row []string, i int) string {
	if i < 0 || i >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[i])
}

var numCleaner = strings.NewReplacer(",", "", "LKR", "", "lkr", "", "Rs.", "", "Rs", "", " ", "", "\u00a0", "")

// ParseNumber reads amounts such as "1,234.50", "LKR 12.5" or "(300)".
func ParseNumber(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" || s == "-" {
		return 0, false
	}
	neg := strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")")
	s = strings.Trim(s, "()")
	v, err := strconv.ParseFloat(numCleaner.Replace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	if neg {
		v = -v
	}
	return v, true
}

var symbolRe = regexp.MustCompile(`^[A-Z0-9&]{1,12}$`)
var classRe = regexp.MustCompile(`^[A-Z][0-9]{4}$`)

// NormalizeSymbol turns "jkh", "JKH.N" or "JKH.N0000" into "JKH.N0000".
// It returns "" for text that cannot be a CSE symbol.
func NormalizeSymbol(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.TrimPrefix(s, "CSE:")
	s = strings.ReplaceAll(s, " ", "")
	root, class := s, "N0000"
	if i := strings.IndexByte(s, '.'); i >= 0 {
		root, class = s[:i], s[i+1:]
		if len(class) == 1 {
			class += "0000"
		}
		if !classRe.MatchString(class) {
			return ""
		}
	}
	if !symbolRe.MatchString(root) {
		return ""
	}
	return root + "." + class
}

// NormalizeSide maps broker side words to BUY or SELL ("" when unknown).
func NormalizeSide(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	switch {
	case s == "B" || s == "BUY" || s == "BOUGHT" || s == "PURCHASE" || strings.HasPrefix(s, "BUY") || strings.Contains(s, "PURCHASE"):
		return SideBuy
	case s == "S" || s == "SELL" || s == "SOLD" || s == "SALE" || strings.HasPrefix(s, "SELL") || strings.Contains(s, "SALE"):
		return SideSell
	}
	return ""
}

func isFooter(sym string) bool {
	l := strings.ToLower(strings.TrimSpace(sym))
	return l == "total" || l == "grand total" || l == "subtotal" || l == "sub total" ||
		strings.HasPrefix(l, "this is a computer") || strings.HasPrefix(l, "total ")
}

// ---- dates ----

var numericDate = regexp.MustCompile(`^(\d{1,4})[/\-.](\d{1,2})[/\-.](\d{1,4})$`)

// stripTime removes a trailing time of day from a date-time cell.
func stripTime(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 10 && (s[10] == 'T' || s[10] == ' ') && s[4] == '-' {
		return s[:10]
	}
	if i := strings.IndexByte(s, ':'); i > 0 {
		if j := strings.LastIndexByte(s[:i], ' '); j > 0 {
			return strings.TrimSpace(s[:j])
		}
	}
	return s
}

// InferDateOrder decides whether numeric dates in a column are day-first or
// month-first. A first part above 12 proves day-first, a second part above
// 12 proves month-first; when nothing decides it, day-first (the Sri Lankan
// convention) is used and ambiguous is true.
func InferDateOrder(values []string) (order string, ambiguous bool) {
	dmy, mdy := false, false
	for _, v := range values {
		m := numericDate.FindStringSubmatch(stripTime(v))
		if m == nil || len(m[1]) == 4 {
			continue
		}
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		if a > 12 {
			dmy = true
		}
		if b > 12 {
			mdy = true
		}
	}
	switch {
	case dmy && !mdy:
		return "dmy", false
	case mdy && !dmy:
		return "mdy", false
	}
	return "dmy", !dmy && !mdy && hasNumericDates(values)
}

func hasNumericDates(values []string) bool {
	for _, v := range values {
		if m := numericDate.FindStringSubmatch(stripTime(v)); m != nil && len(m[1]) != 4 {
			return true
		}
	}
	return false
}

var textLayouts = []string{"2 Jan 2006", "02 Jan 2006", "2-Jan-2006", "02-Jan-2006", "2-Jan-06", "02-Jan-06",
	"Jan 2, 2006", "Jan 2 2006", "January 2, 2006", "2 January 2006", "02 January 2006", "2006-Jan-02"}

// ParseDate parses a broker date cell to ISO. order is "dmy" or "mdy" for
// numeric dates. Excel serial numbers are accepted. Dates before 1990 or
// after maxDate are rejected rather than guessed.
func ParseDate(raw, order, maxDate string) (string, bool) {
	s := stripTime(raw)
	if s == "" {
		return "", false
	}
	var t time.Time
	ok := false
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		if n > 20000 && n < 80000 { // Excel serial date (1954-2119)
			t = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(n))
			ok = true
		}
	} else if m := numericDate.FindStringSubmatch(s); m != nil {
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		c, _ := strconv.Atoi(m[3])
		var y, mo, d int
		switch {
		case len(m[1]) == 4:
			y, mo, d = a, b, c
		case order == "mdy":
			mo, d, y = a, b, c
		default:
			d, mo, y = a, b, c
		}
		if y < 100 {
			y += 2000
		}
		if mo >= 1 && mo <= 12 && d >= 1 && d <= 31 {
			t = time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.UTC)
			ok = t.Day() == d // rejects 31/02
		}
	} else {
		for _, l := range textLayouts {
			if p, err := time.Parse(l, s); err == nil {
				t, ok = p, true
				break
			}
		}
	}
	if !ok || t.Year() < 1990 {
		return "", false
	}
	iso := t.Format("2006-01-02")
	if maxDate != "" && iso > maxDate {
		return "", false
	}
	return iso, true
}

func fingerprint(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:12])
}

// ---- format detection ----

func headerRow(rows [][]string, test func(h header) bool) (int, header) {
	for i := 0; i < len(rows) && i < 25; i++ {
		h := make(header, len(rows[i]))
		for j, c := range rows[i] {
			h[j] = norm(c)
		}
		if test(h) {
			return i, h
		}
	}
	return -1, nil
}

var (
	isBlotter = func(h header) bool {
		return h.has("security id") && h.has("filled qty", "filled quantity")
	}
	isCSE = func(h header) bool {
		return h.has("description") && h.has("number of shares", "no of shares", "shares", "quantity") &&
			h.has("price") && h.has("date") && h.has("security", "symbol")
	}
	isJBS = func(h header) bool {
		return h.exact("balance") && h.exact("totalcost", "total cost", "total_cost") && h.has("security", "symbol")
	}
	isTrades = func(h header) bool {
		return h.has("symbol", "security", "ticker", "stock") && h.has("side", "action", "buy/sell", "type", "transaction type") &&
			h.has("quantity", "qty", "shares", "units") && h.has("price", "avg price", "average price", "rate")
	}
	isHoldings = func(h header) bool {
		return h.has("symbol", "security", "ticker", "stock") && h.has("quantity", "qty", "shares", "units", "holding", "balance") &&
			h.has("total cost", "totalcost", "cost", "avg price", "average price", "avg cost", "average cost")
	}
)

// ParseBrokerFile reads a broker export. format may be FormatAuto. today
// (ISO) bounds trade dates.
func ParseBrokerFile(data []byte, format, today string) (ParsedFile, error) {
	rows, err := ReadTable(data)
	if err != nil {
		return ParsedFile{}, err
	}
	if format == "" {
		format = FormatAuto
	}
	maxDate := today
	if t, err := time.Parse("2006-01-02", today); err == nil {
		maxDate = t.AddDate(0, 0, 1).Format("2006-01-02")
	}
	type det struct {
		format string
		test   func(header) bool
	}
	order := []det{{FormatATradBlotter, isBlotter}, {FormatCSETrades, isCSE}, {FormatJBS, isJBS},
		{FormatTemplateTrades, isTrades}, {FormatATradPortfolio, isHoldings}}
	if format != FormatAuto {
		var keep []det
		for _, d := range order {
			if d.format == format || (format == FormatTemplateHoldings && d.format == FormatATradPortfolio) {
				keep = append(keep, d)
			}
		}
		order = keep
	}
	for _, d := range order {
		i, h := headerRow(rows, d.test)
		if i < 0 {
			continue
		}
		var pf ParsedFile
		switch d.format {
		case FormatATradBlotter:
			pf = parseBlotter(rows, i, h, maxDate)
		case FormatCSETrades:
			pf = parseCSETrades(rows, i, h, maxDate)
		case FormatJBS:
			pf = parseJBS(rows, i, h, maxDate)
		case FormatTemplateTrades:
			pf = parseGenericTrades(rows, i, h, maxDate)
		default:
			pf = parseHoldings(rows, i, h)
			if format == FormatTemplateHoldings {
				pf.Format = FormatTemplateHoldings
			}
		}
		return finish(pf), nil
	}
	if format == FormatATradPortfolio {
		return finish(parseATradPortfolioFixed(rows)), nil
	}
	if format == FormatAuto {
		return ParsedFile{}, errors.New("could not recognise the file: expected an ATrad blotter (Security ID, Side, Filled Qty), " +
			"a CSE trade history (Date, Security, Description, Number of shares, Price), a JBS CSV (Security, Balance, TotalCost), " +
			"or the template (Date, Symbol, Side, Quantity, Price / Symbol, Quantity, Total Cost)")
	}
	return ParsedFile{}, fmt.Errorf("the required columns of %s were not found", FormatLabels[format])
}

func finish(pf ParsedFile) ParsedFile {
	if pf.Trades == nil {
		pf.Trades = []ImportedTrade{}
	}
	if pf.Holdings == nil {
		pf.Holdings = []ImportedHolding{}
	}
	if pf.Skipped == nil {
		pf.Skipped = []SkippedRow{}
	}
	if pf.Warnings == nil {
		pf.Warnings = []string{}
	}
	return pf
}

func (pf *ParsedFile) skip(line int, reason string) {
	pf.Skipped = append(pf.Skipped, SkippedRow{Line: line, Reason: reason})
}

// dateOrderFor infers the numeric date order of the given columns.
func (pf *ParsedFile) dateOrderFor(rows [][]string, start int, cols ...int) string {
	var vals []string
	for _, r := range rows[start:] {
		for _, c := range cols {
			if v := cell(r, c); v != "" {
				vals = append(vals, v)
			}
		}
	}
	order, ambiguous := InferDateOrder(vals)
	pf.DateOrder = order
	if ambiguous {
		pf.Warnings = append(pf.Warnings, "every numeric date in the file is ambiguous (day and month both 12 or less); read as day/month/year")
	}
	return order
}

func estimateFees(shares, price float64) float64 { return Round2(shares * price * FeeRate) }

func blankRow(r []string) bool {
	for _, c := range r {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// parseBlotter reads the ATrad order blotter. Each order can appear more
// than once (status updates carry the cumulative filled quantity), so rows
// are merged: by execution id when present (one row per fill), otherwise by
// client order id keeping the row with the largest filled quantity.
func parseBlotter(rows [][]string, hi int, h header, maxDate string) ParsedFile {
	pf := ParsedFile{Format: FormatATradBlotter, Kind: KindTrades}
	c := struct{ sym, side, qty, price, status, changed, date, exec, order, fees int }{
		sym:     h.find("security id", "security", "symbol"),
		side:    h.find("side", "action"),
		qty:     h.find("filled qty", "filled quantity"),
		price:   h.find("gross average price", "average price", "avg price", "avg. price", "price"),
		status:  h.find("order status", "status"),
		changed: h.find("last change time", "last changed time", "last change date & time", "last changed date & time"),
		date:    h.find("original order date & time", "order date", "execution date", "trade date", "date"),
		exec:    h.find("execution id", "exec id", "trade id"),
		order:   h.find("client order id", "order id", "order no", "order number"),
		fees:    h.find("commission", "brokerage", "fees", "fee"),
	}
	order := pf.dateOrderFor(rows, hi+1, c.changed, c.date)
	byOrder := map[string]int{} // order id -> index in pf.Trades
	seenExec := map[string]bool{}
	occ := map[string]int{}
	for i := hi + 1; i < len(rows); i++ {
		r, line := rows[i], i+1
		if blankRow(r) {
			continue
		}
		rawSym := cell(r, c.sym)
		if rawSym == "" || isFooter(rawSym) {
			continue
		}
		sym := NormalizeSymbol(rawSym)
		if sym == "" {
			pf.skip(line, "unrecognised security "+rawSym)
			continue
		}
		qty, _ := ParseNumber(cell(r, c.qty))
		if qty <= 0 {
			pf.skip(line, "no filled quantity (order not executed)")
			continue
		}
		side := NormalizeSide(cell(r, c.side))
		if side == "" {
			pf.skip(line, "unknown side "+cell(r, c.side))
			continue
		}
		price, ok := ParseNumber(cell(r, c.price))
		if !ok || price <= 0 {
			pf.skip(line, "missing average price")
			continue
		}
		date, dok := "", false
		for _, col := range []int{c.changed, c.date} {
			if v := cell(r, col); v != "" {
				if date, dok = ParseDate(v, order, maxDate); dok {
					break
				}
			}
		}
		if !dok {
			pf.skip(line, "unreadable or missing date")
			continue
		}
		t := ImportedTrade{Line: line, Date: date, Symbol: sym, Side: side, Shares: qty, Price: price, Note: "ATrad blotter"}
		if f, ok := ParseNumber(cell(r, c.fees)); ok && f >= 0 && c.fees >= 0 {
			t.Fees = Round2(f)
		} else {
			t.Fees, t.FeesEstimated = estimateFees(qty, price), true
		}
		if ex := cell(r, c.exec); ex != "" {
			if seenExec[ex] {
				pf.skip(line, "repeat of execution "+ex)
				continue
			}
			seenExec[ex] = true
			t.Ref = "atrad:exec:" + ex
			pf.Trades = append(pf.Trades, t)
			continue
		}
		if oid := cell(r, c.order); oid != "" {
			t.Ref = "atrad:order:" + oid
			if j, ok := byOrder[oid]; ok {
				prev := pf.Trades[j]
				if t.Shares > prev.Shares || (t.Shares == prev.Shares && t.Date >= prev.Date) {
					pf.Trades[j] = t
					pf.skip(prev.Line, "earlier status row of order "+oid+" (merged)")
				} else {
					pf.skip(line, "earlier status row of order "+oid+" (merged)")
				}
				continue
			}
			byOrder[oid] = len(pf.Trades)
			pf.Trades = append(pf.Trades, t)
			continue
		}
		key := fmt.Sprintf("%s|%s|%s|%g|%g", date, sym, side, qty, price)
		occ[key]++
		t.Ref = "atrad:fp:" + fingerprint(key, strconv.Itoa(occ[key]))
		pf.Trades = append(pf.Trades, t)
	}
	return pf
}

// parseCSETrades reads the CSE / CDS trade history export: Date, Security,
// Description (Purchase or Sale), Number of shares, Price. Prices are gross,
// so fees are estimated.
func parseCSETrades(rows [][]string, hi int, h header, maxDate string) ParsedFile {
	pf := ParsedFile{Format: FormatCSETrades, Kind: KindTrades}
	c := struct{ date, sym, desc, qty, price, acct int }{
		date:  h.find("trade date", "transaction date", "date"),
		sym:   h.find("security", "symbol", "ticker"),
		desc:  h.find("description", "transaction type", "action", "side"),
		qty:   h.find("number of shares", "no of shares", "no. of shares", "shares", "quantity", "qty"),
		price: h.find("price", "trade price", "average price", "avg price"),
		acct:  h.find("account number", "account no", "account"),
	}
	order := pf.dateOrderFor(rows, hi+1, c.date)
	occ := map[string]int{}
	for i := hi + 1; i < len(rows); i++ {
		r, line := rows[i], i+1
		if blankRow(r) {
			continue
		}
		rawSym := cell(r, c.sym)
		if rawSym == "" || isFooter(rawSym) {
			continue
		}
		sym := NormalizeSymbol(rawSym)
		if sym == "" {
			pf.skip(line, "unrecognised security "+rawSym)
			continue
		}
		desc := cell(r, c.desc)
		side := NormalizeSide(desc)
		if side == "" {
			pf.skip(line, "unsupported description "+desc+" (only Purchase and Sale are trades)")
			continue
		}
		qty, _ := ParseNumber(cell(r, c.qty))
		price, _ := ParseNumber(cell(r, c.price))
		if qty <= 0 || price <= 0 {
			pf.skip(line, "missing quantity or price")
			continue
		}
		date, ok := ParseDate(cell(r, c.date), order, maxDate)
		if !ok {
			pf.skip(line, "unreadable or missing date")
			continue
		}
		key := fmt.Sprintf("%s|%s|%s|%s|%g|%g", cell(r, c.acct), date, sym, side, qty, price)
		occ[key]++
		pf.Trades = append(pf.Trades, ImportedTrade{Line: line, Date: date, Symbol: sym, Side: side, Shares: qty, Price: price,
			Fees: estimateFees(qty, price), FeesEstimated: true, Ref: "cse:" + fingerprint(key, strconv.Itoa(occ[key])), Note: "CSE trade history"})
	}
	if len(pf.Trades) > 0 {
		pf.Warnings = append(pf.Warnings, "CSE trade history prices exclude fees; fees are estimated at 1.12% of consideration")
	}
	return pf
}

// parseJBS reads the JBS CSV: Security, Balance, TotalCost and optionally
// Side and a date. With Side and a date the rows are trades (price =
// TotalCost / Balance, fees included in the cost); otherwise holdings.
func parseJBS(rows [][]string, hi int, h header, maxDate string) ParsedFile {
	sym := h.find("security", "symbol", "ticker")
	qty := h.find("balance", "quantity", "qty", "shares")
	cost := h.find("totalcost", "total cost", "total_cost")
	side := h.find("side", "action")
	date := h.find("transaction date", "trade date", "execution date", "order date", "date")
	if side < 0 || date < 0 {
		pf := parseHoldingsCols(rows, hi, sym, qty, cost, -1)
		pf.Format = FormatJBS
		return pf
	}
	pf := ParsedFile{Format: FormatJBS, Kind: KindTrades}
	order := pf.dateOrderFor(rows, hi+1, date)
	occ := map[string]int{}
	for i := hi + 1; i < len(rows); i++ {
		r, line := rows[i], i+1
		raw := cell(r, sym)
		if blankRow(r) || raw == "" || isFooter(raw) {
			continue
		}
		s := NormalizeSymbol(raw)
		q, _ := ParseNumber(cell(r, qty))
		tc, _ := ParseNumber(cell(r, cost))
		sd := NormalizeSide(cell(r, side))
		d, ok := ParseDate(cell(r, date), order, maxDate)
		switch {
		case s == "":
			pf.skip(line, "unrecognised security "+raw)
		case q <= 0 || tc <= 0:
			pf.skip(line, "missing balance or total cost")
		case sd == "":
			pf.skip(line, "unknown side")
		case !ok:
			pf.skip(line, "unreadable or missing date")
		default:
			key := fmt.Sprintf("%s|%s|%s|%g|%g", d, s, sd, q, tc)
			occ[key]++
			pf.Trades = append(pf.Trades, ImportedTrade{Line: line, Date: d, Symbol: s, Side: sd, Shares: q, Price: tc / q,
				Ref: "jbs:" + fingerprint(key, strconv.Itoa(occ[key])), Note: "JBS export (total cost includes fees)"})
		}
	}
	return pf
}

// parseGenericTrades reads the trades template and similar files.
func parseGenericTrades(rows [][]string, hi int, h header, maxDate string) ParsedFile {
	pf := ParsedFile{Format: FormatTemplateTrades, Kind: KindTrades}
	c := struct{ date, sym, side, qty, price, fees, note int }{
		date:  h.find("transaction date", "trade date", "date", "txn date", "execution date", "order date"),
		sym:   h.find("symbol", "security", "ticker", "stock"),
		side:  h.find("side", "action", "buy/sell", "transaction type", "type"),
		qty:   h.find("quantity", "qty", "shares", "units"),
		price: h.find("price", "average price", "avg price", "unit price", "rate"),
		fees:  h.find("fees", "fee", "commission", "brokerage"),
		note:  h.find("note", "notes", "remarks"),
	}
	if c.date < 0 {
		pf.Warnings = append(pf.Warnings, "the file has no date column; trades need a date, so no rows were read")
		return pf
	}
	order := pf.dateOrderFor(rows, hi+1, c.date)
	occ := map[string]int{}
	for i := hi + 1; i < len(rows); i++ {
		r, line := rows[i], i+1
		raw := cell(r, c.sym)
		if blankRow(r) || raw == "" || isFooter(raw) {
			continue
		}
		sym := NormalizeSymbol(raw)
		side := NormalizeSide(cell(r, c.side))
		qty, _ := ParseNumber(cell(r, c.qty))
		price, _ := ParseNumber(cell(r, c.price))
		d, ok := ParseDate(cell(r, c.date), order, maxDate)
		switch {
		case sym == "":
			pf.skip(line, "unrecognised symbol "+raw)
			continue
		case side == "":
			pf.skip(line, "unknown side "+cell(r, c.side))
			continue
		case qty <= 0 || price <= 0:
			pf.skip(line, "missing quantity or price")
			continue
		case !ok:
			pf.skip(line, "unreadable or missing date")
			continue
		}
		t := ImportedTrade{Line: line, Date: d, Symbol: sym, Side: side, Shares: qty, Price: price, Note: cell(r, c.note)}
		if f, ok := ParseNumber(cell(r, c.fees)); ok && f >= 0 {
			t.Fees = Round2(f)
		} else {
			t.Fees, t.FeesEstimated = estimateFees(qty, price), true
		}
		key := fmt.Sprintf("%s|%s|%s|%g|%g|%g", d, sym, side, qty, price, t.Fees)
		occ[key]++
		t.Ref = "tpl:" + fingerprint(key, strconv.Itoa(occ[key]))
		pf.Trades = append(pf.Trades, t)
	}
	return pf
}

func parseHoldings(rows [][]string, hi int, h header) ParsedFile {
	pf := parseHoldingsCols(rows, hi,
		h.find("symbol", "security", "ticker", "stock"),
		h.find("quantity", "qty", "shares", "units", "holding", "balance"),
		h.find("total cost", "totalcost", "cost value", "cost"),
		h.find("avg price", "average price", "avg cost", "average cost", "avg. price"))
	pf.Format = FormatATradPortfolio
	return pf
}

// parseHoldingsCols reads a holdings snapshot. Repeated symbols (for example
// the same counter held through two CDS accounts) are merged.
func parseHoldingsCols(rows [][]string, hi, sym, qty, cost, avg int) ParsedFile {
	pf := ParsedFile{Kind: KindHoldings}
	idx := map[string]int{}
	for i := hi + 1; i < len(rows); i++ {
		r, line := rows[i], i+1
		raw := cell(r, sym)
		if blankRow(r) || raw == "" || isFooter(raw) {
			continue
		}
		s := NormalizeSymbol(raw)
		if s == "" {
			pf.skip(line, "unrecognised security "+raw)
			continue
		}
		q, _ := ParseNumber(cell(r, qty))
		if q <= 0 {
			pf.skip(line, "zero or missing quantity")
			continue
		}
		total, _ := ParseNumber(cell(r, cost))
		if total <= 0 {
			if a, ok := ParseNumber(cell(r, avg)); ok && a > 0 {
				total = a * q
			}
		}
		if total <= 0 {
			pf.skip(line, "missing total cost or average price")
			continue
		}
		if j, ok := idx[s]; ok {
			pf.Holdings[j].Shares += q
			pf.Holdings[j].TotalCost += total
			pf.Holdings[j].AvgCost = pf.Holdings[j].TotalCost / pf.Holdings[j].Shares
			pf.Warnings = append(pf.Warnings, fmt.Sprintf("%s appears more than once; the rows were added together", s))
			continue
		}
		idx[s] = len(pf.Holdings)
		pf.Holdings = append(pf.Holdings, ImportedHolding{Line: line, Symbol: s, Shares: q, TotalCost: total, AvgCost: total / q})
	}
	return pf
}

// parseATradPortfolioFixed reads an ATrad portfolio export without a
// recognisable header: two title rows, then Security in column A, quantity
// in column B and total cost in column J.
func parseATradPortfolioFixed(rows [][]string) ParsedFile {
	pf := parseHoldingsCols(rows, 1, 0, 1, 9, -1)
	pf.Format = FormatATradPortfolio
	pf.Warnings = append(pf.Warnings, "no header found; read columns A (security), B (quantity) and J (total cost) as in the ATrad portfolio layout")
	return pf
}

// ---- previews ----

// ExistingTrade is a stored imported trade, keyed by its reference.
type ExistingTrade struct {
	ID     int64
	Date   string
	Shares float64
	Price  float64
}

// TradePreview is an imported trade with what applying it would do.
type TradePreview struct {
	ImportedTrade
	Status     string `json:"status"` // new | duplicate | update
	ExistingID int64  `json:"existingId,omitempty"`
}

// PreviewTrades marks each row new, duplicate (already imported) or update
// (an ATrad order imported earlier with a different filled quantity).
func PreviewTrades(rows []ImportedTrade, existing map[string]ExistingTrade) []TradePreview {
	out := make([]TradePreview, 0, len(rows))
	for _, t := range rows {
		p := TradePreview{ImportedTrade: t, Status: "new"}
		if ex, ok := existing[t.Ref]; ok {
			p.ExistingID = ex.ID
			if ex.Date == t.Date && math.Abs(ex.Shares-t.Shares) < eps && math.Abs(ex.Price-t.Price) < 1e-4 {
				p.Status = "duplicate"
			} else {
				p.Status = "update"
			}
		}
		out = append(out, p)
	}
	return out
}

// SyncLine compares one symbol of a holdings snapshot with the ledger.
type SyncLine struct {
	Symbol        string  `json:"symbol"`
	Action        string  `json:"action"` // add | increase | decrease | remove | unchanged
	CurrentShares float64 `json:"currentShares"`
	FileShares    float64 `json:"fileShares"`
	Delta         float64 `json:"delta"`
	CurrentCost   float64 `json:"currentCost"`
	FileCost      float64 `json:"fileCost"`
	Side          string  `json:"side,omitempty"`
	Price         float64 `json:"price,omitempty"` // adjustment trade price
	Note          string  `json:"note,omitempty"`
}

// SyncDiff compares a holdings snapshot with replayed positions. Applying
// it records one adjustment trade per changed symbol: an increase is bought
// at the price implied by the file's total cost; a decrease or removal is
// sold at the ledger's average cost, so no profit or loss is invented for a
// sale whose price is unknown.
func SyncDiff(current map[string]*Position, file []ImportedHolding) []SyncLine {
	var out []SyncLine
	inFile := map[string]bool{}
	for _, f := range file {
		inFile[f.Symbol] = true
		var curShares, curCost float64
		if p := current[f.Symbol]; p != nil {
			curShares, curCost = p.Shares, p.Cost
		}
		l := SyncLine{Symbol: f.Symbol, CurrentShares: curShares, FileShares: f.Shares, Delta: f.Shares - curShares,
			CurrentCost: Round2(curCost), FileCost: Round2(f.TotalCost)}
		switch {
		case math.Abs(l.Delta) < eps:
			l.Action, l.Delta = "unchanged", 0
		case curShares < eps:
			l.Action, l.Side, l.Price = "add", SideBuy, f.AvgCost
		case l.Delta > 0:
			l.Action, l.Side = "increase", SideBuy
			l.Price = (f.TotalCost - curCost) / l.Delta
			if l.Price <= 0 {
				l.Price = f.AvgCost
				l.Note = "file cost is below the ledger cost; bought at the file's average cost"
			}
		default:
			l.Action, l.Side = "decrease", SideSell
			l.Price = curCost / curShares
			l.Note = "sale price unknown; sold at average cost (no realised gain recorded)"
		}
		out = append(out, l)
	}
	var gone []string
	for sym, p := range current {
		if !inFile[sym] && p.Shares > eps {
			gone = append(gone, sym)
		}
	}
	sort.Strings(gone)
	for _, sym := range gone {
		p := current[sym]
		out = append(out, SyncLine{Symbol: sym, Action: "remove", CurrentShares: p.Shares, Delta: -p.Shares,
			CurrentCost: Round2(p.Cost), Side: SideSell, Price: p.Cost / p.Shares,
			Note: "not in the file; sold at average cost (no realised gain recorded)"})
	}
	return out
}

// SyncTrades turns a sync diff into adjustment trades dated date.
func SyncTrades(lines []SyncLine, date string) []Trade {
	var out []Trade
	for _, l := range lines {
		if l.Side == "" || math.Abs(l.Delta) < eps {
			continue
		}
		out = append(out, Trade{Date: date, Symbol: l.Symbol, Side: l.Side, Shares: math.Abs(l.Delta),
			Price: Round4(l.Price), Source: "sync", Note: "Holdings sync: " + l.Action})
	}
	return out
}

// Round4 rounds to four decimals (prices).
func Round4(v float64) float64 { return math.Round(v*10000) / 10000 }
