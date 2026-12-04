package cse

import "strings"

// SplitSymbol splits a CSE symbol such as "COMB.X0000" into its company code
// ("COMB") and security suffix ("X0000"). Symbols without a suffix (a few
// recent listings appear as bare codes) return an empty suffix.
func SplitSymbol(symbol string) (code, suffix string) {
	s := strings.ToUpper(strings.TrimSpace(symbol))
	if i := strings.IndexByte(s, '.'); i >= 0 {
		return s[:i], s[i+1:]
	}
	return s, ""
}

// CompanyCode returns the symbol root, e.g. "JKH" for "JKH.N0000".
func CompanyCode(symbol string) string {
	code, _ := SplitSymbol(symbol)
	return code
}

// ShareClassInfo describes the share class encoded in a CSE symbol suffix.
type ShareClassInfo struct {
	Code   string // first letter of the suffix, or "" when absent
	Label  string
	Voting *bool
}

// ParseShareClass maps the CSE symbol suffix letter to a share class.
//
// "N" (ordinary voting) and "X" (ordinary non-voting) are the classes CSE
// uses on its trading screens. The other letters are labelled from how they
// appear in the allSecurityCode list (for example Bank of Ceylon, which has
// no listed equity, appears only as BOC.D0000) and are marked as inferred.
func ParseShareClass(symbol string) ShareClassInfo {
	_, suffix := SplitSymbol(symbol)
	if suffix == "" {
		return ShareClassInfo{Code: "", Label: "Unclassified (no suffix)"}
	}
	t, f := true, false
	switch suffix[0] {
	case 'N':
		return ShareClassInfo{Code: "N", Label: "Ordinary voting", Voting: &t}
	case 'X':
		return ShareClassInfo{Code: "X", Label: "Ordinary non-voting", Voting: &f}
	case 'R':
		return ShareClassInfo{Code: "R", Label: "Rights (inferred from suffix)"}
	case 'P':
		return ShareClassInfo{Code: "P", Label: "Preference (inferred from suffix)"}
	case 'U':
		return ShareClassInfo{Code: "U", Label: "Units, closed-end fund (inferred from suffix)"}
	case 'W':
		return ShareClassInfo{Code: "W", Label: "Warrants (inferred from suffix)"}
	case 'D':
		return ShareClassInfo{Code: "D", Label: "Debt issuer code (inferred from suffix)"}
	default:
		return ShareClassInfo{Code: string(suffix[0]), Label: "Other (" + string(suffix[0]) + ")"}
	}
}
