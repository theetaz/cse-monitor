package ownergraph

import "testing"

func TestPersonKey(t *testing.T) {
	cases := map[string]string{
		"S.C. Ganegoda":                          "sc ganegoda",
		"Mr. S C Ganegoda":                       "sc ganegoda",
		"Sunil Chandra Ganegoda":                 "sc ganegoda",
		"GANEGODA S.C.":                          "sc ganegoda",
		"Mr. K.N.J. Balendra":                    "knj balendra",
		"Krishan Niraj Jayasekara Balendra":      "knj balendra",
		"A.P. De Silva":                          "ap de silva",
		"De Silva A P":                           "ap de silva",
		"Dr. (Mrs.) R. Fernando":                 "r fernando",
		"Deshamanya H.K. Dharmadasa":             "hk dharmadasa",
		"Hayleys PLC":                            "",
		"Bank of Ceylon A/C No 1":                "",
		"Mr. A. Perera & Mrs. B. Perera":         "",
		"Employees Provident Fund":               "",
		"Seylan Bank PLC/Capital Trust Holdings": "",
		"Perera":                                 "",
	}
	for in, want := range cases {
		if got := PersonKey(in); got != want {
			t.Errorf("PersonKey(%q) = %q, want %q", in, got, want)
		}
	}
}
