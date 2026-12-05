// Package prefs holds the per-user interface preferences that the web app
// and other clients share: for now the UI language.
package prefs

import (
	"errors"
	"net/http"
	"strings"
)

// Supported UI languages (BCP 47 primary subtags).
const (
	LangEnglish = "en"
	LangSinhala = "si"
	LangTamil   = "ta"
)

// DefaultLanguage is used when a user has never chosen one.
const DefaultLanguage = LangEnglish

// ErrUnsupportedLanguage is returned for a language the UI has no catalogue for.
var ErrUnsupportedLanguage = errors.New("unsupported language: use en, si or ta")

// Languages lists the supported languages in display order.
func Languages() []string { return []string{LangEnglish, LangSinhala, LangTamil} }

// NormalizeLanguage maps a client value such as "si", "SI", "si-LK" or
// "ta_LK" to a supported language code.
func NormalizeLanguage(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if i := strings.IndexAny(s, "-_"); i > 0 {
		s = s[:i]
	}
	switch s {
	case LangEnglish, LangSinhala, LangTamil:
		return s, nil
	}
	return "", ErrUnsupportedLanguage
}

// LanguageHeader carries the interface language on every web API request.
const LanguageHeader = "X-UI-Language"

// RequestLanguage returns the interface language a request was made in, from the
// X-UI-Language header, falling back to English for a missing or unsupported value.
func RequestLanguage(r *http.Request) string {
	if r == nil {
		return DefaultLanguage
	}
	lang, err := NormalizeLanguage(r.Header.Get(LanguageHeader))
	if err != nil {
		return DefaultLanguage
	}
	return lang
}
