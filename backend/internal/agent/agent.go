// Package agent runs the tool-calling research chat (roadmap 3.2, matrix I7): a saved thread's
// fact pack (one stock, two stocks, or the whole market), the shared read-only tools of
// internal/tools, and the bounded loop of internal/llm. It sits above store and tools so neither
// has to import the other.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/llm"
	"github.com/theetaz/cse-monitor/backend/internal/store"
	"github.com/theetaz/cse-monitor/backend/internal/tools"
)

// Executor adapts the tool registry to the loop for one caller.
type Executor struct {
	Reg *tools.Registry
	Env tools.Env
	// Prefer lists a persona's preferred tools; they are offered first.
	Prefer []string
}

// Defs lists the tools the caller may use as function definitions, preferred tools first.
func (e *Executor) Defs() []llm.ToolDef {
	var out []llm.ToolDef
	for _, t := range orderTools(e.Reg.List(e.Env), func(t tools.Tool) string { return t.Name }, e.Prefer) {
		out = append(out, llm.ToolDef{Name: t.Name, Description: t.Description, Parameters: t.Input})
	}
	return out
}

// Execute runs one tool.
func (e *Executor) Execute(ctx context.Context, name string, args json.RawMessage) (llm.ToolOutput, error) {
	res, err := e.Reg.Call(ctx, e.Env, name, args)
	if err != nil {
		return llm.ToolOutput{}, err
	}
	title := name
	if t, ok := e.Reg.Get(name); ok && t.Title != "" {
		title = t.Title
	}
	return llm.ToolOutput{Content: string(res.JSON), Label: tools.Describe(name, res.Args), Summary: title + " (live tool result)"}, nil
}

// Service answers chat turns.
type Service struct {
	Store *store.MarketStore
	Reg   *tools.Registry
	// Options bounds every turn; zero means llm.DefaultAgentOptions.
	Options llm.AgentOptions
}

// NewService returns a chat service over the store with every tool.
func NewService(st *store.MarketStore, reg *tools.Registry) *Service {
	if reg == nil {
		reg = tools.NewRegistry()
	}
	return &Service{Store: st, Reg: reg}
}

// TurnResult is a stored question and answer with how the answer was produced.
type TurnResult struct {
	store.ChatTurnResult
	ToolCalls  []llm.ToolCallRecord `json:"toolCalls"`
	Steps      int                  `json:"steps"`
	TokensUsed int                  `json:"tokensUsed"`
	Budget     int                  `json:"tokenBudget"`
	StoppedBy  string               `json:"stoppedBy,omitempty"`
	Persona    string               `json:"persona,omitempty"`
	Streamed   bool                 `json:"streamed,omitempty"`
}

// Intro is the system prompt opening for a thread.
func Intro(th *db.ChatThread, p *llm.FactPack) string {
	if th.Scope == "market" || len(th.Symbols) == 0 {
		return "You are a careful market research assistant for the Colombo Stock Exchange (Sri Lanka). The facts below " +
			"describe the market; call tools for individual stocks, screens, financials, ownership, events, macro, news or " +
			"the user's own portfolio and watchlists."
	}
	return fmt.Sprintf("You are a careful equity research assistant for the Colombo Stock Exchange, answering questions "+
		"about %s (%s). The facts below were preloaded; call tools for anything they do not cover (other stocks, peers, "+
		"the market, macro, chart technicals, the user's own portfolio and watchlists).", p.Subject, p.Title)
}

// ErrUnknownPersona is returned for a persona id that does not exist.
var ErrUnknownPersona = errors.New("unknown persona")

// Turn answers a question in one of the user's saved threads and stores both turns. persona
// selects a persona agent ("" for the general assistant). onEvent (optional) receives the loop's
// progress, including the answer text as it streams.
func (s *Service) Turn(ctx context.Context, userID string, threadID int64, question, persona string, cfg llm.Config, onEvent func(llm.AgentEvent)) (*TurnResult, error) {
	repo := s.Store.Repo()
	if repo == nil {
		return nil, store.ErrNoDatabase
	}
	question = strings.TrimSpace(question)
	if question == "" {
		return nil, errors.New("question is required")
	}
	var pers *Persona
	if id := strings.TrimSpace(persona); id != "" && id != "general" {
		p, ok := PersonaByID(id)
		if !ok {
			return nil, fmt.Errorf("%w %q", ErrUnknownPersona, id)
		}
		pers = &p
	}
	if len(question) > store.MaxChatQuestion {
		return nil, fmt.Errorf("question longer than %d characters", store.MaxChatQuestion)
	}
	th, err := repo.GetChatThread(ctx, userID, threadID)
	if err != nil {
		return nil, err
	}
	var p *llm.FactPack
	if th.Scope == "market" || len(th.Symbols) == 0 {
		p = s.Store.MarketFactPack(ctx)
	} else if p, err = s.Store.ChatFactPack(ctx, th.Symbols); err != nil {
		return nil, err
	}
	var hist []llm.Message
	for _, m := range th.Messages {
		hist = append(hist, llm.Message{Role: m.Role, Content: m.Content})
	}
	exec := &Executor{Reg: s.Reg, Env: tools.Env{Store: s.Store, UserID: userID, Scopes: []string{tools.ScopeRead, tools.ScopePortfolio}}}
	intro := Intro(th, p)
	personaID := ""
	if pers != nil {
		exec.Prefer, intro, personaID = pers.Tools, intro+pers.Section(), pers.ID
	}
	opts := s.Options
	if opts.MaxSteps <= 0 {
		opts = llm.DefaultAgentOptions()
	}
	opts.OnEvent = onEvent
	opts.Stream = onEvent != nil // stream the answer text when the caller streams events
	reply := llm.RunAgent(ctx, cfg, intro, p, hist, question, exec, opts)
	if pers != nil && reply.Label != "" {
		reply.Label += " · " + pers.Name
	}

	q, err := repo.AppendChatMessage(ctx, userID, threadID, db.ChatMessage{Role: "user", Content: question, Citations: json.RawMessage("[]")})
	if err != nil {
		return nil, err
	}
	cites, _ := json.Marshal(reply.Citations)
	var calls []byte
	if len(reply.ToolCalls) > 0 {
		calls, _ = json.Marshal(reply.ToolCalls)
	}
	a, err := repo.AppendChatMessage(ctx, userID, threadID, db.ChatMessage{Role: "assistant", Content: reply.Text,
		Citations: cites, UsedLLM: reply.UsedLLM, Model: reply.Model, ToolCalls: calls, Persona: personaID})
	if err != nil {
		return nil, err
	}
	return &TurnResult{
		ChatTurnResult: store.ChatTurnResult{Question: q, Answer: a, Label: reply.Label, Reason: reply.Reason, Unknown: reply.Unknown},
		ToolCalls:      reply.ToolCalls, Steps: reply.Steps, TokensUsed: reply.TokensUsed, Budget: reply.Budget, StoppedBy: reply.StoppedBy,
		Persona: personaID, Streamed: reply.Streamed,
	}, nil
}
