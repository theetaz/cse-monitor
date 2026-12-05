package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Telegram sends messages through a Telegram bot (https://core.telegram.org/bots/api).
//
// Environment:
//
//	TELEGRAM_BOT_TOKEN       bot token from @BotFather (required)
//	TELEGRAM_BOT_USERNAME    bot @username for /start deep links (optional; read with getMe when empty)
//	TELEGRAM_WEBHOOK_SECRET  when set, updates arrive on POST /api/v1/channels/telegram/webhook with this
//	                         secret token and the server does not long-poll getUpdates
//	TELEGRAM_API_BASE        API base URL (default https://api.telegram.org; for tests and local Bot API servers)
type Telegram struct {
	token   string
	base    string
	client  *http.Client
	secret  string
	mu      sync.Mutex
	botName string
}

// TelegramFromEnv returns the configured bot, or nil when TELEGRAM_BOT_TOKEN is unset.
func TelegramFromEnv() *Telegram {
	tok := strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN"))
	if tok == "" {
		return nil
	}
	t := NewTelegram(tok, strings.TrimSpace(os.Getenv("TELEGRAM_API_BASE")))
	t.botName = strings.TrimPrefix(strings.TrimSpace(os.Getenv("TELEGRAM_BOT_USERNAME")), "@")
	t.secret = strings.TrimSpace(os.Getenv("TELEGRAM_WEBHOOK_SECRET"))
	return t
}

// NewTelegram builds a client for token against base (empty = the public API).
func NewTelegram(token, base string) *Telegram {
	if base == "" {
		base = "https://api.telegram.org"
	}
	return &Telegram{token: token, base: strings.TrimRight(base, "/"), client: &http.Client{Timeout: 40 * time.Second}}
}

// Channel implements Sender.
func (t *Telegram) Channel() string { return ChannelTelegram }

// WebhookSecret is the secret Telegram must send in X-Telegram-Bot-Api-Secret-Token
// ("" when the server long-polls instead).
func (t *Telegram) WebhookSecret() string { return t.secret }

type tgResponse struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	ErrorCode   int             `json:"error_code"`
	Description string          `json:"description"`
	Parameters  struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

// call posts a Bot API method. The token is part of the URL, so transport
// errors are reduced to their cause and never include the URL.
func (t *Telegram) call(ctx context.Context, method string, body any, out any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return Permanent(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.base+"/bot"+t.token+"/"+method, bytes.NewReader(b))
	if err != nil {
		return Permanent(errors.New("invalid Telegram API base URL"))
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return &Error{Err: fmt.Errorf("telegram %s: %v", method, err)}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var r tgResponse
	if err := json.Unmarshal(raw, &r); err != nil {
		return classifyHTTP(resp.StatusCode, "unreadable Telegram response")
	}
	if !r.OK {
		desc := r.Description
		if desc == "" {
			desc = http.StatusText(resp.StatusCode)
		}
		e := &Error{Err: fmt.Errorf("telegram %s: %s", method, desc)}
		code := r.ErrorCode
		if code == 0 {
			code = resp.StatusCode
		}
		switch {
		case code == http.StatusTooManyRequests:
			e.RetryAfter = time.Duration(r.Parameters.RetryAfter) * time.Second
		case code >= 500:
		case code == http.StatusForbidden,
			code == http.StatusBadRequest && strings.Contains(strings.ToLower(desc), "chat not found"):
			e.Gone = true
		default:
			e.Permanent = true
		}
		return e
	}
	if out != nil {
		if err := json.Unmarshal(r.Result, out); err != nil {
			return Permanent(fmt.Errorf("telegram %s: unexpected result", method))
		}
	}
	return nil
}

// TelegramHTML renders a message with Telegram's HTML formatting.
func TelegramHTML(m Message) string {
	var b strings.Builder
	if m.Title != "" {
		b.WriteString("<b>" + htmlEscape(truncate(m.Title, 200)) + "</b>\n")
	}
	if m.Text != "" && m.Text != m.Title {
		b.WriteString(htmlEscape(truncate(m.Text, 3000)) + "\n")
	}
	if m.Link != "" {
		b.WriteString(`<a href="` + htmlEscape(m.Link) + `">Open in CSE Monitor</a>` + "\n")
	}
	if m.Footer != "" {
		b.WriteString("<i>" + htmlEscape(m.Footer) + "</i>")
	}
	return strings.TrimSpace(b.String())
}

// Send implements Sender; target is the numeric chat id.
func (t *Telegram) Send(ctx context.Context, target string, m Message) (string, error) {
	return t.SendHTML(ctx, target, TelegramHTML(m))
}

// SendHTML sends an HTML-formatted text message to chatID.
func (t *Telegram) SendHTML(ctx context.Context, chatID, text string) (string, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(chatID), 10, 64)
	if err != nil {
		return "", Permanent(errors.New("telegram chat id is not numeric"))
	}
	var res struct {
		MessageID int64 `json:"message_id"`
	}
	err = t.call(ctx, "sendMessage", map[string]any{
		"chat_id":              id,
		"text":                 text,
		"parse_mode":           "HTML",
		"link_preview_options": map[string]any{"is_disabled": true},
	}, &res)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("message %d", res.MessageID), nil
}

// BotUsername returns the bot's @username, asking getMe once when it was not configured.
func (t *Telegram) BotUsername(ctx context.Context) string {
	t.mu.Lock()
	name := t.botName
	t.mu.Unlock()
	if name != "" {
		return name
	}
	var me struct {
		Username string `json:"username"`
	}
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := t.call(cctx, "getMe", map[string]any{}, &me); err != nil || me.Username == "" {
		return ""
	}
	t.mu.Lock()
	t.botName = me.Username
	t.mu.Unlock()
	return me.Username
}

// DeepLink is the t.me link that opens the bot with /start <code>.
func (t *Telegram) DeepLink(ctx context.Context, code string) string {
	name := t.BotUsername(ctx)
	if name == "" {
		return ""
	}
	return "https://t.me/" + url.PathEscape(name) + "?start=" + url.QueryEscape(code)
}

// Update is the subset of a Telegram update the server handles.
type Update struct {
	UpdateID int64 `json:"update_id"`
	Message  *struct {
		Text string `json:"text"`
		Chat struct {
			ID        int64  `json:"id"`
			Type      string `json:"type"`
			Username  string `json:"username"`
			FirstName string `json:"first_name"`
			Title     string `json:"title"`
		} `json:"chat"`
	} `json:"message"`
}

// GetUpdates long-polls for new messages after offset.
func (t *Telegram) GetUpdates(ctx context.Context, offset int64, timeout time.Duration) ([]Update, error) {
	var ups []Update
	err := t.call(ctx, "getUpdates", map[string]any{
		"offset":          offset,
		"timeout":         int(timeout.Seconds()),
		"allowed_updates": []string{"message"},
	}, &ups)
	return ups, err
}

// Command is a parsed bot command from a private chat.
type Command struct {
	Name    string // start | stop | status | help | "" (not a command)
	Arg     string
	ChatID  string
	Label   string // @username or first name, for display
	Private bool
}

// ParseCommand extracts the command of an update ("/start CODE", "/stop@bot").
func ParseCommand(u Update) Command {
	if u.Message == nil {
		return Command{}
	}
	c := Command{ChatID: strconv.FormatInt(u.Message.Chat.ID, 10), Private: u.Message.Chat.Type == "private"}
	switch {
	case u.Message.Chat.Username != "":
		c.Label = "@" + u.Message.Chat.Username
	case u.Message.Chat.FirstName != "":
		c.Label = u.Message.Chat.FirstName
	default:
		c.Label = u.Message.Chat.Title
	}
	text := strings.TrimSpace(u.Message.Text)
	if !strings.HasPrefix(text, "/") {
		return c
	}
	fields := strings.Fields(text)
	name := strings.ToLower(strings.TrimPrefix(fields[0], "/"))
	if i := strings.IndexByte(name, '@'); i >= 0 {
		name = name[:i]
	}
	c.Name = name
	if len(fields) > 1 {
		c.Arg = fields[1]
	}
	return c
}
