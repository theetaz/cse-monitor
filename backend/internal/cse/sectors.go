package cse

import "strings"

// explicitSectors is a hand-made map of CSE symbols to GICS industry group
// names. It is NOT official data: it is the labelled fallback used only when
// the security master (refdata, from CSE companyProfile) has no sector.
var explicitSectors = map[string]string{
	// Banks
	"COMB": "Banks", "HNB": "Banks", "SAMP": "Banks", "NTB": "Banks",
	"NDB": "Banks", "SEYB": "Banks", "DFCC": "Banks", "PABC": "Banks",
	"UBC": "Banks", "ABL": "Banks", "HDFC": "Banks", "SDB": "Banks",
	"COMB.X0000": "Banks", "HNB.X0000": "Banks", "SEYB.X0000": "Banks",
	// Capital Goods
	"JKH": "Capital Goods", "HAYL": "Capital Goods", "AEL": "Capital Goods",
	"SHL": "Capital Goods", "RICH": "Capital Goods", "VONE": "Capital Goods",
	"SPEN": "Capital Goods", "RCL": "Capital Goods", "ACL": "Capital Goods",
	"TILE": "Capital Goods", "LWL": "Capital Goods", "KAPI": "Capital Goods",
	"HHL": "Capital Goods", "BRWN": "Capital Goods", "BIL": "Capital Goods",
	"CFLB": "Capital Goods", "EBRC": "Capital Goods", "KCAB": "Capital Goods",
	// Diversified Financials
	"LOLC": "Diversified Financials", "LOFC": "Diversified Financials",
	"VFIN": "Diversified Financials", "CDB": "Diversified Financials",
	"LFIN": "Diversified Financials", "CFIN": "Diversified Financials",
	"PLC": "Diversified Financials", "CALT": "Diversified Financials",
	"FCT": "Diversified Financials", "WLTH": "Diversified Financials",
	"SFIN": "Diversified Financials", "AFSL": "Diversified Financials",
	"COCR": "Diversified Financials", "CSEC": "Diversified Financials",
	"HNBF": "Diversified Financials", "SFCL": "Diversified Financials",
	"MERC": "Diversified Financials", "AAF": "Diversified Financials",
	// Insurance
	"CINS": "Insurance", "JINS": "Insurance", "HASU": "Insurance",
	"AAIC": "Insurance", "UAL": "Insurance", "ATLL": "Insurance",
	"COOP": "Insurance", "PINS": "Insurance", "AMSL": "Insurance",
	// Food, Beverage & Tobacco
	"CTC": "Food, Beverage & Tobacco", "DIST": "Food, Beverage & Tobacco",
	"LION": "Food, Beverage & Tobacco", "MELS": "Food, Beverage & Tobacco",
	"CCS": "Food, Beverage & Tobacco", "SUN": "Food, Beverage & Tobacco",
	"CARG": "Food, Beverage & Tobacco", "NEST": "Food, Beverage & Tobacco",
	"BFL": "Food, Beverage & Tobacco", "GRAN": "Food, Beverage & Tobacco",
	"TAFL": "Food, Beverage & Tobacco", "KOTA": "Food, Beverage & Tobacco",
	"WATA": "Food, Beverage & Tobacco", "ELPL": "Food, Beverage & Tobacco",
	"HAPU": "Food, Beverage & Tobacco", "BOPL": "Food, Beverage & Tobacco",
	"AGPL": "Food, Beverage & Tobacco", "NAMU": "Food, Beverage & Tobacco",
	"KGAL": "Food, Beverage & Tobacco", "MASK": "Food, Beverage & Tobacco",
	// Energy & Utilities
	"LIOC": "Energy", "LGL": "Energy",
	"WIND": "Utilities", "VPEL": "Utilities", "LVEF": "Utilities",
	"HPWR": "Utilities", "PAP": "Utilities", "LVL": "Utilities",
	// Telecommunication Services
	"DIAL": "Telecommunication Services", "SLTL": "Telecommunication Services",
	// Consumer Services (Hotels & Leisure)
	"AHPL": "Consumer Services", "AHUN": "Consumer Services",
	"KHL": "Consumer Services", "SERV": "Consumer Services",
	"GHLL": "Consumer Services", "HUNA": "Consumer Services",
	"CITH": "Consumer Services", "RHTL": "Consumer Services",
	"EDEN": "Consumer Services", "CHOT": "Consumer Services",
	"SIGV": "Consumer Services", "TAJ": "Consumer Services",
	// Consumer Durables & Apparel
	"TJL": "Consumer Durables & Apparel", "HELA": "Consumer Durables & Apparel",
	"GREG": "Consumer Durables & Apparel", "ABAN": "Consumer Durables & Apparel",
	"SIRA": "Consumer Durables & Apparel", "DPL": "Consumer Durables & Apparel",
	// Retailing
	"SINS": "Retailing", "ODEL": "Retailing", "RFL": "Retailing",
	"DIMO": "Retailing", "UML": "Retailing", "SATH": "Retailing",
	// Materials
	"TKYO": "Materials", "CIC": "Materials", "LLUB": "Materials",
	"ALUM": "Materials", "DIPD": "Materials", "HAYC": "Materials",
	"REXP": "Materials", "APLA": "Materials", "PARQ": "Materials",
	"CARE": "Materials", "BPPL": "Materials", "LALU": "Materials",
	// Health Care Equipment & Services
	"ASIR": "Health Care Equipment & Services", "LHCL": "Health Care Equipment & Services",
	"CHL": "Health Care Equipment & Services", "NHL": "Health Care Equipment & Services",
	"SINH": "Health Care Equipment & Services", "AMS": "Health Care Equipment & Services",
	// Real Estate
	"OSEA": "Real Estate", "CTLD": "Real Estate", "EAST": "Real Estate",
	"MDL": "Real Estate", "PLR": "Real Estate", "RHL": "Real Estate",
	// Transportation & Automobiles
	"EXPO": "Transportation", "CSSL": "Transportation",
	"TYRE": "Automobiles & Components",
}

// ClassifySector guesses a CSE equity's GICS industry group from the
// hand-made symbol map and company-name keywords. It is a heuristic
// fallback (SectorSourceHeuristic); the official industry group comes from
// the security master (SectorSourceCSE).
func ClassifySector(symbol, companyName string) string {
	g, _ := classifySector(symbol, companyName)
	if cg, _, ok := CanonicalIndustryGroup(g); ok {
		return cg // official spelling ("Real Estate" -> "Real Estate Management&Development")
	}
	return g
}

// classifySector is ClassifySector; ok is false when nothing matched and the
// default bucket was returned.
func classifySector(symbol, companyName string) (string, bool) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	short := strings.Split(sym, ".")[0]
	if sec, ok := explicitSectors[sym]; ok {
		return sec, true
	}
	if sec, ok := explicitSectors[short]; ok {
		return sec, true
	}

	u := strings.ToUpper(companyName)
	switch {
	case containsAnyStr(u, "BANK"):
		return "Banks", true
	case containsAnyStr(u, "INSURANCE", "ASSURANCE", "TAKAFUL"):
		return "Insurance", true
	case containsAnyStr(u, "FINANCE", "LEASING", "CAPITAL", "INVESTMENT", "SECURITIES", "CREDIT", "FUND", "TRUST", "ASSET MANAGEMENT"):
		return "Diversified Financials", true
	case containsAnyStr(u, "HOTEL", "RESORT", "LEISURE", "TRAVEL", "TOUR", "BEACH", "PALMS", "HOSPITALITY"):
		return "Consumer Services", true
	case containsAnyStr(u, "PLANTATION", "ESTATE", "TEA", "RUBBER", "FOOD", "BEVERAGE", "BREWERY", "DISTILLER", "TOBACCO", "SUGAR", "DAIRY", "FLOUR", "FARMS", "POULTRY", "AGRO", "MILK", "COFFEE", "COCONUT"):
		return "Food, Beverage & Tobacco", true
	case containsAnyStr(u, "HOSPITAL", "HEALTH", "MEDICAL", "CLINIC", "PHARMA"):
		return "Health Care Equipment & Services", true
	case containsAnyStr(u, "POWER", "HYDRO", "ENERGY", "SOLAR", "WIND", "ELECTRIC"):
		return "Utilities", true
	case containsAnyStr(u, "GAS", "OIL", "PETROLEUM", "LUBRICANT", "IOC"):
		return "Energy", true
	case containsAnyStr(u, "TELECOM", "AXIATA"):
		return "Telecommunication Services", true
	case containsAnyStr(u, "LAND", "PROPERTY", "REALTY", "ESTATES & PROPERTY", "DEVELOPMENT", "RESIDENCIES", "TOWER"):
		return "Real Estate", true
	case containsAnyStr(u, "TEXTILE", "APPAREL", "GARMENT", "FOOTWEAR", "KNIT", "WEAVING", "CLOTHING", "FASHION"):
		return "Consumer Durables & Apparel", true
	case containsAnyStr(u, "CERAMIC", "CEMENT", "CHEMICAL", "ALUMINIUM", "PLASTIC", "PACKAGING", "PRINT", "POLY", "PAINT", "GLASS", "CARBONS", "FERTILIZER", "TILE"):
		return "Materials", true
	case containsAnyStr(u, "MOTOR", "TYRE", "AUTO", "VEHICLE"):
		return "Automobiles & Components", true
	case containsAnyStr(u, "SHIPPING", "LOGISTICS", "FREIGHT", "CARGO", "TRANSPORT", "MARINE"):
		return "Transportation", true
	case containsAnyStr(u, "SOFTWARE", "TECH", "SYSTEMS", "DIGITAL", "INFO"):
		return "Software & Services", true
	case containsAnyStr(u, "RETAIL", "SUPERMARKET", "STORES", "TRADING", "MARKETING", "MART"):
		return "Retailing", true
	case containsAnyStr(u, "ENGINEERING", "HOLDINGS", "CONGLOMERATE", "CABLE", "CONSTRUCTION", "INDUSTRIAL"):
		return "Capital Goods", true
	default:
		return "Commercial & Professional Services", false
	}
}

func containsAnyStr(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
