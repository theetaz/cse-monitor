package store

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/jobs"
	"github.com/theetaz/cse-monitor/backend/internal/ownergraph"
)

// graphTTL bounds how long a built ownership graph is reused (holding values
// move with prices; tables and boards change rarely).
const graphTTL = 5 * time.Minute

// OwnershipGraphBasis explains what the graph covers.
const OwnershipGraphBasis = "Holders and stakes come from each company's current top-20 shareholder table, valued at the latest price (a lower-bound estimate: holdings outside the top 20 are unknown). " +
	"Board seats come from CSE company profile pages and from director dealing notices. People are linked across boards and to individual top-20 holders by initials and surname, so two different people with the same initials and surname are merged."

var graphCache struct {
	mu      sync.Mutex
	g       *ownergraph.Graph
	builtAt time.Time
	ownAt   time.Time
	notes   []string
}

// OwnershipGraph returns the market-wide graph, rebuilding it when stale.
func (s *MarketStore) OwnershipGraph(ctx context.Context) (*ownergraph.Graph, []string, error) {
	if s.repo == nil {
		return ownergraph.Build(ownergraph.Input{}), []string{"PostgreSQL is not configured: no shareholder tables or boards"}, nil
	}
	if err := s.ownershipLoaded(ctx); err != nil {
		return nil, nil, err
	}
	s.own.mu.RLock()
	ownAt := s.own.loadedAt
	s.own.mu.RUnlock()

	graphCache.mu.Lock()
	defer graphCache.mu.Unlock()
	if graphCache.g != nil && time.Since(graphCache.builtAt) < graphTTL && graphCache.ownAt.Equal(ownAt) {
		return graphCache.g, graphCache.notes, nil
	}
	in, notes := s.graphInput(ctx)
	g := ownergraph.Build(in)
	graphCache.g, graphCache.builtAt, graphCache.ownAt, graphCache.notes = g, time.Now(), ownAt, notes
	return g, notes, nil
}

func (s *MarketStore) graphInput(ctx context.Context) (ownergraph.Input, []string) {
	stockMap := s.stockMapNow()
	in := ownergraph.Input{Companies: map[string]ownergraph.Company{}}
	for sym, q := range stockMap {
		in.Companies[sym] = ownergraph.Company{Symbol: sym, Name: q.Name, Sector: q.Sector, MarketCap: q.MarketCap}
	}
	var notes []string
	s.own.mu.RLock()
	for i := range s.own.index {
		e := &s.own.index[i]
		for _, p := range e.Positions {
			if !p.Latest {
				continue
			}
			in.Holdings = append(in.Holdings, ownergraph.Holding{HolderKey: e.Key, Holder: e.Display, Category: e.Category,
				Foreign: e.Foreign, Symbol: p.Symbol, Shares: p.Shares, Pct: p.Pct, Rank: p.Rank,
				ValueLKR: float64(p.Shares) * quotePrice(stockMap[p.Symbol]), AsOf: p.AsOf})
		}
	}
	tables := len(s.own.snaps)
	s.own.mu.RUnlock()
	notes = append(notes, fmt.Sprintf("%d companies have a stored top-20 table.", tables))

	boards, err := s.repo.ListCompanyBoards(ctx)
	if err != nil {
		notes = append(notes, "company boards unavailable: "+err.Error())
	}
	boardCos := map[string]bool{}
	for _, b := range boards {
		boardCos[b.Symbol] = true
		in.Seats = append(in.Seats, ownergraph.Seat{Symbol: b.Symbol, Name: b.Name, Role: b.Role, Source: "board"})
	}
	notes = append(notes, fmt.Sprintf("%d companies have a stored board list (CSE company profile).", len(boardCos)))
	dealings, err := s.repo.ListDirectorCompanies(ctx)
	if err != nil {
		notes = append(notes, "director dealings unavailable: "+err.Error())
	}
	for _, d := range dealings {
		in.Seats = append(in.Seats, ownergraph.Seat{Symbol: d.Symbol, Name: d.Director, Source: "dealing"})
	}
	notes = append(notes, fmt.Sprintf("%d director and company pairs come from director dealing notices.", len(dealings)))
	return in, notes
}

// InvalidateOwnershipGraph drops the cached graph (after a board sync).
func InvalidateOwnershipGraph() {
	graphCache.mu.Lock()
	graphCache.g = nil
	graphCache.mu.Unlock()
}

// boardMaxAge is how often a company's board list is read again.
const boardMaxAge = 7 * 24 * time.Hour

// BoardSyncReport summarises a board sync.
type BoardSyncReport struct {
	Symbols int      `json:"symbols"`
	Fetched int      `json:"fetched"`
	Members int      `json:"members"`
	Failed  int      `json:"failed"`
	Skipped int      `json:"skipped"`
	Errors  []string `json:"errors,omitempty"`
}

// SyncCompanyBoards reads the board list of each listed ordinary share (one
// companyProfile request per company through the shared CSE rate limiter),
// skipping companies read within the last week. symbols nil means every
// listed N and X line.
func (s *MarketStore) SyncCompanyBoards(ctx context.Context, symbols []string) BoardSyncReport {
	if s.repo == nil {
		return BoardSyncReport{}
	}
	if symbols == nil {
		for _, q := range s.rawStocks() {
			if cls := cse.ParseShareClass(q.Symbol).Code; cls == "N" || cls == "X" {
				symbols = append(symbols, q.Symbol)
			}
		}
	}
	return SyncBoards(ctx, s.repo, cse.NewClient().WithLimiter(cse.SharedLimiter()), symbols, boardMaxAge)
}

// SyncBoards reads and stores the boards of symbols with client (which must be
// rate limited), skipping companies read within maxAge (0 reads every one).
func SyncBoards(ctx context.Context, repo *db.Repo, client *cse.Client, symbols []string, maxAge time.Duration) BoardSyncReport {
	rep := BoardSyncReport{}
	fresh := map[string]bool{}
	if maxAge > 0 {
		var err error
		if fresh, err = repo.CompanyBoardsReadSince(ctx, time.Now().Add(-maxAge)); err != nil {
			rep.Errors = append(rep.Errors, err.Error())
			return rep
		}
	}
	for _, sym := range symbols {
		sym = strings.ToUpper(sym)
		rep.Symbols++
		if fresh[sym] {
			rep.Skipped++
			continue
		}
		if ctx.Err() != nil {
			break
		}
		var board []cse.BoardMember
		err := cse.Backoff(ctx, 3, 2*time.Second, 30*time.Second, func(ctx context.Context) error {
			var e error
			board, e = client.CompanyBoard(ctx, sym)
			return e
		})
		if err != nil {
			rep.Failed++
			if len(rep.Errors) < 5 {
				rep.Errors = append(rep.Errors, sym+": "+err.Error())
			}
			_ = repo.MarkCompanyBoardFailed(ctx, sym, err.Error())
			continue
		}
		rows := make([]db.BoardMemberRow, 0, len(board))
		for _, b := range board {
			rows = append(rows, db.BoardMemberRow{DirectorID: b.DirectorID, Name: b.Name, Role: b.Role, PersonKey: ownergraph.PersonKey(b.Name)})
		}
		if err := repo.SaveCompanyBoard(ctx, sym, rows); err != nil {
			rep.Failed++
			rep.Errors = append(rep.Errors, sym+": "+err.Error())
			continue
		}
		rep.Fetched++
		rep.Members += len(rows)
	}
	if rep.Fetched > 0 {
		InvalidateOwnershipGraph()
	}
	return rep
}

// CompanyBoardsJob is the scheduler entry for SyncCompanyBoards.
func (s *MarketStore) CompanyBoardsJob(ctx context.Context) error {
	if s.repo == nil {
		return jobs.Skipped("no database")
	}
	rep := s.SyncCompanyBoards(ctx, nil)
	log.Printf("company boards: %d symbols, %d read, %d members, %d skipped, %d failed", rep.Symbols, rep.Fetched, rep.Members, rep.Skipped, rep.Failed)
	if rep.Fetched == 0 && rep.Failed > 0 && len(rep.Errors) > 0 {
		return fmt.Errorf("company boards: %s", rep.Errors[0])
	}
	if rep.Fetched == 0 {
		return jobs.Skipped("every board was read within the last week")
	}
	return nil
}
