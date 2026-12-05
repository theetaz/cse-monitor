package holders

import "testing"

func TestResolveJoinsVariants(t *testing.T) {
	groups := [][]string{
		{"Employee's Provident Fund", "Employees' Provident Fund", "EMPLOYEES PROVIDENT FUND", "Employees Provident Fund (EPF)", "E.P.F."},
		{"Employees Trust Fund Board", "Employees' Trust Fund Board", "EMPLOYEES TRUST FUND BOARD"},
		{"Polypak Secco Ltd", "Polypak Secco Limited", "POLYPAK SECCO (PVT) LTD"},
		{"J.B. Cocoshell (Pvt) Ltd", "J.B. COCOSHELL (PVT) LTD", "J B Cocoshell (Private) Limited"},
		{"Mr. M.F. Hashim", "Mr. M. F. Hashim", "MR M F HASHIM"},
		{"Chemanex PLC A/c No. 1", "Chemanex PLC Account No. 01", "CHEMANEX PLC A/C 1"},
		{"HSBC Intl Nom Ltd-SSBT-Deutsche Bank AG Singapore A/C 01", "HSBC INTERNATIONAL NOMINEES LTD-SSBT-DEUTSCHE BANK AG SINGAPORE A/C 1"},
		{"CB NY S/A International Finance Corporation", "Citibank Newyork S/A International Finance Corporation"},
		{"Seylan Bank PLC/G. A. Bhanuka Harischandra", "SEYLAN BANK PLC / G A BHANUKA HARISCHANDRA"},
	}
	for _, g := range groups {
		want := Key(g[0])
		for _, n := range g[1:] {
			if got := Key(n); got != want {
				t.Errorf("Key(%q) = %q, want %q (same as %q)", n, got, want, g[0])
			}
		}
	}
}

func TestResolveKeepsDistinctInvestorsApart(t *testing.T) {
	pairs := [][2]string{
		{"HSBC Intl Nom Ltd-SSBT-Fund A", "HSBC Intl Nom Ltd-SSBT-Fund B"},
		{"Sri Lanka Insurance Corporation Ltd - Life Fund", "Sri Lanka Insurance Corporation General Limited"},
		{"Employees Provident Fund", "Employees Trust Fund Board"},
		{"Arunodhaya Investments (Pvt) Ltd", "Arunodhaya Industries (Pvt) Ltd"},
		{"Hatton National Bank PLC A/C No.01", "Hatton National Bank PLC A/C No.02"},
		{"DFCC Bank PLC/Y. S. H. R. S. Silva", "DFCC Bank PLC A/C 1"},
	}
	for _, p := range pairs {
		if Key(p[0]) == Key(p[1]) {
			t.Errorf("%q and %q must not share a key (%q)", p[0], p[1], Key(p[0]))
		}
	}
}

func TestResolveTypes(t *testing.T) {
	cases := map[string]string{
		"Employee's Provident Fund":                       TypePension,
		"HSBC Intl Nom Ltd-SSBT-Deutsche Bank AG":         TypeNominee,
		"CB NY S/A IFC Emerging Asia Fund. LP":            TypeNominee,
		"Seylan Bank PLC/G. A. Bhanuka Harischandra":      TypeMargin,
		"Hatton National Bank PLC A/C No.01":              TypeBank,
		"Mr S E Captain":                                  TypeIndividual,
		"Melstacorp PLC":                                  TypeCorporate,
		"Sri Lanka Insurance Corporation Ltd - Life Fund": TypeInsurance,
		"Schroder International Selection Fund":           TypeFund,
	}
	for name, want := range cases {
		if got := Resolve(name).Type; got != want {
			t.Errorf("Resolve(%q).Type = %q, want %q", name, got, want)
		}
	}
	h := Resolve("Hatton National Bank PLC/Phantom Investments (Private) Limited")
	if h.Parent != "Hatton National Bank PLC" || h.Beneficiary != "Phantom Investments (Private) Limited" {
		t.Errorf("margin split wrong: %+v", h)
	}
	if d := Resolve("Employees Provident Fund").Display; d != "Employees' Provident Fund" {
		t.Errorf("canonical display = %q", d)
	}
}
