package llm

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

// MaxChatHistory is how many earlier turns are sent with a question.
const MaxChatHistory = 12

// ChatReply is one assistant turn.
type ChatReply struct {
	Text      string   `json:"text"`
	UsedLLM   bool     `json:"usedLlm"`
	Model     string   `json:"model,omitempty"`
	Label     string   `json:"label"`
	Reason    string   `json:"reason,omitempty"`
	Citations []Fact   `json:"citations"`
	Unknown   []string `json:"unknownCitations,omitempty"`
}

// ChatMessages builds the prompt of a chat turn: the grounding rules and facts, the recent
// history, and the question.
func ChatMessages(p *FactPack, history []Message, question string) []Message {
	sys := fmt.Sprintf("You are a careful equity research assistant for the Colombo Stock Exchange, answering questions about %s (%s).\n%s\n"+
		"- Answer the question asked, briefly. Earlier answers may cite facts by the same ids.\n\nFacts:\n%s",
		p.Subject, p.Title, groundingRules, p.Render())
	msgs := []Message{{Role: "system", Content: sys}}
	if len(history) > MaxChatHistory {
		history = history[len(history)-MaxChatHistory:]
	}
	for _, m := range history {
		if m.Role == "user" || m.Role == "assistant" {
			msgs = append(msgs, Message{Role: m.Role, Content: m.Content})
		}
	}
	return append(msgs, Message{Role: "user", Content: question})
}

// Chat answers a question from the pack. Without a model (or when the request fails) it returns
// a labelled lookup of the facts that match the question's words, never an empty reply.
func Chat(ctx context.Context, cfg Config, p *FactPack, history []Message, question string) ChatReply {
	if cfg.Enabled() && len(p.Facts) > 0 {
		text, err := Complete(ctx, cfg, ChatMessages(p, history, question))
		if err == nil && strings.TrimSpace(text) != "" {
			r := ChatReply{Text: strings.TrimSpace(text), UsedLLM: true, Model: cfg.Model, Label: "AI answer"}
			r.Citations, r.Unknown = ParseCitations(r.Text, p)
			return r
		}
		reason := "AI model returned an empty reply."
		if err != nil {
			reason = "AI request failed: " + err.Error()
		}
		r := FactLookup(p, question)
		r.Reason = reason
		return r
	}
	r := FactLookup(p, question)
	if len(p.Facts) == 0 {
		r.Reason = "No stored data for this subject yet."
	} else {
		r.Reason = NotConfiguredReason
	}
	return r
}

var lookupStop = map[string]bool{"the": true, "a": true, "an": true, "of": true, "is": true, "are": true, "what": true,
	"how": true, "and": true, "or": true, "for": true, "to": true, "in": true, "on": true, "its": true, "it": true,
	"does": true, "do": true, "has": true, "have": true, "this": true, "that": true, "with": true, "vs": true,
	"me": true, "tell": true, "about": true, "show": true, "much": true, "many": true, "was": true, "were": true,
	"company": true, "stock": true, "share": true, "shares": true}

// synonyms widen the lookup to the labels the fact pack uses.
var lookupSynonyms = map[string][]string{
	"profit": {"pat", "earnings", "profit"}, "earnings": {"eps", "profit"}, "sales": {"revenue"}, "revenue": {"revenue"},
	"dividend": {"dividend", "dps", "yield", "xd"}, "dividends": {"dividend", "dps", "yield", "xd"}, "yield": {"yield"},
	"valuation": {"p/e", "p/b", "graham", "valuation", "median"}, "cheap": {"p/e", "p/b", "valuation"},
	"expensive": {"p/e", "p/b", "valuation"}, "owners": {"holders", "top", "foreign", "float"},
	"ownership": {"holders", "top", "foreign", "float"}, "foreign": {"foreign"}, "debt": {"debt", "leverage", "gearing"},
	"news": {"news"}, "events": {"events", "agm", "egm", "xd", "results", "rights"}, "agm": {"agm"},
	"results": {"results", "revenue", "profit"}, "price": {"price", "close", "market"}, "roe": {"roe", "return on equity"},
}

func tokens(s string) []string {
	f := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '/'
	})
	var out []string
	for _, w := range f {
		if len(w) > 1 && !lookupStop[w] {
			out = append(out, w)
		}
	}
	return out
}

// FactLookup is the no-model chat answer: the facts whose section or label match the question.
func FactLookup(p *FactPack, question string) ChatReply {
	r := ChatReply{Label: "Fact lookup (no AI)", Citations: []Fact{}}
	terms := map[string]bool{}
	for _, w := range tokens(question) {
		terms[w] = true
		for _, s := range lookupSynonyms[w] {
			terms[s] = true
		}
	}
	type scored struct {
		f     Fact
		score int
	}
	var hits []scored
	for _, f := range p.Facts {
		hay := strings.ToLower(f.Section + " " + f.Label + " " + f.Subject)
		score := 0
		for t := range terms {
			if strings.Contains(hay, t) {
				score++
			}
		}
		if score > 0 {
			hits = append(hits, scored{f, score})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	var b strings.Builder
	b.WriteString("_No AI model is configured, so this answer lists the stored facts that match your question._\n\n")
	if len(hits) == 0 {
		var secs []string
		secs = append(secs, orderedSections(p.Facts)...)
		if len(secs) == 0 {
			b.WriteString("There is no stored data for " + p.Subject + " yet.")
		} else {
			b.WriteString("No stored fact matches those words. Data available for " + p.Subject + ": " + strings.Join(secs, ", ") + ".")
		}
		r.Text = b.String()
		return r
	}
	if len(hits) > 12 {
		hits = hits[:12]
	}
	for _, h := range hits {
		fmt.Fprintf(&b, "- %s · %s: %s [%s]\n", h.f.Section, h.f.Label, h.f.Value, h.f.ID)
		r.Citations = append(r.Citations, h.f)
	}
	r.Text = strings.TrimSpace(b.String())
	return r
}

// ExportMessage is one turn of a conversation being exported.
type ExportMessage struct {
	Role      string
	Content   string
	Citations []Fact
	UsedLLM   bool
	Model     string
	At        time.Time
}

// ConversationMarkdown renders a conversation, with each answer's cited facts as its sources.
func ConversationMarkdown(title string, symbols []string, msgs []ExportMessage, exportedAt time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", strings.TrimSpace(title))
	if len(symbols) > 0 {
		fmt.Fprintf(&b, "- Symbols: %s\n", strings.Join(symbols, ", "))
	}
	fmt.Fprintf(&b, "- Exported: %s\n- %s\n\n", exportedAt.UTC().Format("2006-01-02 15:04 UTC"), Disclaimer)
	for _, m := range msgs {
		when := ""
		if !m.At.IsZero() {
			when = " · " + m.At.UTC().Format("2006-01-02 15:04 UTC")
		}
		switch m.Role {
		case "user":
			fmt.Fprintf(&b, "## Question%s\n\n%s\n\n", when, strings.TrimSpace(m.Content))
		default:
			label := "Fact lookup (no AI)"
			if m.UsedLLM {
				label = "AI answer"
				if m.Model != "" {
					label += " (" + m.Model + ")"
				}
			}
			fmt.Fprintf(&b, "## %s%s\n\n%s\n\n", label, when, strings.TrimSpace(m.Content))
			if len(m.Citations) > 0 {
				b.WriteString("**Sources**\n\n")
				for _, f := range m.Citations {
					b.WriteString("- " + FactLine(f) + "\n")
				}
				b.WriteString("\n")
			}
		}
	}
	return strings.TrimSpace(b.String()) + "\n"
}
