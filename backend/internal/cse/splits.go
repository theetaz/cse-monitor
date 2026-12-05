package cse

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Share sub-divisions (splits) and consolidations.
//
// A dividend per share declared before a sub-division is not comparable with today's price: JINS
// paid LKR 10.00 per share in December 2025 and sub-divided 1:3 in 2026, so that dividend is
// LKR 3.33 per current share. Trailing DPS therefore divides pre-split amounts by the split
// factor. CSE publishes the terms as a "SUB-DIVISION OF SHARES" announcement whose structured
// detail (dType "ShareSplits") gives the existing and resulting share counts per class.

// ShareSplit is one sub-division (factor > 1) or consolidation (factor < 1) of a company's shares.
type ShareSplit struct {
	AnnouncementID     int64   `json:"announcementId"`
	CompanyCode        string  `json:"companyCode"`
	AnnouncedOn        string  `json:"announcedOn"`           // ISO date of the notice
	EffectiveOn        string  `json:"effectiveOn,omitempty"` // ISO date trading resumed on the new basis, when CSE gives it
	VotingFactor       float64 `json:"votingFactor,omitempty"`
	NonVotingFactor    float64 `json:"nonVotingFactor,omitempty"`
	VotingExisting     int64   `json:"votingExisting,omitempty"`
	VotingResulting    int64   `json:"votingResulting,omitempty"`
	NonVotingExisting  int64   `json:"nonVotingExisting,omitempty"`
	NonVotingResulting int64   `json:"nonVotingResulting,omitempty"`
	Proportion         string  `json:"proportion,omitempty"` // as printed, e.g. "1:3"
	Remarks            string  `json:"remarks,omitempty"`
}

// FactorFor returns the split factor for a share class ("N" voting, "X" non-voting), or 0.
func (s ShareSplit) FactorFor(class string) float64 {
	if class == "X" {
		return s.NonVotingFactor
	}
	return s.VotingFactor
}

// IsShareSplitCategory reports whether an announcement category announces the terms of a share
// sub-division or consolidation. The "(DATES)" follow-up notices carry no structured terms.
func IsShareSplitCategory(category string) bool {
	c := strings.ToUpper(category)
	if strings.Contains(c, "(DATES)") {
		return false
	}
	return strings.Contains(c, "SUB-DIVISION") || strings.Contains(c, "SUBDIVISION") || strings.Contains(c, "SUB DIVISION") ||
		strings.Contains(c, "SHARE SPLIT") || strings.Contains(c, "CONSOLIDATION OF SHARES")
}

// ShareSplitDetail is the getAnnouncementById payload of a dType "ShareSplits" notice.
type ShareSplitDetail struct {
	ID                            int64           `json:"id"`
	DType                         string          `json:"dType"`
	DateOfAnnouncement            string          `json:"dateOfAnnouncement"`
	Remarks                       string          `json:"remarks"`
	Symbol                        string          `json:"symbol"`
	CompanyName                   string          `json:"companyName"`
	VotingExistingNumOfShares     json.RawMessage `json:"votingExistingNumOfShares"`
	NonVotingExistingNumOfShares  json.RawMessage `json:"nonVotingExistingNumOfShares"`
	VotingResultingNumOfShares    json.RawMessage `json:"votingResultingNumOfShares"`
	NonVotingResultingNumOfShares json.RawMessage `json:"nonVotingResultingNumOfShares"`
	VotingProportion              string          `json:"votingProportion"`
	NonVotingProportion           string          `json:"nonVotingProportion"`
	TradingCommencement           json.RawMessage `json:"tradingCommencement"`
}

// FetchShareSplitDetail returns the structured detail of a share sub-division notice.
func (c *Client) FetchShareSplitDetail(ctx context.Context, announcementID int64) (*ShareSplitDetail, error) {
	var raw struct {
		ReqBaseAnnouncement *ShareSplitDetail `json:"reqBaseAnnouncement"`
	}
	form := url.Values{"announcementId": {strconv.FormatInt(announcementID, 10)}}
	if err := c.postForm(ctx, "getAnnouncementById", form, &raw); err != nil {
		return nil, err
	}
	if raw.ReqBaseAnnouncement == nil {
		return nil, fmt.Errorf("announcement %d: %w", announcementID, ErrNotFound)
	}
	return raw.ReqBaseAnnouncement, nil
}

// rawCount reads a share count CSE sends either as a JSON number or as a string.
func rawCount(r json.RawMessage) int64 {
	s := strings.Trim(strings.TrimSpace(string(r)), `"`)
	s = strings.ReplaceAll(s, ",", "")
	if s == "" || s == "null" {
		return 0
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f <= 0 {
		return 0
	}
	return int64(math.Round(f))
}

// rawDate reads a date CSE sends as epoch milliseconds or as text.
func rawDate(r json.RawMessage) string {
	s := strings.Trim(strings.TrimSpace(string(r)), `"`)
	if s == "" || s == "null" {
		return ""
	}
	if ms, err := strconv.ParseInt(s, 10, 64); err == nil {
		return msToColomboISO(ms)
	}
	return parseCSEDateToISO(s)
}

var proportionNumRe = regexp.MustCompile(`\(?\s*(\d+(?:\.\d+)?)\s*\)?`)

// proportionFactor reads "1:3" or "One (1) ... to be subdivided to Ten (10) ..." as new shares
// per existing share. It returns 0 when the text has no two numbers.
func proportionFactor(p string) float64 {
	p = strings.TrimSpace(p)
	if p == "" || strings.EqualFold(p, "N/A") {
		return 0
	}
	if a, b, ok := strings.Cut(p, ":"); ok {
		x, err1 := strconv.ParseFloat(strings.TrimSpace(a), 64)
		y, err2 := strconv.ParseFloat(strings.TrimSpace(b), 64)
		if err1 == nil && err2 == nil && x > 0 && y > 0 {
			return y / x
		}
	}
	// Prose: the numbers in parentheses, e.g. "One (1) ... Ten (10)".
	var nums []float64
	for _, m := range regexp.MustCompile(`\((\d+(?:\.\d+)?)\)`).FindAllStringSubmatch(p, -1) {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil && v > 0 {
			nums = append(nums, v)
		}
	}
	if len(nums) < 2 {
		nums = nums[:0]
		for _, m := range proportionNumRe.FindAllStringSubmatch(p, -1) {
			if v, err := strconv.ParseFloat(m[1], 64); err == nil && v > 0 {
				nums = append(nums, v)
			}
		}
	}
	if len(nums) >= 2 {
		return nums[1] / nums[0]
	}
	return 0
}

func splitFactor(existing, resulting int64, proportion string) float64 {
	if existing > 0 && resulting > 0 {
		return float64(resulting) / float64(existing)
	}
	return proportionFactor(proportion)
}

// ParseShareSplitDetail converts a ShareSplits notice into a ShareSplit. It fails when no class
// has a usable factor.
func ParseShareSplitDetail(d ShareSplitDetail) (ShareSplit, error) {
	s := ShareSplit{
		AnnouncementID:     d.ID,
		CompanyCode:        strings.ToUpper(strings.TrimSpace(d.Symbol)),
		AnnouncedOn:        parseCSEDateToISO(d.DateOfAnnouncement),
		EffectiveOn:        rawDate(d.TradingCommencement),
		VotingExisting:     rawCount(d.VotingExistingNumOfShares),
		VotingResulting:    rawCount(d.VotingResultingNumOfShares),
		NonVotingExisting:  rawCount(d.NonVotingExistingNumOfShares),
		NonVotingResulting: rawCount(d.NonVotingResultingNumOfShares),
		Proportion:         strings.TrimSpace(d.VotingProportion),
		Remarks:            strings.TrimSpace(d.Remarks),
	}
	s.VotingFactor = splitFactor(s.VotingExisting, s.VotingResulting, d.VotingProportion)
	s.NonVotingFactor = splitFactor(s.NonVotingExisting, s.NonVotingResulting, d.NonVotingProportion)
	if s.VotingFactor <= 0 && s.NonVotingFactor <= 0 {
		return s, fmt.Errorf("no split factor in notice %d (proportion %q)", d.ID, d.VotingProportion)
	}
	for _, f := range []float64{s.VotingFactor, s.NonVotingFactor} {
		if f != 0 && (f < 0.001 || f > 1000 || math.Abs(f-1) < 1e-9) {
			return s, fmt.Errorf("implausible split factor %.4g in notice %d", f, d.ID)
		}
	}
	return s, nil
}

// splitAmbiguityDays is how long after a split notice a dividend's XD date is treated as
// ambiguous (the split may or may not have taken effect) when CSE gives no effective date.
const splitAmbiguityDays = 90

// splitTiming classifies a dividend's XD date against a split: "before" (declared on the old
// share basis), "after" (new basis) or "ambiguous".
func splitTiming(xd string, s ShareSplit) string {
	if s.EffectiveOn != "" {
		if xd < s.EffectiveOn {
			return "before"
		}
		return "after"
	}
	if xd < s.AnnouncedOn {
		return "before"
	}
	a, err := time.Parse("2006-01-02", s.AnnouncedOn)
	if err != nil {
		return "ambiguous"
	}
	if xd >= a.AddDate(0, 0, splitAmbiguityDays).Format("2006-01-02") {
		return "after"
	}
	return "ambiguous"
}

// SplitInEffect reports whether a split has taken effect by asOf: by its effective date when CSE
// gives one, else by the current shares in issue of the class (closer to the resulting than to
// the existing count), else when the notice is more than splitAmbiguityDays old.
func SplitInEffect(s ShareSplit, class string, sharesInIssue int64, asOf time.Time) bool {
	day := asOf.In(colomboLoc).Format("2006-01-02")
	if s.EffectiveOn != "" {
		return s.EffectiveOn <= day
	}
	existing, resulting := s.VotingExisting, s.VotingResulting
	if class == "X" {
		existing, resulting = s.NonVotingExisting, s.NonVotingResulting
	}
	if sharesInIssue > 0 && existing > 0 && resulting > 0 {
		n := float64(sharesInIssue)
		return math.Abs(math.Log(n/float64(resulting))) < math.Abs(math.Log(n/float64(existing)))
	}
	a, err := time.Parse("2006-01-02", s.AnnouncedOn)
	return err == nil && day >= a.AddDate(0, 0, splitAmbiguityDays).Format("2006-01-02")
}

// SplitsFromRecords extracts the share splits stored alongside dividend records.
func SplitsFromRecords(recs []DividendRecord) []ShareSplit {
	var out []ShareSplit
	for _, r := range recs {
		if r.Kind == KindSplit && r.Split != nil {
			out = append(out, *r.Split)
		}
	}
	return out
}

// KindSplit marks a DividendRecord that carries a share split instead of a dividend. Such records
// share the announcement fetch log with dividends and are skipped by MergeDividendRecords.
const KindSplit = "split"
