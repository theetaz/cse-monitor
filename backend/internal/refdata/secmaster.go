package refdata

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
)

// SecMasterOptions tunes a security master sync.
type SecMasterOptions struct {
	// Force re-fetches companyProfile and companyInfoSummery for every
	// security regardless of DetailMaxAge.
	Force bool
	// Symbols limits detail fetches to these securities (full symbols or
	// company codes). The allSecurityCode list is always fetched in full.
	Symbols []string
}

// SecMasterReport summarises a security master sync.
type SecMasterReport struct {
	Securities      int   `json:"securities"`
	Active          int   `json:"active"`
	ProfilesFetched int   `json:"profilesFetched"`
	InfosFetched    int   `json:"infosFetched"`
	DetailErrors    int   `json:"detailErrors"`
	SectorFromCSE   int   `json:"sectorFromCse"`
	SectorFallback  int   `json:"sectorFallback"`
	NoSector        int   `json:"noSector"`
	NotListed       int64 `json:"markedNotListed"`
	Requests        int   `json:"requests"`
}

// SyncSecurityMaster refreshes the security master from cse.lk: one
// allSecurityCode request for the universe, then companyProfile (official
// GICS industry group and board, one per company) and companyInfoSummery
// (shares in issue, ISIN, one per security) for rows whose details are older
// than DetailMaxAge. A first run makes about 650 requests (about 11 minutes
// at 1 request per second); a daily run afterwards about 1/7 of that.
//
// Schedule daily, outside market hours.
func (s *Service) SyncSecurityMaster(ctx context.Context) error {
	_, err := s.SyncSecurityMasterWithOptions(ctx, SecMasterOptions{})
	return err
}

// SyncSecurityMasterWithOptions is SyncSecurityMaster with options and a report.
func (s *Service) SyncSecurityMasterWithOptions(ctx context.Context, opts SecMasterOptions) (SecMasterReport, error) {
	var rep SecMasterReport
	if s.repo != nil && len(s.Securities()) == 0 {
		if err := s.Load(ctx); err != nil {
			return rep, fmt.Errorf("load security master: %w", err)
		}
	}

	rep.Requests++
	codes, err := cse.Paced(ctx, s.pacer, 4, 2*time.Second, s.client.AllSecurityCodes)
	if err != nil {
		return rep, fmt.Errorf("allSecurityCode: %w", err)
	}
	if len(codes) == 0 {
		return rep, errors.New("allSecurityCode returned no securities")
	}

	now := s.now().UTC()
	prev := make(map[string]cse.Security)
	for _, sec := range s.Securities() {
		prev[sec.Symbol] = sec
	}

	only := make(map[string]bool)
	for _, sym := range opts.Symbols {
		only[cse.CompanyCode(sym)] = true
	}

	secs := make([]cse.Security, 0, len(codes))
	byCompany := make(map[string][]int)
	seen := make([]string, 0, len(codes))
	for _, c := range codes {
		code := cse.CompanyCode(c.Symbol)
		cls := cse.ParseShareClass(c.Symbol)
		sec := prev[c.Symbol] // carries previously fetched details
		sec.Symbol = c.Symbol
		sec.CompanyCode = code
		sec.StockID = c.ID
		sec.CompanyName = c.Name
		sec.ShareClass = cls.Code
		sec.ShareClassLabel = cls.Label
		sec.Voting = cls.Voting
		sec.ListingStatus = cse.ListingActive
		if c.Active != 1 {
			sec.ListingStatus = cse.ListingInactive
		} else {
			rep.Active++
		}
		sec.LastSeenAt = now
		byCompany[code] = append(byCompany[code], len(secs))
		secs = append(secs, sec)
		seen = append(seen, c.Symbol)
	}

	needs := func(sec cse.Security) bool {
		if len(only) > 0 && !only[sec.CompanyCode] {
			return false
		}
		return opts.Force || sec.DetailsAt == nil || now.Sub(*sec.DetailsAt) > s.DetailMaxAge
	}

	companies := make([]string, 0, len(byCompany))
	for code := range byCompany {
		companies = append(companies, code)
	}
	sort.Strings(companies)

	for _, code := range companies {
		idxs := byCompany[code]
		var stale []int
		for _, i := range idxs {
			if needs(secs[i]) {
				stale = append(stale, i)
			}
		}
		if len(stale) == 0 {
			continue
		}
		if err := ctx.Err(); err != nil {
			return rep, err
		}

		// One companyProfile per company, requested with its preferred line.
		sort.Slice(idxs, func(a, b int) bool { return shareRank(secs[idxs[a]].ShareClass) < shareRank(secs[idxs[b]].ShareClass) })
		rep.Requests++
		prof, perr := cse.Paced(ctx, s.pacer, 3, 2*time.Second, func(ctx context.Context) (*cse.CompanyProfileSummary, error) {
			return s.client.FetchCompanyProfileSummary(ctx, secs[idxs[0]].Symbol)
		})
		profileOK := perr == nil || errors.Is(perr, cse.ErrNotFound)
		if perr == nil {
			rep.ProfilesFetched++
			if office := prof.Office(); office != "" && s.repo != nil {
				// Registered office for the research map (best effort).
				if err := s.repo.UpsertCompanyOffices(ctx, []db.CompanyOffice{OfficeRow(code, office)}); err != nil {
					s.logf("secmaster: store registered office %s: %v", code, err)
				}
			}
		} else if !errors.Is(perr, cse.ErrNotFound) {
			rep.DetailErrors++
			s.logf("secmaster: companyProfile %s: %v", code, perr)
		}

		for _, i := range stale {
			sec := &secs[i]
			if prof != nil {
				sec.Board = prof.BoardType
				sec.FinYearEnd = prof.FinYearEnd
				if prof.Sector != "" {
					// Raw CSE label; mapped to its industry group by normalizeSector.
					sec.Sector = prof.Sector
					sec.SectorSource = cse.SectorSourceCSE
					sec.SectorLabel, sec.SectorMapping = "", ""
				}
			}
			rep.Requests++
			info, ierr := cse.Paced(ctx, s.pacer, 3, 2*time.Second, func(ctx context.Context) (*cse.SecurityInfo, error) {
				return s.client.FetchSecurityInfo(ctx, sec.Symbol)
			})
			if ierr == nil {
				rep.InfosFetched++
				if info.QuantityIssued != nil && *info.QuantityIssued > 0 {
					sec.SharesInIssue = info.QuantityIssued
				}
				sec.ParValue = info.ParValue
				sec.ISIN = info.ISIN
				sec.IssueDate = info.IssueDate
				if info.SecurityID > 0 {
					sec.SecurityID = info.SecurityID
				}
			} else if !errors.Is(ierr, cse.ErrNotFound) {
				rep.DetailErrors++
				s.logf("secmaster: companyInfoSummery %s: %v", sec.Symbol, ierr)
			}
			if profileOK && (ierr == nil || errors.Is(ierr, cse.ErrNotFound)) {
				t := now
				sec.DetailsAt = &t
			}
		}
	}

	for i := range secs {
		applySectorFallback(&secs[i])
		switch secs[i].SectorSource {
		case cse.SectorSourceCSE:
			rep.SectorFromCSE++
		case cse.SectorSourceHeuristic:
			rep.SectorFallback++
		default:
			rep.NoSector++
		}
	}
	rep.Securities = len(secs)

	if s.repo != nil {
		if err := s.repo.UpsertSecurities(ctx, secs); err != nil {
			return rep, fmt.Errorf("persist security master: %w", err)
		}
		n, err := s.repo.MarkSecuritiesNotListed(ctx, seen)
		if err != nil {
			return rep, fmt.Errorf("mark not-listed securities: %w", err)
		}
		rep.NotListed = n
		if err := s.Load(ctx); err != nil {
			return rep, err
		}
	} else {
		// Keep previously seen securities that dropped off the list, flagged.
		for sym, sec := range prev {
			if !containsStr(seen, sym) {
				sec.ListingStatus = cse.ListingNotListed
				secs = append(secs, sec)
				rep.NotListed++
			}
		}
		s.setSecurities(secs)
	}
	s.logf("secmaster: %d securities (%d active), sector from CSE %d, fallback %d, none %d, %d requests, %d detail errors",
		rep.Securities, rep.Active, rep.SectorFromCSE, rep.SectorFallback, rep.NoSector, rep.Requests, rep.DetailErrors)
	return rep, nil
}

// applySectorFallback maps the CSE company-profile label to its official
// industry group (see normalizeSector) and labels ordinary-share lines that
// CSE has not given a usable sector with the hand-made classifier, marked as
// heuristic.
func applySectorFallback(sec *cse.Security) {
	normalizeSector(sec)
}

// normalizeSector puts a security's sector on one of the 20 official CSE
// industry groups. A CSE label is kept as SectorSourceCSE when it maps to a
// group (exactly, by alias, or as a legacy label narrowed to one group);
// CSE's own spelling is kept in SectorLabel. A CSE label that cannot be
// placed in one group is kept in SectorLabel and the line falls back to the
// heuristic classifier. It reports whether anything changed.
func normalizeSector(sec *cse.Security) bool {
	before := [4]string{sec.Sector, sec.SectorSource, sec.SectorLabel, sec.SectorMapping}
	if sec.SectorSource == cse.SectorSourceCSE && sec.Sector != "" {
		raw := sec.Sector
		if sec.SectorLabel != "" {
			raw = sec.SectorLabel
		}
		if g, m, ok := cse.ResolveIndustryGroup(raw, sec.Symbol, sec.CompanyName); ok {
			sec.Sector, sec.SectorMapping, sec.SectorLabel = g, m, ""
			if raw != g {
				sec.SectorLabel = raw
			}
			return before != [4]string{sec.Sector, sec.SectorSource, sec.SectorLabel, sec.SectorMapping}
		}
		sec.SectorLabel = raw
		sec.Sector, sec.SectorSource, sec.SectorMapping = "", "", ""
	}
	if sec.SectorSource == cse.SectorSourceCSE {
		sec.SectorSource = ""
	}
	if !sec.IsEquity() && sec.ShareClass != "" {
		sec.Sector, sec.SectorSource, sec.SectorMapping = "", "", ""
	} else {
		sec.Sector = cse.ClassifySector(sec.Symbol, sec.CompanyName)
		sec.SectorSource = cse.SectorSourceHeuristic
		sec.SectorMapping = ""
	}
	return before != [4]string{sec.Sector, sec.SectorSource, sec.SectorLabel, sec.SectorMapping}
}

func shareRank(class string) int {
	switch class {
	case "N":
		return 0
	case "X":
		return 1
	case "":
		return 2
	}
	return 3
}

func containsStr(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
