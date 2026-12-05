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
	"strings"
	"time"
)

// WhatsApp sends messages through the Meta WhatsApp Cloud API or Twilio.
//
// Environment (Meta, WHATSAPP_PROVIDER=meta):
//
//	WHATSAPP_TOKEN            permanent system-user access token
//	WHATSAPP_PHONE_NUMBER_ID  sender phone number id
//	WHATSAPP_TEMPLATE         approved template with one body variable ({{1}}); needed for
//	                          messages outside the 24-hour customer-service window
//	WHATSAPP_TEMPLATE_LANG    template language code (default en_US)
//	WHATSAPP_API_BASE         default https://graph.facebook.com/v21.0
//
// Environment (Twilio, WHATSAPP_PROVIDER=twilio):
//
//	TWILIO_ACCOUNT_SID, TWILIO_AUTH_TOKEN
//	TWILIO_WHATSAPP_FROM      sender number in E.164 (e.g. +14155238886 for the sandbox)
//	TWILIO_CONTENT_SID        optional approved content template with one variable ({{1}})
//	TWILIO_API_BASE           default https://api.twilio.com
//
// WHATSAPP_PROVIDER may be omitted: it is inferred from whichever set of
// variables is present.
type WhatsApp struct {
	Provider string // meta | twilio
	base     string
	token    string // Meta access token or Twilio auth token
	sender   string // Meta phone number id or Twilio from number
	account  string // Twilio account SID
	template string // Meta template name or Twilio content SID
	lang     string
	client   *http.Client
}

// WhatsAppFromEnv returns the configured provider, nil when none is configured,
// or an error when the settings are incomplete.
func WhatsAppFromEnv() (*WhatsApp, error) {
	env := func(k string) string { return strings.TrimSpace(os.Getenv(k)) }
	provider := strings.ToLower(env("WHATSAPP_PROVIDER"))
	if provider == "" {
		switch {
		case env("WHATSAPP_TOKEN") != "" || env("WHATSAPP_PHONE_NUMBER_ID") != "":
			provider = "meta"
		case env("TWILIO_ACCOUNT_SID") != "" || env("TWILIO_WHATSAPP_FROM") != "":
			provider = "twilio"
		default:
			return nil, nil
		}
	}
	switch provider {
	case "none", "off", "disabled":
		return nil, nil
	case "meta":
		w := &WhatsApp{Provider: "meta", base: env("WHATSAPP_API_BASE"), token: env("WHATSAPP_TOKEN"),
			sender: env("WHATSAPP_PHONE_NUMBER_ID"), template: env("WHATSAPP_TEMPLATE"), lang: env("WHATSAPP_TEMPLATE_LANG")}
		if w.token == "" || w.sender == "" {
			return nil, errors.New("WhatsApp (meta) needs WHATSAPP_TOKEN and WHATSAPP_PHONE_NUMBER_ID")
		}
		return w.init(), nil
	case "twilio":
		from := env("TWILIO_WHATSAPP_FROM")
		w := &WhatsApp{Provider: "twilio", base: env("TWILIO_API_BASE"), token: env("TWILIO_AUTH_TOKEN"),
			account: env("TWILIO_ACCOUNT_SID"), template: env("TWILIO_CONTENT_SID")}
		if w.token == "" || w.account == "" || from == "" {
			return nil, errors.New("WhatsApp (twilio) needs TWILIO_ACCOUNT_SID, TWILIO_AUTH_TOKEN and TWILIO_WHATSAPP_FROM")
		}
		p, err := NormalizePhone(strings.TrimPrefix(from, "whatsapp:"))
		if err != nil {
			return nil, fmt.Errorf("TWILIO_WHATSAPP_FROM: %v", err)
		}
		w.sender = p
		return w.init(), nil
	}
	return nil, fmt.Errorf("WHATSAPP_PROVIDER must be meta or twilio (got %q)", provider)
}

// NewWhatsAppMeta and NewWhatsAppTwilio build providers directly (tests, tools).
func NewWhatsAppMeta(base, token, phoneNumberID, template, lang string) *WhatsApp {
	return (&WhatsApp{Provider: "meta", base: base, token: token, sender: phoneNumberID, template: template, lang: lang}).init()
}

func NewWhatsAppTwilio(base, accountSID, authToken, from, contentSID string) *WhatsApp {
	return (&WhatsApp{Provider: "twilio", base: base, account: accountSID, token: authToken, sender: from, template: contentSID}).init()
}

func (w *WhatsApp) init() *WhatsApp {
	if w.base == "" {
		if w.Provider == "meta" {
			w.base = "https://graph.facebook.com/v21.0"
		} else {
			w.base = "https://api.twilio.com"
		}
	}
	w.base = strings.TrimRight(w.base, "/")
	if w.lang == "" {
		w.lang = "en_US"
	}
	w.client = &http.Client{Timeout: 20 * time.Second}
	return w
}

// Channel implements Sender.
func (w *WhatsApp) Channel() string { return ChannelWhatsApp }

// UsesTemplate reports whether business-initiated messages go out as a template.
func (w *WhatsApp) UsesTemplate() bool { return w.template != "" }

// oneLine flattens a message for template variables, which may not contain
// newlines, tabs or long runs of spaces.
func oneLine(m Message) string {
	parts := []string{}
	for _, p := range []string{m.Title, m.Text, m.Link} {
		p = strings.Join(strings.Fields(p), " ")
		if p != "" && (len(parts) == 0 || parts[len(parts)-1] != p) {
			parts = append(parts, p)
		}
	}
	return truncate(strings.Join(parts, " · "), 900)
}

// Send implements Sender; target is the recipient's E.164 number.
func (w *WhatsApp) Send(ctx context.Context, target string, m Message) (string, error) {
	to, err := NormalizePhone(target)
	if err != nil {
		return "", Permanent(err)
	}
	if w.Provider == "twilio" {
		return w.sendTwilio(ctx, to, m)
	}
	return w.sendMeta(ctx, to, m)
}

func (w *WhatsApp) do(req *http.Request) (int, []byte, error) {
	resp, err := w.client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return 0, nil, &Error{Err: fmt.Errorf("whatsapp: %v", err)}
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	return resp.StatusCode, b, nil
}

func (w *WhatsApp) sendMeta(ctx context.Context, to string, m Message) (string, error) {
	body := map[string]any{"messaging_product": "whatsapp", "recipient_type": "individual", "to": strings.TrimPrefix(to, "+")}
	if w.template != "" {
		body["type"] = "template"
		body["template"] = map[string]any{
			"name":     w.template,
			"language": map[string]string{"code": w.lang},
			"components": []any{map[string]any{"type": "body", "parameters": []any{
				map[string]string{"type": "text", "text": oneLine(m)},
			}}},
		}
	} else {
		body["type"] = "text"
		body["text"] = map[string]any{"body": truncate(PlainText(m), 4000), "preview_url": false}
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.base+"/"+url.PathEscape(w.sender)+"/messages", bytes.NewReader(b))
	if err != nil {
		return "", Permanent(errors.New("invalid WHATSAPP_API_BASE"))
	}
	req.Header.Set("Authorization", "Bearer "+w.token)
	req.Header.Set("Content-Type", "application/json")
	status, raw, err := w.do(req)
	if err != nil {
		return "", err
	}
	var r struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
		Error *struct {
			Message string `json:"message"`
			Code    int    `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &r)
	if status >= 200 && status < 300 && r.Error == nil {
		if len(r.Messages) > 0 {
			return "message " + r.Messages[0].ID, nil
		}
		return "accepted", nil
	}
	msg := http.StatusText(status)
	code := 0
	if r.Error != nil {
		msg, code = r.Error.Message, r.Error.Code
	}
	e := &Error{Err: fmt.Errorf("whatsapp (meta) %d: %s", code, msg)}
	switch code {
	case 131026, 131030, 131021: // undeliverable, not an allowed recipient, sender = recipient
		e.Gone = true
	case 131047: // outside the 24-hour window
		e.Permanent = true
		e.Err = fmt.Errorf("whatsapp (meta): the 24-hour window is closed; configure WHATSAPP_TEMPLATE with an approved template")
	case 4, 80007, 130429, 131048, 131056: // throughput / rate limits
	default:
		if status != http.StatusTooManyRequests && status < 500 {
			e.Permanent = true
		}
	}
	return "", e
}

func (w *WhatsApp) sendTwilio(ctx context.Context, to string, m Message) (string, error) {
	form := url.Values{}
	form.Set("From", "whatsapp:"+w.sender)
	form.Set("To", "whatsapp:"+to)
	if w.template != "" {
		vars, _ := json.Marshal(map[string]string{"1": oneLine(m)})
		form.Set("ContentSid", w.template)
		form.Set("ContentVariables", string(vars))
	} else {
		form.Set("Body", truncate(PlainText(m), 1500))
	}
	endpoint := w.base + "/2010-04-01/Accounts/" + url.PathEscape(w.account) + "/Messages.json"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", Permanent(errors.New("invalid TWILIO_API_BASE"))
	}
	req.SetBasicAuth(w.account, w.token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	status, raw, err := w.do(req)
	if err != nil {
		return "", err
	}
	var r struct {
		SID     string `json:"sid"`
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(raw, &r)
	if status >= 200 && status < 300 {
		return "message " + r.SID, nil
	}
	msg := r.Message
	if msg == "" {
		msg = http.StatusText(status)
	}
	e := &Error{Err: fmt.Errorf("whatsapp (twilio) %d: %s", r.Code, msg)}
	switch {
	case r.Code == 21211 || r.Code == 21614 || r.Code == 63003: // invalid / non-WhatsApp number
		e.Gone = true
	case r.Code == 63016:
		e.Permanent = true
		e.Err = errors.New("whatsapp (twilio): outside the 24-hour window; configure TWILIO_CONTENT_SID with an approved template")
	case status == http.StatusTooManyRequests || status >= 500:
	default:
		e.Permanent = true
	}
	return "", e
}
