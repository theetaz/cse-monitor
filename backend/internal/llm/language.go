package llm

import "strings"

// Answer languages the interface offers besides English (see internal/prefs).
var answerLanguages = map[string]string{
	"si": "Sinhala",
	"ta": "Tamil",
}

// LanguageInstruction is the system-prompt line that asks the model to answer in the interface
// language. It is empty for English and for unknown codes, so English prompts are unchanged.
// Tickers, names, numbers, citation tags and finance abbreviations stay in Latin script so that
// citations ([F3]) and figures still match the evidence list.
func LanguageInstruction(lang string) string {
	name, ok := answerLanguages[strings.ToLower(strings.TrimSpace(lang))]
	if !ok {
		return ""
	}
	return "Write your answer in " + name + ". Keep ticker symbols, company names, numbers, dates, " +
		"citation tags such as [F3] and abbreviations such as P/E, EPS, NAV and RSI in Latin script. " +
		"Tool calls, tool arguments and any JSON keys stay in English."
}

// WithLang returns a copy of the config that asks for answers in lang ("en", "si" or "ta").
func (c Config) WithLang(lang string) Config {
	c.Lang = strings.ToLower(strings.TrimSpace(lang))
	return c
}

// withLanguage adds the answer-language instruction to the first system message, or prepends a
// system message when there is none. Some OpenAI-compatible providers accept only one leading
// system message, so the instruction is merged rather than appended as a second one.
func withLanguage(messages []Message, lang string) []Message {
	instr := LanguageInstruction(lang)
	if instr == "" {
		return messages
	}
	out := make([]Message, 0, len(messages)+1)
	for i, m := range messages {
		if m.Role == "system" {
			out = append(out, messages[:i]...)
			m.Content = strings.TrimRight(m.Content, "\n") + "\n\n" + instr
			out = append(out, m)
			return append(out, messages[i+1:]...)
		}
	}
	out = append(out, Message{Role: "system", Content: instr})
	return append(out, messages...)
}

// withLanguageWire is withLanguage for the tool-calling wire format.
func withLanguageWire(messages []wireMessage, lang string) []wireMessage {
	instr := LanguageInstruction(lang)
	if instr == "" {
		return messages
	}
	out := make([]wireMessage, 0, len(messages)+1)
	for i, m := range messages {
		if m.Role == "system" {
			out = append(out, messages[:i]...)
			m.Content = strings.TrimRight(m.Content, "\n") + "\n\n" + instr
			out = append(out, m)
			return append(out, messages[i+1:]...)
		}
	}
	out = append(out, wireMessage{Role: "system", Content: instr})
	return append(out, messages...)
}
