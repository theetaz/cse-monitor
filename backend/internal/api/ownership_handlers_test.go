package api

import "testing"

func TestCSVSafe(t *testing.T) {
	cases := map[string]string{
		"=HYPERLINK(\"x\")":         "'=HYPERLINK(\"x\")",
		"+94 77":                    "'+94 77",
		"-1":                        "'-1",
		"@SUM(A1)":                  "'@SUM(A1)",
		"Employees' Provident Fund": "Employees' Provident Fund",
		"":                          "",
	}
	for in, want := range cases {
		if got := csvSafe(in); got != want {
			t.Errorf("csvSafe(%q) = %q, want %q", in, got, want)
		}
	}
}
