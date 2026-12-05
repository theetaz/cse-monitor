package cse

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

// BoardMember is one director listed on a company's CSE profile page.
type BoardMember struct {
	// DirectorID is CSE's id of the board seat. It is per company: the same
	// person carries a different id at each company, so it cannot link boards.
	DirectorID int64  `json:"directorId"`
	Name       string `json:"name"` // initials and surname as printed, role removed
	Role       string `json:"role,omitempty"`
}

var boardRoleRe = regexp.MustCompile(`\(([^)]*)\)`)

// ParseBoard reads infoCompanyDirector from a companyProfile response. CSE
// prints the role inside the first-name field, e.g.
// {"firstName":"S.C.(Executive Director)","lastName":"Ganegoda"}.
func ParseBoard(raw []byte) ([]BoardMember, error) {
	var prof struct {
		InfoCompanyDirector []struct {
			DirectorID int64  `json:"directorId"`
			FirstName  string `json:"firstName"`
			LastName   string `json:"lastName"`
		} `json:"infoCompanyDirector"`
	}
	if err := json.Unmarshal(raw, &prof); err != nil {
		return nil, err
	}
	out := make([]BoardMember, 0, len(prof.InfoCompanyDirector))
	for _, d := range prof.InfoCompanyDirector {
		first := d.FirstName
		role := ""
		if m := boardRoleRe.FindStringSubmatch(first); m != nil {
			role = strings.Join(strings.Fields(m[1]), " ")
			first = boardRoleRe.ReplaceAllString(first, " ")
		}
		name := strings.Join(strings.Fields(first+" "+d.LastName), " ")
		if name == "" {
			continue
		}
		out = append(out, BoardMember{DirectorID: d.DirectorID, Name: name, Role: role})
	}
	return out, nil
}

// CompanyBoard fetches the board listed on CSE's company profile (one request
// to the companyProfile endpoint). Use a rate-limited client.
func (c *Client) CompanyBoard(ctx context.Context, symbol string) ([]BoardMember, error) {
	var raw json.RawMessage
	if err := c.postForm(ctx, "companyProfile", url.Values{"symbol": {symbol}}, &raw); err != nil {
		return nil, err
	}
	return ParseBoard(raw)
}
