package prefs

import (
	"errors"
	"testing"
)

func TestNormalizeLanguage(t *testing.T) {
	cases := map[string]string{
		"en": "en", "si": "si", "ta": "ta",
		" SI ": "si", "si-LK": "si", "ta_LK": "ta", "EN-us": "en",
	}
	for in, want := range cases {
		got, err := NormalizeLanguage(in)
		if err != nil || got != want {
			t.Errorf("NormalizeLanguage(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "fr", "-si", "sinhala", "tam"} {
		if _, err := NormalizeLanguage(bad); !errors.Is(err, ErrUnsupportedLanguage) {
			t.Errorf("NormalizeLanguage(%q) err = %v; want ErrUnsupportedLanguage", bad, err)
		}
	}
	if len(Languages()) != 3 || Languages()[0] != DefaultLanguage {
		t.Errorf("Languages() = %v", Languages())
	}
}
