package notify

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"strconv"
	"strings"
	"time"
)

// Email sends plain-text plus HTML messages over SMTP.
//
// Environment:
//
//	SMTP_HOST      server host name (required)
//	SMTP_PORT      port (default 587, or 465 when SMTP_TLS=tls)
//	SMTP_USERNAME  login (optional; no authentication when empty)
//	SMTP_PASSWORD  password or app password
//	SMTP_FROM      sender, e.g. "CSE Monitor <alerts@example.com>" (required)
//	SMTP_TLS       starttls (default), tls (implicit TLS, port 465) or none (local relays only)
type Email struct {
	Host     string
	Port     int
	Username string
	password string
	From     *mail.Address
	Mode     string // starttls | tls | none
	// Dial is replaceable in tests.
	Dial    func(ctx context.Context, addr string) (net.Conn, error)
	Timeout time.Duration
}

// EmailFromEnv returns the SMTP configuration, nil when SMTP_HOST is unset, or
// an error when the settings are inconsistent.
func EmailFromEnv() (*Email, error) {
	host := strings.TrimSpace(os.Getenv("SMTP_HOST"))
	if host == "" {
		return nil, nil
	}
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("SMTP_TLS")))
	if mode == "" {
		mode = "starttls"
	}
	if mode != "starttls" && mode != "tls" && mode != "none" {
		return nil, fmt.Errorf("SMTP_TLS must be starttls, tls or none (got %q)", mode)
	}
	port := 587
	if mode == "tls" {
		port = 465
	}
	if p := strings.TrimSpace(os.Getenv("SMTP_PORT")); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n <= 0 || n > 65535 {
			return nil, fmt.Errorf("SMTP_PORT %q is not a port number", p)
		}
		port = n
	}
	from, err := mail.ParseAddress(strings.TrimSpace(os.Getenv("SMTP_FROM")))
	if err != nil {
		return nil, fmt.Errorf("SMTP_FROM must be an address such as \"CSE Monitor <alerts@example.com>\": %v", err)
	}
	return &Email{Host: host, Port: port, Username: strings.TrimSpace(os.Getenv("SMTP_USERNAME")),
		password: os.Getenv("SMTP_PASSWORD"), From: from, Mode: mode}, nil
}

// NewEmail builds a sender (used by tests and tools).
func NewEmail(host string, port int, from, mode, user, password string) (*Email, error) {
	addr, err := mail.ParseAddress(from)
	if err != nil {
		return nil, err
	}
	return &Email{Host: host, Port: port, From: addr, Mode: mode, Username: user, password: password}, nil
}

// Channel implements Sender.
func (e *Email) Channel() string { return ChannelEmail }

// ValidateAddress normalises a recipient address (no display name).
func ValidateAddress(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 254 || strings.ContainsAny(raw, "\r\n<>,;") {
		return "", errors.New("enter a single e-mail address")
	}
	a, err := mail.ParseAddress(raw)
	if err != nil || a.Name != "" {
		return "", errors.New("enter a single e-mail address")
	}
	at := strings.LastIndexByte(a.Address, '@')
	if at <= 0 || !strings.Contains(a.Address[at:], ".") {
		return "", errors.New("the e-mail address needs a domain such as example.com")
	}
	return strings.ToLower(a.Address[:at]) + strings.ToLower(a.Address[at:]), nil
}

// headerSafe removes characters that could inject headers.
func headerSafe(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == 0 {
			return ' '
		}
		return r
	}, s)
}

// EmailHTML renders the HTML part of a message: a single, simple card that
// reads well in dark and light mail clients.
func EmailHTML(m Message) string {
	var b strings.Builder
	b.WriteString(`<!doctype html><html><body style="margin:0;padding:16px;background:#f4f4f5;font-family:-apple-system,Segoe UI,Roboto,Helvetica,Arial,sans-serif;color:#18181b">`)
	b.WriteString(`<table role="presentation" width="100%" style="max-width:560px;margin:0 auto;background:#ffffff;border:1px solid #e4e4e7;border-radius:6px"><tr><td style="padding:16px 18px">`)
	b.WriteString(`<div style="font-size:11px;letter-spacing:.08em;text-transform:uppercase;color:#a16207;font-weight:700">CSE Monitor alert</div>`)
	if m.Title != "" {
		b.WriteString(`<h1 style="font-size:17px;line-height:1.35;margin:6px 0 8px">` + htmlEscape(m.Title) + `</h1>`)
	}
	if m.Text != "" && m.Text != m.Title {
		for _, line := range strings.Split(m.Text, "\n") {
			b.WriteString(`<p style="font-size:14px;line-height:1.5;margin:0 0 6px">` + htmlEscape(line) + `</p>`)
		}
	}
	if m.Link != "" {
		b.WriteString(`<p style="margin:14px 0 0"><a href="` + htmlEscape(m.Link) + `" style="display:inline-block;background:#18181b;color:#ffffff;text-decoration:none;font-size:13px;padding:7px 12px;border-radius:4px">Open in CSE Monitor</a></p>`)
	}
	if m.Footer != "" {
		b.WriteString(`<p style="font-size:11px;color:#71717a;margin:16px 0 0">` + htmlEscape(m.Footer) + `</p>`)
	}
	b.WriteString(`</td></tr></table></body></html>`)
	return b.String()
}

// BuildMIME assembles a multipart/alternative message.
func (e *Email) BuildMIME(to string, m Message, now time.Time) ([]byte, error) {
	var buf bytes.Buffer
	var rb [12]byte
	if _, err := rand.Read(rb[:]); err != nil {
		return nil, err
	}
	boundary := "cse-" + hex.EncodeToString(rb[:])
	domain := e.From.Address[strings.LastIndexByte(e.From.Address, '@')+1:]
	subject := m.Title
	if subject == "" {
		subject = "CSE Monitor alert"
	}
	h := textproto.MIMEHeader{}
	h.Set("From", e.From.String())
	h.Set("To", to)
	h.Set("Subject", mime.QEncoding.Encode("utf-8", headerSafe(truncate(subject, 180))))
	h.Set("Date", now.Format(time.RFC1123Z))
	h.Set("Message-ID", fmt.Sprintf("<%s@%s>", hex.EncodeToString(rb[:]), domain))
	h.Set("MIME-Version", "1.0")
	h.Set("Content-Type", `multipart/alternative; boundary="`+boundary+`"`)
	h.Set("Auto-Submitted", "auto-generated")
	for _, k := range []string{"From", "To", "Subject", "Date", "Message-ID", "MIME-Version", "Auto-Submitted", "Content-Type"} {
		fmt.Fprintf(&buf, "%s: %s\r\n", k, h.Get(k))
	}
	buf.WriteString("\r\n")
	part := func(ctype, body string) error {
		fmt.Fprintf(&buf, "--%s\r\nContent-Type: %s; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n", boundary, ctype)
		w := quotedprintable.NewWriter(&buf)
		if _, err := w.Write([]byte(strings.ReplaceAll(body, "\n", "\r\n"))); err != nil {
			return err
		}
		if err := w.Close(); err != nil {
			return err
		}
		buf.WriteString("\r\n")
		return nil
	}
	if err := part("text/plain", PlainText(m)); err != nil {
		return nil, err
	}
	if err := part("text/html", EmailHTML(m)); err != nil {
		return nil, err
	}
	fmt.Fprintf(&buf, "--%s--\r\n", boundary)
	return buf.Bytes(), nil
}

// Send implements Sender; target is the recipient address.
func (e *Email) Send(ctx context.Context, target string, m Message) (string, error) {
	to, err := ValidateAddress(target)
	if err != nil {
		return "", Permanent(err)
	}
	body, err := e.BuildMIME(to, m, time.Now())
	if err != nil {
		return "", Permanent(err)
	}
	if err := e.deliver(ctx, to, body); err != nil {
		return "", err
	}
	return "accepted by " + e.Host, nil
}

func (e *Email) deliver(ctx context.Context, to string, body []byte) error {
	timeout := e.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	addr := net.JoinHostPort(e.Host, strconv.Itoa(e.Port))
	dial := e.Dial
	if dial == nil {
		d := &net.Dialer{Timeout: 10 * time.Second}
		dial = func(ctx context.Context, addr string) (net.Conn, error) { return d.DialContext(ctx, "tcp", addr) }
	}
	conn, err := dial(ctx, addr)
	if err != nil {
		return &Error{Err: fmt.Errorf("smtp connect: %v", err)}
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	tlsCfg := &tls.Config{ServerName: e.Host, MinVersion: tls.VersionTLS12}
	if e.Mode == "tls" {
		conn = tls.Client(conn, tlsCfg)
	}
	c, err := smtp.NewClient(conn, e.Host)
	if err != nil {
		conn.Close()
		return &Error{Err: fmt.Errorf("smtp greeting: %v", err)}
	}
	defer c.Close()
	if e.Mode == "starttls" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return Permanent(errors.New("smtp server does not offer STARTTLS (set SMTP_TLS=tls or none)"))
		}
		if err := c.StartTLS(tlsCfg); err != nil {
			return &Error{Err: fmt.Errorf("smtp starttls: %v", err)}
		}
	}
	if e.Username != "" {
		if ok, _ := c.Extension("AUTH"); ok {
			if err := c.Auth(smtp.PlainAuth("", e.Username, e.password, e.Host)); err != nil {
				return Permanent(fmt.Errorf("smtp authentication failed: %v", err))
			}
		}
	}
	if err := c.Mail(e.From.Address); err != nil {
		return smtpErr("MAIL FROM", err)
	}
	if err := c.Rcpt(to); err != nil {
		return smtpErr("RCPT TO", err)
	}
	w, err := c.Data()
	if err != nil {
		return smtpErr("DATA", err)
	}
	if _, err := w.Write(body); err != nil {
		return &Error{Err: fmt.Errorf("smtp write: %v", err)}
	}
	if err := w.Close(); err != nil {
		return smtpErr("end of data", err)
	}
	_ = c.Quit()
	return nil
}

// smtpErr: 4xx replies are transient, 5xx permanent.
func smtpErr(stage string, err error) error {
	var te *textproto.Error
	if errors.As(err, &te) && te.Code >= 500 {
		e := &Error{Permanent: true, Err: fmt.Errorf("smtp %s: %d %s", stage, te.Code, te.Msg)}
		if stage == "RCPT TO" && (te.Code == 550 || te.Code == 551 || te.Code == 553) {
			e.Gone = true
		}
		return e
	}
	return &Error{Err: fmt.Errorf("smtp %s: %v", stage, err)}
}
