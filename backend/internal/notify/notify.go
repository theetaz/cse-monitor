// Package notify sends alert notifications to external channels: Telegram
// (bot API), e-mail (SMTP) and WhatsApp (Meta WhatsApp Cloud API or Twilio).
// Every provider is configured from environment variables and is disabled
// when its settings are missing. Secrets (bot token, SMTP password, provider
// tokens) stay in this package; nothing here is ever serialised to clients.
//
// Providers do no queueing or retrying themselves: they make one attempt and
// classify failures (see Error), and the caller's delivery queue decides
// whether and when to retry.
package notify

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Channel names. They are stored in rules, monitors and the delivery queue.
const (
	ChannelTelegram = "telegram"
	ChannelEmail    = "email"
	ChannelWhatsApp = "whatsapp"
	ChannelWebhook  = "webhook"
)

// Channels lists every external channel in display order.
var Channels = []string{ChannelTelegram, ChannelEmail, ChannelWhatsApp, ChannelWebhook}

// IsChannel reports whether name is a known external channel.
func IsChannel(name string) bool {
	for _, c := range Channels {
		if c == name {
			return true
		}
	}
	return false
}

// NormalizeChannels lower-cases, de-duplicates and validates channel names.
func NormalizeChannels(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, c := range in {
		c = strings.ToLower(strings.TrimSpace(c))
		if c == "" || seen[c] {
			continue
		}
		if !IsChannel(c) {
			return nil, fmt.Errorf("unknown channel %q (use telegram, email, whatsapp or webhook)", c)
		}
		seen[c] = true
		out = append(out, c)
	}
	return out, nil
}

// Message is a notification rendered for an external channel.
type Message struct {
	Title  string
	Text   string // plain-text body (may contain newlines)
	Link   string // absolute URL into the app, optional
	Symbol string
	Kind   string
	// Footer is a short line explaining why the user received this message.
	Footer string
}

// Error classifies a failed send.
type Error struct {
	// Permanent failures are not retried (bad request, unknown recipient).
	Permanent bool
	// Gone means the recipient can no longer be reached (bot blocked, number
	// not on WhatsApp): the channel should be switched off until re-linked.
	Gone bool
	// RetryAfter is the provider's requested wait before the next attempt.
	RetryAfter time.Duration
	Err        error
}

func (e *Error) Error() string { return e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

// Permanent wraps err as a permanent failure.
func Permanent(err error) error { return &Error{Permanent: true, Err: err} }

// IsPermanent reports whether err should not be retried.
func IsPermanent(err error) bool {
	var e *Error
	return errors.As(err, &e) && (e.Permanent || e.Gone)
}

// IsGone reports whether the recipient can no longer be reached.
func IsGone(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Gone
}

// RetryAfter returns the provider's requested wait, if any.
func RetryAfter(err error) time.Duration {
	var e *Error
	if errors.As(err, &e) {
		return e.RetryAfter
	}
	return 0
}

// classifyHTTP maps an HTTP status to an error class.
func classifyHTTP(status int, msg string) error {
	err := fmt.Errorf("HTTP %d: %s", status, strings.TrimSpace(msg))
	switch {
	case status == http.StatusTooManyRequests || status >= 500 || status == http.StatusRequestTimeout:
		return &Error{Err: err}
	default:
		return &Error{Permanent: true, Err: err}
	}
}

// Sender is one configured provider.
type Sender interface {
	// Channel returns the channel name the provider serves.
	Channel() string
	// Send makes one delivery attempt to target and returns a short detail
	// (provider message id) on success.
	Send(ctx context.Context, target string, m Message) (string, error)
}

// Status describes whether a channel is configured on this server.
type Status struct {
	Channel   string `json:"channel"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
	// Provider names the backend in use (for WhatsApp: meta or twilio).
	Provider string `json:"provider,omitempty"`
	// BotUsername is the Telegram bot's @username (public).
	BotUsername string `json:"botUsername,omitempty"`
}

// PlainText renders a message as plain text.
func PlainText(m Message) string {
	var b strings.Builder
	if m.Title != "" {
		b.WriteString(m.Title)
		b.WriteString("\n")
	}
	if m.Text != "" && m.Text != m.Title {
		b.WriteString(m.Text)
		b.WriteString("\n")
	}
	if m.Link != "" {
		b.WriteString(m.Link)
		b.WriteString("\n")
	}
	if m.Footer != "" {
		b.WriteString("\n")
		b.WriteString(m.Footer)
	}
	return strings.TrimSpace(b.String())
}

// htmlEscape escapes text for Telegram HTML and e-mail HTML bodies.
func htmlEscape(s string) string { return html.EscapeString(s) }

// truncate shortens s to at most n runes, adding an ellipsis.
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 1 {
		return string(r[:n])
	}
	return string(r[:n-1]) + "…"
}

var phoneRE = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

// NormalizePhone converts a phone number to E.164. Sri Lankan local numbers
// (07XXXXXXXX) and numbers without the plus sign are accepted.
func NormalizePhone(raw string) (string, error) {
	s := strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9', r == '+':
			return r
		case r == ' ', r == '-', r == '(', r == ')', r == '.':
			return -1
		}
		return 'x'
	}, strings.TrimSpace(raw))
	if strings.ContainsRune(s, 'x') || s == "" {
		return "", errors.New("phone number may contain only digits, spaces, dashes and a leading +")
	}
	switch {
	case strings.HasPrefix(s, "00"):
		s = "+" + s[2:]
	case strings.HasPrefix(s, "0") && len(s) == 10:
		s = "+94" + s[1:] // Sri Lankan local format
	case !strings.HasPrefix(s, "+"):
		s = "+" + s
	}
	if !phoneRE.MatchString(s) {
		return "", errors.New("enter the number in international format, for example +94771234567")
	}
	return s, nil
}

// MaskPhone hides the middle digits of an E.164 number.
func MaskPhone(p string) string {
	if len(p) < 7 {
		return p
	}
	return p[:4] + strings.Repeat("•", len(p)-7) + p[len(p)-3:]
}

// MaskEmail hides most of the local part of an address.
func MaskEmail(a string) string {
	at := strings.LastIndexByte(a, '@')
	if at <= 0 {
		return a
	}
	local, domain := a[:at], a[at:]
	if len(local) <= 2 {
		return local[:1] + "•" + domain
	}
	return local[:2] + strings.Repeat("•", min(len(local)-2, 6)) + domain
}
