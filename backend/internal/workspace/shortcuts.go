package workspace

import (
	"regexp"
	"sort"
	"strings"
)

// Keyboard shortcut bindings (row U10). The web app owns the catalogue of
// actions and their defaults; the backend stores a user's overrides after
// checking that every combination is well formed, unique and not one the
// browser reserves.
//
// A combination is written as modifiers then a key, joined by "+", with the
// modifiers in the order Mod, Ctrl, Alt, Shift. Mod is Cmd on macOS and Ctrl
// elsewhere. Letter keys are lower case ("Shift+s"), digits are the digit row
// ("Shift+1"), punctuation is the produced character ("?", "[") and named
// keys use the KeyboardEvent.key name ("ArrowDown", "F2").

var (
	actionIDRe = regexp.MustCompile(`^[a-z][A-Za-z0-9]*(\.[A-Za-z0-9]+){0,3}$`)
	namedKeys  = map[string]bool{
		"ArrowUp": true, "ArrowDown": true, "ArrowLeft": true, "ArrowRight": true,
		"PageUp": true, "PageDown": true, "Home": true, "End": true, "Backspace": true, "Delete": true, "Insert": true,
		"F1": true, "F2": true, "F3": true, "F4": true, "F6": true, "F7": true, "F8": true, "F9": true, "F10": true,
	}
	punctKeys = "`-=[]\\;,./?!@#$%^&*()_+{}|:<>~\""
	modOrder  = []string{"Mod", "Ctrl", "Alt", "Shift"}
)

// Reserved lists combinations the browser or operating system keeps (tabs,
// windows, zoom, find, history, editing and focus movement). Binding one of
// them would either never fire or break expected browser behaviour.
var Reserved = map[string]string{
	"Mod+t": "new tab", "Mod+Shift+t": "reopen tab", "Mod+w": "close tab", "Mod+Shift+w": "close window",
	"Mod+n": "new window", "Mod+Shift+n": "private window", "Mod+q": "quit", "Mod+r": "reload",
	"Mod+Shift+r": "hard reload", "Mod+l": "address bar", "Mod+p": "print", "Mod+s": "save page",
	"Mod+f": "find", "Mod+g": "find next", "Mod+d": "bookmark", "Mod+h": "history", "Mod+j": "downloads",
	"Mod+o": "open file", "Mod+u": "view source", "Mod+=": "zoom in", "Mod+-": "zoom out", "Mod+0": "reset zoom",
	"Mod+c": "copy", "Mod+v": "paste", "Mod+x": "cut", "Mod+a": "select all", "Mod+z": "undo",
	"Mod+Shift+z": "redo", "Mod+y": "redo", "Mod+Shift+i": "developer tools", "Mod+Shift+j": "console",
	"Mod+Shift+c": "inspect element", "Mod+Shift+Delete": "clear browsing data", "Mod+Shift+b": "bookmarks bar",
	"Alt+ArrowLeft": "back", "Alt+ArrowRight": "forward", "Alt+d": "address bar", "Alt+f": "browser menu",
	"Alt+e": "browser menu", "Alt+Home": "home page", "F1": "help", "Escape": "closes dialogs",
	"'": "quick find (Firefox)",
}

func init() {
	for d := 1; d <= 9; d++ {
		k := "Mod+" + string(rune('0'+d))
		Reserved[k] = "switch tab"
		Reserved["Ctrl+"+string(rune('0'+d))] = "switch tab"
	}
}

// NormalizeCombo parses a combination and returns its canonical spelling.
func NormalizeCombo(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", invalid("empty key combination")
	}
	var parts []string
	if raw == "+" {
		parts = []string{"+"}
	} else if strings.HasSuffix(raw, "++") {
		parts = append(strings.Split(strings.TrimSuffix(raw, "++"), "+"), "+")
	} else {
		parts = strings.Split(raw, "+")
	}
	key := parts[len(parts)-1]
	mods := map[string]bool{}
	for _, m := range parts[:len(parts)-1] {
		switch strings.ToLower(m) {
		case "mod", "cmd", "meta":
			mods["Mod"] = true
		case "ctrl", "control":
			mods["Ctrl"] = true
		case "alt", "option":
			mods["Alt"] = true
		case "shift":
			mods["Shift"] = true
		default:
			return "", invalid("unknown modifier %q in %q", m, raw)
		}
	}
	switch {
	case len(key) == 1 && key[0] >= 'A' && key[0] <= 'Z':
		// An upper-case letter is the letter with Shift.
		key = strings.ToLower(key)
		mods["Shift"] = true
	case len(key) == 1 && ((key[0] >= 'a' && key[0] <= 'z') || (key[0] >= '0' && key[0] <= '9')):
	case len(key) == 1 && strings.Contains(punctKeys, key):
		// A produced punctuation character already implies any Shift.
		delete(mods, "Shift")
	case namedKeys[key] || key == "Escape" || key == "Enter" || key == "Tab" || key == "F5" || key == "F11" || key == "F12":
	case strings.EqualFold(key, "space") || key == " ":
		key = "Space"
	default:
		return "", invalid("unknown key %q in %q", key, raw)
	}
	var b strings.Builder
	for _, m := range modOrder {
		if mods[m] {
			b.WriteString(m)
			b.WriteByte('+')
		}
	}
	b.WriteString(key)
	return b.String(), nil
}

// CheckCombo normalises a combination and rejects reserved and unsafe ones.
func CheckCombo(raw string) (string, error) {
	c, err := NormalizeCombo(raw)
	if err != nil {
		return "", err
	}
	if why, ok := Reserved[c]; ok {
		return "", invalid("%s is reserved by the browser (%s)", c, why)
	}
	switch c {
	case "Tab", "Shift+Tab", "Enter", "Space", "Shift+Space", "F5", "F11", "F12", "Ctrl+Tab", "Ctrl+Shift+Tab", "Mod+Tab":
		return "", invalid("%s moves focus or controls the browser and cannot be bound", c)
	}
	return c, nil
}

// SanitizeBindings validates a map of action id to combination. An empty
// combination unbinds the action. Two actions may not share a combination.
func SanitizeBindings(in map[string]string) (map[string]string, error) {
	if len(in) > MaxBindings {
		return nil, invalid("at most %d shortcut bindings", MaxBindings)
	}
	out := make(map[string]string, len(in))
	owner := map[string]string{}
	ids := make([]string, 0, len(in))
	for id := range in {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if !actionIDRe.MatchString(id) || len(id) > 48 {
			return nil, invalid("action id %q is invalid", id)
		}
		raw := in[id]
		if strings.TrimSpace(raw) == "" {
			out[id] = ""
			continue
		}
		c, err := CheckCombo(raw)
		if err != nil {
			return nil, err
		}
		if prev, dup := owner[c]; dup {
			return nil, invalid("%s is bound to both %s and %s", c, prev, id)
		}
		owner[c] = id
		out[id] = c
	}
	return out, nil
}
