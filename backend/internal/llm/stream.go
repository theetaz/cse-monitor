package llm

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// Streaming of the tool-calling chat (roadmap 3.2). The final answer is requested with
// "stream": true and its text is passed on piece by piece as it arrives; tool calls stream as
// argument fragments and are reassembled. Endpoints that reject streaming return
// errStreamUnsupported so the loop can ask again without it, and an endpoint that ignores the
// parameter and answers with one JSON body is read as a normal completion.

var errStreamUnsupported = errors.New("the model endpoint does not support streaming")

type streamChunk struct {
	Choices []struct {
		Delta struct {
			Content   *string `json:"content"`
			ToolCalls []struct {
				Index    *int   `json:"index"`
				ID       string `json:"id"`
				Type     string `json:"type"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		TotalTokens int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// chatWithToolsStream sends one streamed chat completion request and calls onDelta with each
// piece of reply text. It returns the assembled completion.
func chatWithToolsStream(ctx context.Context, cfg Config, msgs []wireMessage, tools []wireTool, toolChoice string, onDelta func(string)) (*completion, error) {
	resp, err := openChat(ctx, cfg, chatPayload(cfg, msgs, tools, toolChoice, true), 120*time.Second)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		return nil, chatHTTPError(resp.StatusCode, raw, len(tools) > 0, true)
	}
	if !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "event-stream") {
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			return nil, err
		}
		if t := strings.TrimSpace(string(raw)); !strings.HasPrefix(t, "data:") {
			// The endpoint ignored "stream" and answered in one piece.
			comp, err := parseCompletion(raw)
			if err == nil && comp.Message.Content != "" && len(comp.Message.ToolCalls) == 0 && onDelta != nil {
				onDelta(comp.Message.Content)
			}
			return comp, err
		}
		return readStream(strings.NewReader(string(raw)), onDelta)
	}
	return readStream(resp.Body, onDelta)
}

// readStream assembles a completion from OpenAI-style server-sent events.
func readStream(r io.Reader, onDelta func(string)) (*completion, error) {
	sc := bufio.NewScanner(io.LimitReader(r, 8<<20))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	out := &completion{}
	out.Message.Role = "assistant"
	var text strings.Builder
	type partial struct {
		id, name string
		args     strings.Builder
	}
	var calls []*partial
	byIndex := map[int]*partial{}
	chunks := 0
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var ch streamChunk
		if err := json.Unmarshal([]byte(data), &ch); err != nil {
			continue // keep-alive comments and vendor extras
		}
		if ch.Error != nil {
			return nil, fmt.Errorf("llm stream error: %s", ch.Error.Message)
		}
		chunks++
		if ch.Usage != nil && ch.Usage.TotalTokens > 0 {
			out.TotalTokens = ch.Usage.TotalTokens
		}
		if len(ch.Choices) == 0 {
			continue
		}
		c := ch.Choices[0]
		if c.FinishReason != nil && *c.FinishReason != "" {
			out.FinishReason = *c.FinishReason
		}
		if c.Delta.Content != nil && *c.Delta.Content != "" {
			text.WriteString(*c.Delta.Content)
			if onDelta != nil {
				onDelta(*c.Delta.Content)
			}
		}
		for _, tc := range c.Delta.ToolCalls {
			var p *partial
			switch {
			case tc.Index != nil:
				p = byIndex[*tc.Index]
				if p == nil {
					p = &partial{}
					byIndex[*tc.Index] = p
					calls = append(calls, p)
				}
			case tc.ID != "" || len(calls) == 0:
				// No index (some providers send each call whole): a new id starts a new call.
				for _, q := range calls {
					if q.id == tc.ID {
						p = q
					}
				}
				if p == nil {
					p = &partial{}
					calls = append(calls, p)
				}
			default:
				p = calls[len(calls)-1]
			}
			if tc.ID != "" {
				p.id = tc.ID
			}
			if tc.Function.Name != "" {
				p.name += tc.Function.Name
			}
			p.args.WriteString(tc.Function.Arguments)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read llm stream: %w", err)
	}
	if chunks == 0 {
		return nil, errors.New("empty llm stream")
	}
	out.Message.Content = text.String()
	for i, p := range calls {
		if p.name == "" {
			continue
		}
		id := p.id
		if id == "" {
			id = fmt.Sprintf("call_%d", i+1)
		}
		out.Message.ToolCalls = append(out.Message.ToolCalls, wireToolCall{ID: id, Type: "function",
			Function: wireFunction{Name: p.name, Arguments: p.args.String()}})
	}
	return out, nil
}
