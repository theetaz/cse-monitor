package refdata

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/research"
)

// OfficeRow places a registered office address with the research gazetteer.
func OfficeRow(companyCode, office string) db.CompanyOffice {
	row := db.CompanyOffice{CompanyCode: companyCode, RegisteredOffice: office, Source: "cse_company_profile"}
	if loc, ok := research.LocateOffice(office); ok {
		row.District, row.Province, row.Hub, row.Matched = loc.District, loc.Province, loc.Hub, loc.Matched
	}
	return row
}

// OfficeSyncReport summarises a registered-office backfill.
type OfficeSyncReport struct {
	Companies int `json:"companies"`
	Stored    int `json:"stored"`
	NoOffice  int `json:"noOffice"`
	Errors    int `json:"errors"`
	Requests  int `json:"requests"`
}

// SyncCompanyOffices fetches companyProfile (one request per company,
// through the shared CSE pacer) for active companies that have no stored
// registered office, up to limit companies. The security master sync stores
// offices as a side effect, so this is only needed once to backfill.
func (s *Service) SyncCompanyOffices(ctx context.Context, limit int) (OfficeSyncReport, error) {
	var rep OfficeSyncReport
	if s.repo == nil {
		return rep, errors.New("registered offices need a database")
	}
	todo, err := s.repo.CompaniesWithoutOffice(ctx, limit)
	if err != nil {
		return rep, fmt.Errorf("list companies: %w", err)
	}
	rep.Companies = len(todo)
	for _, c := range todo {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		code, sym := c[0], c[1]
		rep.Requests++
		prof, err := cse.Paced(ctx, s.pacer, 3, 2*time.Second, func(ctx context.Context) (*cse.CompanyProfileSummary, error) {
			return s.client.FetchCompanyProfileSummary(ctx, sym)
		})
		if err != nil {
			if !errors.Is(err, cse.ErrNotFound) {
				rep.Errors++
				s.logf("offices: companyProfile %s: %v", sym, err)
			} else {
				rep.NoOffice++
			}
			continue
		}
		office := prof.Office()
		if office == "" {
			rep.NoOffice++
			continue
		}
		if err := s.repo.UpsertCompanyOffices(ctx, []db.CompanyOffice{OfficeRow(code, office)}); err != nil {
			return rep, fmt.Errorf("store office %s: %w", code, err)
		}
		rep.Stored++
	}
	s.logf("offices: %d companies, %d stored, %d without office, %d errors, %d requests",
		rep.Companies, rep.Stored, rep.NoOffice, rep.Errors, rep.Requests)
	return rep, nil
}
