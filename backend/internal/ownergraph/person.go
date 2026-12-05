package ownergraph

import (
	"regexp"
	"strings"
)

var (
	parenRe   = regexp.MustCompile(`\([^)]*\)`)
	nonWordRe = regexp.MustCompile(`[^a-z\s'-]+`)
	// Words that mark a name as an entity or a joint/nominee account rather than one person.
	entityRe = regexp.MustCompile(`\b(?:limited|ltd|plc|pvt|private|company|co|corporation|corp|bank|fund|funds|trust|trustee|trustees|nominees?|holdings?|insurance|investments?|capital|securities|foundation|society|board|account|a/c|ac|association|group|partners|llc|inc|ag|sa|estate|estates|agency|agencies|services|ventures?|industries|enterprises?)\b`)
)

var honorifics = map[string]bool{
	"mr": true, "mrs": true, "ms": true, "miss": true, "dr": true, "prof": true, "professor": true, "hon": true,
	"rev": true, "sir": true, "deshamanya": true, "deshabandu": true, "eng": true, "capt": true, "late": true,
	"master": true, "madam": true, "mdm": true, "shri": true, "sri": true, "ven": true, "justice": true,
}

var surnameParticles = map[string]bool{"de": true, "da": true, "di": true, "del": true, "van": true, "von": true, "le": true, "la": true}

// PersonKey returns a key that links one person's name across CSE board
// lists, director dealing notices and top-20 shareholder tables: the initials
// of the given names plus the surname, lower case ("S.C. Ganegoda",
// "Mr. S C Ganegoda" and "Sunil Chandra Ganegoda" all give "sc ganegoda").
// Names that look like companies or joint accounts return "". Different people
// who share initials and surname get the same key.
func PersonKey(name string) string {
	s := strings.ToLower(parenRe.ReplaceAllString(name, " "))
	if strings.ContainsAny(s, "&/") || strings.Contains(s, " and ") || entityRe.MatchString(s) {
		return ""
	}
	s = strings.NewReplacer(".", " ", ",", " ", "’", "'").Replace(s)
	s = nonWordRe.ReplaceAllString(s, " ")
	var toks []string
	for _, t := range strings.Fields(s) {
		t = strings.Trim(t, "'-")
		if t == "" || honorifics[t] {
			continue
		}
		toks = append(toks, t)
	}
	if len(toks) < 2 {
		return ""
	}
	// "Ganegoda S C" (surname first): the trailing tokens are all single letters.
	if k := len(toks); len(toks[k-1]) == 1 {
		for k > 0 && len(toks[k-1]) == 1 {
			k--
		}
		if k > 0 {
			toks = append(append([]string{}, toks[k:]...), toks[:k]...)
		}
	}
	surname := toks[len(toks)-1]
	given := toks[:len(toks)-1]
	if len(given) > 0 && surnameParticles[given[len(given)-1]] {
		surname = given[len(given)-1] + " " + surname
		given = given[:len(given)-1]
	}
	if len(surname) < 2 || len(given) == 0 {
		return ""
	}
	var ini strings.Builder
	for _, g := range given {
		ini.WriteByte(g[0])
	}
	return ini.String() + " " + surname
}
