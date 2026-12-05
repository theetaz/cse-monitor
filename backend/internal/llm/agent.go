package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/netguard"
)

// Tool-calling chat (roadmap 3.2, matrix I7). The model may call the read-only tools of
// internal/tools through any OpenAI-compatible chat completions endpoint that supports the
// "tools" parameter (OpenAI, Gemini, OpenRouter, Groq, Mistral, a local Ollama ...). Every tool
// result becomes a citable source [T#] next to the fact pack's [F#] facts. The loop is bounded by
// a step limit and a token budget; when the budget runs out the model must answer from what it
// has.

// ToolDef is a function the model may call.
type ToolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// ToolOutput is what a tool returned, for the model and for the citation.
type ToolOutput struct {
	Content string // JSON given to the model (truncated by the loop)
	Label   string // citation label, e.g. cse_quote(symbols=JKH.N0000)
	Summary string // one-line description for the UI and the citation value
}

// ToolExecutor runs tools for the loop.
type ToolExecutor interface {
	Defs() []ToolDef
	Execute(ctx context.Context, name string, args json.RawMessage) (ToolOutput, error)
}

// ToolCallRecord is one tool call made while answering (stored with the answer).
type ToolCallRecord struct {
	Ref        string          `json:"ref"` // T1, T2 ...: the citation id of the result
	Step       int             `json:"step"`
	Name       string          `json:"name"`
	Args       json.RawMessage `json:"args"`
	Label      string          `json:"label"`
	Summary    string          `json:"summary,omitempty"`
	Error      string          `json:"error,omitempty"`
	Chars      int             `json:"chars"`
	Truncated  bool            `json:"truncated,omitempty"`
	DurationMs int64           `json:"durationMs"`
}

// AgentEvent is streamed to the UI while the loop runs.
type AgentEvent struct {
	Type    string          `json:"type"` // step | tool_call | tool_result | notice | delta
	Step    int             `json:"step,omitempty"`
	Call    *ToolCallRecord `json:"call,omitempty"`
	Message string          `json:"message,omitempty"`
	Text    string          `json:"text,omitempty"` // delta: the next piece of the model's reply text
}

// AgentOptions bounds the loop.
type AgentOptions struct {
	MaxSteps        int // model rounds that may call tools
	TokenBudget     int // total tokens across rounds; tools are withdrawn when it is spent
	MaxResultChars  int // per tool result sent to the model
	MaxCallsPerStep int
	OnEvent         func(AgentEvent)
	// Stream asks the endpoint for a streamed reply and sends its text to OnEvent as "delta"
	// events while it arrives. Endpoints that reject streaming are asked again without it.
	Stream bool
}

// DefaultAgentOptions reads LLM_AGENT_MAX_STEPS and LLM_AGENT_TOKEN_BUDGET.
func DefaultAgentOptions() AgentOptions {
	o := AgentOptions{MaxSteps: 6, TokenBudget: 30000, MaxResultChars: 8000, MaxCallsPerStep: 6}
	if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv("LLM_AGENT_MAX_STEPS"))); err == nil && n >= 1 && n <= 20 {
		o.MaxSteps = n
	}
	if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv("LLM_AGENT_TOKEN_BUDGET"))); err == nil && n >= 2000 {
		o.TokenBudget = n
	}
	return o
}

// AgentReply is the answer of the loop.
type AgentReply struct {
	ChatReply
	ToolCalls  []ToolCallRecord `json:"toolCalls"`
	Steps      int              `json:"steps"`
	TokensUsed int              `json:"tokensUsed"`
	Budget     int              `json:"tokenBudget"`
	StoppedBy  string           `json:"stoppedBy,omitempty"` // answer | step_limit | token_budget | no_tools
	Streamed   bool             `json:"streamed,omitempty"`  // the reply text was streamed as it was written
}

// ---- OpenAI-compatible wire types ----

type wireFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type wireToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function wireFunction `json:"function"`
}

type wireMessage struct {
	Role       string         `json:"role"`
	Content    string         `json:"content"`
	ToolCalls  []wireToolCall `json:"tool_calls,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
}

type wireTool struct {
	Type     string  `json:"type"`
	Function ToolDef `json:"function"`
}

type completion struct {
	Message      wireMessage
	FinishReason string
	TotalTokens  int
}

// ErrToolsUnsupported is returned when the endpoint rejects the tools parameter.
var ErrToolsUnsupported = errors.New("the model endpoint does not support tool calling")

func estimateTokens(msgs []wireMessage, tools []wireTool) int {
	n := 0
	for _, m := range msgs {
		n += len(m.Content)
		for _, c := range m.ToolCalls {
			n += len(c.Function.Arguments) + len(c.Function.Name)
		}
	}
	if len(tools) > 0 {
		b, _ := json.Marshal(tools)
		n += len(b)
	}
	return n/4 + 1
}

// chatWithTools sends one chat completion request with tools.
func chatWithTools(ctx context.Context, cfg Config, msgs []wireMessage, tools []wireTool, toolChoice string) (*completion, error) {
	resp, err := openChat(ctx, cfg, chatPayload(cfg, msgs, tools, toolChoice, false), 60*time.Second)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, chatHTTPError(resp.StatusCode, raw, len(tools) > 0, false)
	}
	return parseCompletion(raw)
}

func chatPayload(cfg Config, msgs []wireMessage, tools []wireTool, toolChoice string, stream bool) map[string]any {
	payload := map[string]any{"model": cfg.Model, "messages": withLanguageWire(msgs, cfg.Lang), "temperature": 0.2}
	if len(tools) > 0 {
		payload["tools"] = tools
		payload["tool_choice"] = toolChoice
	}
	if stream {
		payload["stream"] = true
	}
	return payload
}

// openChat posts a chat completion request and returns the response.
func openChat(ctx context.Context, cfg Config, payload map[string]any, timeout time.Duration) (*http.Response, error) {
	if !cfg.Enabled() {
		return nil, errors.New(NotConfiguredReason)
	}
	if cfg.userBaseURL {
		if err := ValidateUserBaseURL(cfg.BaseURL); err != nil {
			return nil, err
		}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	endpoint := strings.TrimRight(cfg.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if payload["stream"] == true {
		req.Header.Set("Accept", "text/event-stream")
	}
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}
	client := netguard.NewClient(timeout, !cfg.userBaseURL || allowPrivateBaseURL())
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("llm request: %w", err)
	}
	return resp, nil
}

// chatHTTPError turns a failed response into an error, recognising endpoints that reject the
// stream or tools parameters (so the caller can retry without them).
func chatHTTPError(status int, raw []byte, tools, stream bool) error {
	msg := strings.TrimSpace(string(raw))
	if len(msg) > 400 {
		msg = msg[:400] + "…"
	}
	low := strings.ToLower(msg)
	rejected := status == 400 || status == 404 || status == 422 || status == 501
	if stream && rejected && strings.Contains(low, "stream") {
		return fmt.Errorf("%w (http %d: %s)", errStreamUnsupported, status, msg)
	}
	if tools && rejected && status != 501 && (strings.Contains(low, "tool") || strings.Contains(low, "function")) {
		return fmt.Errorf("%w (http %d: %s)", ErrToolsUnsupported, status, msg)
	}
	return fmt.Errorf("llm http %d: %s", status, msg)
}

// parseCompletion decodes a non-streamed chat completion.
func parseCompletion(raw []byte) (*completion, error) {
	var parsed struct {
		Choices []struct {
			Message struct {
				Content   *string        `json:"content"`
				ToolCalls []wireToolCall `json:"tool_calls"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			TotalTokens int `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("decode llm response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return nil, errors.New("empty llm response")
	}
	ch := parsed.Choices[0]
	out := &completion{FinishReason: ch.FinishReason, TotalTokens: parsed.Usage.TotalTokens}
	out.Message.Role = "assistant"
	if ch.Message.Content != nil {
		out.Message.Content = *ch.Message.Content
	}
	for i, c := range ch.Message.ToolCalls {
		if c.ID == "" {
			c.ID = fmt.Sprintf("call_%d", i+1)
		}
		c.Type = "function"
		out.Message.ToolCalls = append(out.Message.ToolCalls, c)
	}
	return out, nil
}

const agentRules = `Rules:
- Use only the numbered facts [F#] below and the results of the tools you call. Each tool result arrives labelled [T#].
- Call tools when the facts do not answer the question. Prefer few, targeted calls; do not repeat a call.
- After every sentence that uses a number or claim, cite its source as [F#] or [T#] (several as [F1, T2]).
- If the data does not answer the question, say so. Never invent or estimate a value that is not in the data.
- Values a tool returns as null carry a reason: report the reason, not a guess.
- Heuristic readings and model outputs must be described as such.
- No price targets, buy/sell/hold calls or investment advice.
- Answer briefly in plain sentences, with Markdown bullets or a small table when it helps.`

// AgentMessages builds the opening prompt of a tool-calling turn.
func agentMessages(intro string, p *FactPack, history []Message, question string) []wireMessage {
	facts := p.Render()
	if strings.TrimSpace(facts) == "" {
		facts = "(no stored facts were preloaded; use the tools)\n"
	}
	sys := fmt.Sprintf("%s\nToday is %s (Asia/Colombo).\n%s\n\nFacts:\n%s", intro,
		time.Now().In(colombo()).Format("Monday 2 January 2006"), agentRules, facts)
	msgs := []wireMessage{{Role: "system", Content: sys}}
	if len(history) > MaxChatHistory {
		history = history[len(history)-MaxChatHistory:]
	}
	for _, m := range history {
		if m.Role == "user" || m.Role == "assistant" {
			msgs = append(msgs, wireMessage{Role: m.Role, Content: m.Content})
		}
	}
	return append(msgs, wireMessage{Role: "user", Content: question})
}

func colombo() *time.Location {
	if loc, err := time.LoadLocation("Asia/Colombo"); err == nil {
		return loc
	}
	return time.FixedZone("+0530", 5*3600+1800)
}

// RunAgent answers a question with the tool-calling loop. Without a model it returns the
// labelled fact lookup (no tools are run); when the endpoint does not support tools it answers
// from the fact pack alone and says so. Tool results are added to p as [T#] facts.
func RunAgent(ctx context.Context, cfg Config, intro string, p *FactPack, history []Message, question string, exec ToolExecutor, opts AgentOptions) AgentReply {
	if opts.MaxSteps <= 0 {
		opts = DefaultAgentOptions()
	}
	if opts.MaxResultChars <= 0 {
		opts.MaxResultChars = 8000
	}
	if opts.MaxCallsPerStep <= 0 {
		opts.MaxCallsPerStep = 6
	}
	emit := func(e AgentEvent) {
		if opts.OnEvent != nil {
			opts.OnEvent(e)
		}
	}
	out := AgentReply{ToolCalls: []ToolCallRecord{}, Budget: opts.TokenBudget}
	if !cfg.Enabled() {
		out.ChatReply = FactLookup(p, question)
		out.Reason = NotConfiguredReason
		if len(p.Facts) == 0 {
			out.Reason = NotConfiguredReason + " Tools are only called by an AI model."
		}
		out.StoppedBy = "no_model"
		return out
	}
	var defs []wireTool
	if exec != nil {
		for _, d := range exec.Defs() {
			defs = append(defs, wireTool{Type: "function", Function: d})
		}
	}
	msgs := agentMessages(intro, p, history, question)
	streaming := opts.Stream && opts.OnEvent != nil
	out.Streamed = streaming
	seen := map[string]string{} // name+args → ref, to answer repeated calls without re-running
	tRef := 0
	for _, f := range p.Facts {
		if strings.HasPrefix(f.ID, "T") {
			tRef++
		}
	}
	for step := 1; ; step++ {
		out.Steps = step
		allow := len(defs) > 0 && step <= opts.MaxSteps && out.TokensUsed < opts.TokenBudget
		choice := "auto"
		tools := defs
		if !allow && len(defs) > 0 {
			choice = "none" // keep the definitions (the history holds tool messages) but forbid calls
			if out.StoppedBy == "" {
				if step > opts.MaxSteps {
					out.StoppedBy = "step_limit"
				} else {
					out.StoppedBy = "token_budget"
				}
				emit(AgentEvent{Type: "notice", Step: step, Message: "Tool " + strings.ReplaceAll(out.StoppedBy, "_", " ") + " reached; answering from the data gathered."})
			}
		}
		emit(AgentEvent{Type: "step", Step: step})
		var comp *completion
		var err error
		if streaming {
			st := step
			comp, err = chatWithToolsStream(ctx, cfg, msgs, tools, choice, func(t string) {
				emit(AgentEvent{Type: "delta", Step: st, Text: t})
			})
			if errors.Is(err, errStreamUnsupported) {
				streaming = false
				out.Streamed = false
				comp, err = chatWithTools(ctx, cfg, msgs, tools, choice)
			}
		} else {
			comp, err = chatWithTools(ctx, cfg, msgs, tools, choice)
		}
		if err != nil && errors.Is(err, ErrToolsUnsupported) && step == 1 {
			r := Chat(ctx, cfg, p, history, question)
			out.ChatReply = r
			out.Reason = "This model endpoint does not accept tool calls, so the answer uses only the stored facts. " + r.Reason
			out.StoppedBy = "no_tools"
			return out
		}
		if err != nil {
			fb := FactLookup(p, question)
			out.ChatReply = fb
			out.Reason = "AI request failed: " + err.Error()
			if out.StoppedBy == "" {
				out.StoppedBy = "error"
			}
			return out
		}
		if comp.TotalTokens > 0 {
			out.TokensUsed += comp.TotalTokens
		} else {
			out.TokensUsed += estimateTokens(msgs, tools)
		}
		if len(comp.Message.ToolCalls) == 0 || !allow {
			text := strings.TrimSpace(comp.Message.Content)
			if text == "" {
				fb := FactLookup(p, question)
				out.ChatReply = fb
				out.Reason = "AI model returned an empty reply."
				return out
			}
			out.Text, out.UsedLLM, out.Model, out.Label = text, true, cfg.Model, "AI answer"
			if len(out.ToolCalls) > 0 {
				out.Label = "AI answer (with tools)"
			}
			out.Citations, out.Unknown = ParseCitations(text, p)
			if out.StoppedBy == "" {
				out.StoppedBy = "answer"
			}
			return out
		}
		calls := comp.Message.ToolCalls
		if len(calls) > opts.MaxCallsPerStep {
			calls = calls[:opts.MaxCallsPerStep]
		}
		comp.Message.ToolCalls = calls
		msgs = append(msgs, comp.Message)
		for _, c := range calls {
			args := json.RawMessage(strings.TrimSpace(c.Function.Arguments))
			if len(args) == 0 {
				args = json.RawMessage("{}")
			}
			key := c.Function.Name + "|" + string(args)
			if ref, dup := seen[key]; dup {
				msgs = append(msgs, wireMessage{Role: "tool", ToolCallID: c.ID, Content: "Same call as [" + ref + "]; use that result."})
				continue
			}
			tRef++
			rec := ToolCallRecord{Ref: "T" + strconv.Itoa(tRef), Step: step, Name: c.Function.Name, Args: args, Label: c.Function.Name}
			emit(AgentEvent{Type: "tool_call", Step: step, Call: &rec})
			start := time.Now()
			res, err := exec.Execute(ctx, c.Function.Name, args)
			rec.DurationMs = time.Since(start).Milliseconds()
			var content string
			if err != nil {
				rec.Error = err.Error()
				content = "[" + rec.Ref + "] error: " + err.Error()
			} else {
				rec.Label, rec.Summary = firstNonEmptyStr(res.Label, c.Function.Name), res.Summary
				body := res.Content
				rec.Chars = len(body)
				if len(body) > opts.MaxResultChars {
					body = body[:opts.MaxResultChars] + "\n…(truncated; ask a narrower question or use filters)"
					rec.Truncated = true
				}
				content = "[" + rec.Ref + "] result of " + rec.Label + ":\n" + body
				p.Facts = append(p.Facts, Fact{ID: rec.Ref, Subject: p.Subject, Section: "Tool", Label: rec.Label,
					Value: firstNonEmptyStr(res.Summary, "tool result"), Source: "CSE Monitor tool " + c.Function.Name,
					AsOf: time.Now().In(colombo()).Format("2006-01-02 15:04"), Volatile: true})
				seen[key] = rec.Ref
			}
			out.ToolCalls = append(out.ToolCalls, rec)
			emit(AgentEvent{Type: "tool_result", Step: step, Call: &rec})
			msgs = append(msgs, wireMessage{Role: "tool", ToolCallID: c.ID, Content: content})
		}
	}
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
