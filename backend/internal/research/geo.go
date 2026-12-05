package research

import (
	"regexp"
	"sort"
	"strings"
)

// Map hubs of the Sri Lanka map (web/src/components/SriLankaGeoMap.tsx).
const (
	HubColombo     = "colombo"
	HubKatunayake  = "katunayake"
	HubHambantota  = "hambantota"
	HubTrincomalee = "trincomalee"
	HubHighlands   = "highlands"
	HubGalle       = "galle"
	HubMannar      = "mannar"
	HubJaffna      = "jaffna"
)

// OfficeLocation is where a registered office address places a company.
type OfficeLocation struct {
	District string `json:"district,omitempty"`
	Province string `json:"province,omitempty"`
	Hub      string `json:"hub,omitempty"`     // nearest map hub, "" when none is in the district's province
	Matched  string `json:"matched,omitempty"` // the place name found in the address
}

type place struct {
	name, district string
}

// districtInfo maps a district to its province and map hub.
var districtInfo = map[string][2]string{
	"Colombo":      {"Western", HubColombo},
	"Gampaha":      {"Western", HubKatunayake},
	"Kalutara":     {"Western", HubColombo},
	"Kandy":        {"Central", HubHighlands},
	"Matale":       {"Central", HubHighlands},
	"Nuwara Eliya": {"Central", HubHighlands},
	"Galle":        {"Southern", HubGalle},
	"Matara":       {"Southern", HubGalle},
	"Hambantota":   {"Southern", HubHambantota},
	"Jaffna":       {"Northern", HubJaffna},
	"Kilinochchi":  {"Northern", HubJaffna},
	"Mullaitivu":   {"Northern", HubJaffna},
	"Vavuniya":     {"Northern", HubJaffna},
	"Mannar":       {"Northern", HubMannar},
	"Trincomalee":  {"Eastern", HubTrincomalee},
	"Batticaloa":   {"Eastern", HubTrincomalee},
	"Ampara":       {"Eastern", HubTrincomalee},
	"Kurunegala":   {"North Western", ""},
	"Puttalam":     {"North Western", HubMannar},
	"Anuradhapura": {"North Central", ""},
	"Polonnaruwa":  {"North Central", ""},
	"Badulla":      {"Uva", HubHighlands},
	"Monaragala":   {"Uva", ""},
	"Ratnapura":    {"Sabaragamuwa", HubHighlands},
	"Kegalle":      {"Sabaragamuwa", HubHighlands},
}

// gazetteer lists towns and suburbs that appear in CSE registered-office
// addresses. Longer names are matched first. District names themselves are
// added in init.
var gazetteer = []place{
	{"sri jayawardenepura kotte", "Colombo"}, {"sri jayewardenepura kotte", "Colombo"}, {"kotte", "Colombo"},
	{"rajagiriya", "Colombo"}, {"battaramulla", "Colombo"}, {"nugegoda", "Colombo"}, {"dehiwala", "Colombo"},
	{"mount lavinia", "Colombo"}, {"moratuwa", "Colombo"}, {"maharagama", "Colombo"}, {"kolonnawa", "Colombo"},
	{"wellawatte", "Colombo"}, {"bambalapitiya", "Colombo"}, {"kollupitiya", "Colombo"}, {"borella", "Colombo"},
	{"narahenpita", "Colombo"}, {"maradana", "Colombo"}, {"pettah", "Colombo"},
	{"kirulapone", "Colombo"}, {"havelock town", "Colombo"}, {"cinnamon gardens", "Colombo"}, {"malabe", "Colombo"},
	{"kaduwela", "Colombo"}, {"homagama", "Colombo"}, {"pannipitiya", "Colombo"}, {"ratmalana", "Colombo"},
	{"kottawa", "Colombo"}, {"boralesgamuwa", "Colombo"}, {"piliyandala", "Colombo"}, {"athurugiriya", "Colombo"},
	{"avissawella", "Colombo"}, {"padukka", "Colombo"}, {"hanwella", "Colombo"}, {"thalawathugoda", "Colombo"},
	{"wattala", "Gampaha"}, {"kelaniya", "Gampaha"}, {"peliyagoda", "Gampaha"}, {"kiribathgoda", "Gampaha"},
	{"ja-ela", "Gampaha"}, {"ja ela", "Gampaha"}, {"jaela", "Gampaha"}, {"ekala", "Gampaha"}, {"kandana", "Gampaha"},
	{"negombo", "Gampaha"}, {"katunayake", "Gampaha"}, {"seeduwa", "Gampaha"}, {"biyagama", "Gampaha"},
	{"kadawatha", "Gampaha"}, {"ragama", "Gampaha"}, {"minuwangoda", "Gampaha"}, {"veyangoda", "Gampaha"},
	{"nittambuwa", "Gampaha"}, {"mirigama", "Gampaha"}, {"divulapitiya", "Gampaha"}, {"makola", "Gampaha"},
	{"sapugaskanda", "Gampaha"}, {"dompe", "Gampaha"}, {"hendala", "Gampaha"}, {"mabole", "Gampaha"},
	{"panadura", "Kalutara"}, {"horana", "Kalutara"}, {"beruwala", "Kalutara"}, {"bandaragama", "Kalutara"},
	{"wadduwa", "Kalutara"}, {"matugama", "Kalutara"}, {"aluthgama", "Kalutara"}, {"ingiriya", "Kalutara"},
	{"peradeniya", "Kandy"}, {"katugastota", "Kandy"}, {"gampola", "Kandy"}, {"nawalapitiya", "Kandy"},
	{"digana", "Kandy"}, {"kundasale", "Kandy"}, {"pallekele", "Kandy"},
	{"hatton", "Nuwara Eliya"}, {"talawakelle", "Nuwara Eliya"}, {"maskeliya", "Nuwara Eliya"},
	{"dambulla", "Matale"}, {"sigiriya", "Matale"},
	{"bandarawela", "Badulla"}, {"haputale", "Badulla"}, {"ella", "Badulla"}, {"welimada", "Badulla"},
	{"balangoda", "Ratnapura"}, {"embilipitiya", "Ratnapura"}, {"pelmadulla", "Ratnapura"},
	{"mawanella", "Kegalle"}, {"yatiyantota", "Kegalle"}, {"ruwanwella", "Kegalle"},
	{"hikkaduwa", "Galle"}, {"ambalangoda", "Galle"}, {"bentota", "Galle"}, {"koggala", "Galle"},
	{"ahangama", "Galle"}, {"unawatuna", "Galle"}, {"karapitiya", "Galle"},
	{"weligama", "Matara"}, {"mirissa", "Matara"}, {"dikwella", "Matara"}, {"akuressa", "Matara"},
	{"tangalle", "Hambantota"}, {"tissamaharama", "Hambantota"}, {"ambalantota", "Hambantota"},
	{"chilaw", "Puttalam"}, {"wennappuwa", "Puttalam"}, {"kalpitiya", "Puttalam"}, {"marawila", "Puttalam"},
	{"kuliyapitiya", "Kurunegala"}, {"pannala", "Kurunegala"}, {"wariyapola", "Kurunegala"}, {"makandura", "Kurunegala"},
	{"pasikudah", "Batticaloa"}, {"kalmunai", "Ampara"}, {"arugam bay", "Ampara"},
	{"point pedro", "Jaffna"}, {"chavakachcheri", "Jaffna"},
}

var (
	colomboPostal = regexp.MustCompile(`(?i)\bcolombo\s*[-–]?\s*0?([1-9]|1[0-5])\b`)
	placeRegexps  []struct {
		re *regexp.Regexp
		p  place
	}
)

func init() {
	all := append([]place(nil), gazetteer...)
	for d := range districtInfo {
		all = append(all, place{strings.ToLower(d), d})
	}
	sort.SliceStable(all, func(i, j int) bool { return len(all[i].name) > len(all[j].name) })
	for _, p := range all {
		pat := `(?i)(^|[^a-z])` + regexp.QuoteMeta(p.name) + `([^a-z]|$)`
		placeRegexps = append(placeRegexps, struct {
			re *regexp.Regexp
			p  place
		}{regexp.MustCompile(pat), p})
	}
}

// LocateOffice places a registered office address in a district. The last
// place named in the address wins (addresses end with the town), except that
// a Colombo postal district ("Colombo 03") is always Colombo. ok is false when
// no known place is named.
func LocateOffice(address string) (OfficeLocation, bool) {
	a := strings.ToLower(strings.Join(strings.Fields(address), " "))
	if a == "" {
		return OfficeLocation{}, false
	}
	best, bestAt := place{}, -1
	for _, pr := range placeRegexps {
		locs := pr.re.FindAllStringIndex(a, -1)
		if len(locs) == 0 {
			continue
		}
		at := locs[len(locs)-1][0]
		if at > bestAt {
			best, bestAt = pr.p, at
		}
	}
	if m := colomboPostal.FindStringIndex(a); m != nil && m[0] >= bestAt-1 {
		best, bestAt = place{"colombo " + strings.TrimSpace(a[m[0]+7:m[1]]), "Colombo"}, m[0]
	}
	if bestAt < 0 {
		return OfficeLocation{}, false
	}
	info := districtInfo[best.district]
	return OfficeLocation{District: best.district, Province: info[0], Hub: info[1], Matched: best.name}, true
}
