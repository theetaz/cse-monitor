package cse

import "testing"

func TestPublicationDatePrefersListing(t *testing.T) {
	cases := []struct{ detail, listed, want string }{
		{"2026-12-03", "2022-02-25", "2022-02-25"}, // COMB 13846: the detail carries an edit date
		{"", "2022-02-25", "2022-02-25"},
		{"2022-02-24", "2022-02-25", "2022-02-24"}, // an earlier detail date stands
		{"2023-09-13", "", "2023-09-13"},
	}
	for _, c := range cases {
		if got := PublicationDate(c.detail, c.listed); got != c.want {
			t.Errorf("PublicationDate(%q, %q) = %q, want %q", c.detail, c.listed, got, c.want)
		}
	}
}
