package notify

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNormalizePhone(t *testing.T) {
	cases := map[string]string{
		"0771234567":        "+94771234567",
		"+94 77 123 4567":   "+94771234567",
		"0094771234567":     "+94771234567",
		"94771234567":       "+94771234567",
		"+1 (415) 523-8886": "+14155238886",
	}
	for in, want := range cases {
		got, err := NormalizePhone(in)
		if err != nil || got != want {
			t.Errorf("NormalizePhone(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "abc", "+12", "077-123x", "+0771234567"} {
		if _, err := NormalizePhone(bad); err == nil {
			t.Errorf("NormalizePhone(%q) accepted", bad)
		}
	}
	if m := MaskPhone("+94771234567"); m != "+947•••••567" {
		t.Errorf("MaskPhone = %q", m)
	}
}

func TestValidateAddressAndMask(t *testing.T) {
	if a, err := ValidateAddress(" Investor@Example.COM "); err != nil || a != "investor@example.com" {
		t.Fatalf("ValidateAddress = %q, %v", a, err)
	}
	for _, bad := range []string{"", "a@b", "x@y.com, z@y.com", "Name <x@y.com>", "x@y.com\r\nBcc: z@y.com"} {
		if _, err := ValidateAddress(bad); err == nil {
			t.Errorf("ValidateAddress(%q) accepted", bad)
		}
	}
	if m := MaskEmail("investor@example.com"); m != "in••••••@example.com" {
		t.Errorf("MaskEmail = %q", m)
	}
}

func TestNormalizeChannels(t *testing.T) {
	got, err := NormalizeChannels([]string{"Telegram", "email", "telegram", " "})
	if err != nil || strings.Join(got, ",") != "telegram,email" {
		t.Fatalf("NormalizeChannels = %v, %v", got, err)
	}
	if _, err := NormalizeChannels([]string{"sms"}); err == nil {
		t.Fatal("unknown channel accepted")
	}
}

func TestTelegramSendAndErrors(t *testing.T) {
	var mu sync.Mutex
	var got map[string]any
	status := http.StatusOK
	reply := `{"ok":true,"result":{"message_id":42}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/botTOKEN123/sendMessage" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	defer srv.Close()
	tg := NewTelegram("TOKEN123", srv.URL)
	ctx := context.Background()

	detail, err := tg.Send(ctx, "12345", Message{Title: "JKH.N0000 above 200", Text: "Price 201 > 200 & rising", Link: "https://x.test/?stock=JKH.N0000"})
	if err != nil || detail != "message 42" {
		t.Fatalf("Send = %q, %v", detail, err)
	}
	if got["chat_id"].(float64) != 12345 || got["parse_mode"] != "HTML" {
		t.Fatalf("payload = %v", got)
	}
	text := got["text"].(string)
	if !strings.Contains(text, "<b>JKH.N0000 above 200</b>") || !strings.Contains(text, "&amp; rising") {
		t.Fatalf("text not escaped/formatted: %q", text)
	}

	status, reply = http.StatusForbidden, `{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by the user"}`
	_, err = tg.Send(ctx, "12345", Message{Title: "x"})
	if !IsGone(err) || !IsPermanent(err) {
		t.Fatalf("blocked bot should be gone: %v", err)
	}
	status, reply = http.StatusTooManyRequests, `{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":7}}`
	_, err = tg.Send(ctx, "12345", Message{Title: "x"})
	if IsPermanent(err) || RetryAfter(err) != 7*time.Second {
		t.Fatalf("429 should be transient with retry_after: %v", err)
	}
	status, reply = http.StatusBadGateway, `bad gateway`
	_, err = tg.Send(ctx, "12345", Message{Title: "x"})
	if err == nil || IsPermanent(err) {
		t.Fatalf("5xx should be transient: %v", err)
	}
	if strings.Contains(err.Error(), "TOKEN123") {
		t.Fatalf("error leaks the token: %v", err)
	}
	if _, err := tg.Send(ctx, "not-a-number", Message{Title: "x"}); !IsPermanent(err) {
		t.Fatalf("bad chat id should be permanent: %v", err)
	}
}

func TestTelegramTransportErrorHidesToken(t *testing.T) {
	tg := NewTelegram("SECRET:TOKEN", "http://127.0.0.1:1")
	_, err := tg.Send(context.Background(), "1", Message{Title: "x"})
	if err == nil || strings.Contains(err.Error(), "SECRET") || IsPermanent(err) {
		t.Fatalf("transport error = %v", err)
	}
}

func TestTelegramDeepLinkAndCommands(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/botT/getMe":
			_, _ = io.WriteString(w, `{"ok":true,"result":{"username":"cse_alerts_bot"}}`)
		case "/botT/getUpdates":
			_, _ = io.WriteString(w, `{"ok":true,"result":[{"update_id":9,"message":{"text":"/start@cse_alerts_bot ABC123","chat":{"id":77,"type":"private","username":"kamal"}}}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	tg := NewTelegram("T", srv.URL)
	ctx := context.Background()
	if link := tg.DeepLink(ctx, "ABC123"); link != "https://t.me/cse_alerts_bot?start=ABC123" {
		t.Fatalf("DeepLink = %q", link)
	}
	ups, err := tg.GetUpdates(ctx, 0, time.Second)
	if err != nil || len(ups) != 1 {
		t.Fatalf("GetUpdates = %v, %v", ups, err)
	}
	c := ParseCommand(ups[0])
	if c.Name != "start" || c.Arg != "ABC123" || c.ChatID != "77" || c.Label != "@kamal" || !c.Private {
		t.Fatalf("ParseCommand = %+v", c)
	}
}

func TestWhatsAppMeta(t *testing.T) {
	var body map[string]any
	var auth string
	reply, status := `{"messages":[{"id":"wamid.1"}]}`, http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/PNID/messages" {
			http.NotFound(w, r)
			return
		}
		auth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	defer srv.Close()
	ctx := context.Background()
	wa := NewWhatsAppMeta(srv.URL, "TOK", "PNID", "", "")
	d, err := wa.Send(ctx, "0771234567", Message{Title: "Alert", Text: "line1\nline2"})
	if err != nil || d != "message wamid.1" || auth != "Bearer TOK" {
		t.Fatalf("Send = %q, %v (auth %q)", d, err, auth)
	}
	if body["to"] != "94771234567" || body["type"] != "text" {
		t.Fatalf("payload = %v", body)
	}

	tpl := NewWhatsAppMeta(srv.URL, "TOK", "PNID", "cse_alert", "en")
	if _, err := tpl.Send(ctx, "+94771234567", Message{Title: "Alert", Text: "a\n\tb"}); err != nil {
		t.Fatal(err)
	}
	comp := body["template"].(map[string]any)["components"].([]any)[0].(map[string]any)
	param := comp["parameters"].([]any)[0].(map[string]any)["text"].(string)
	if strings.ContainsAny(param, "\n\t") || param != "Alert · a b" {
		t.Fatalf("template param = %q", param)
	}

	reply, status = `{"error":{"message":"Message undeliverable","code":131026}}`, http.StatusBadRequest
	if _, err := wa.Send(ctx, "+94771234567", Message{Title: "x"}); !IsGone(err) {
		t.Fatalf("131026 should be gone: %v", err)
	}
	reply, status = `{"error":{"message":"Re-engagement message","code":131047}}`, http.StatusBadRequest
	if _, err := wa.Send(ctx, "+94771234567", Message{Title: "x"}); !IsPermanent(err) || !strings.Contains(err.Error(), "WHATSAPP_TEMPLATE") {
		t.Fatalf("131047 = %v", err)
	}
	reply, status = `{"error":{"message":"rate","code":130429}}`, http.StatusBadRequest
	if _, err := wa.Send(ctx, "+94771234567", Message{Title: "x"}); err == nil || IsPermanent(err) {
		t.Fatalf("rate limit should be transient: %v", err)
	}
}

func TestWhatsAppTwilio(t *testing.T) {
	var form map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/2010-04-01/Accounts/AC1/Messages.json" {
			http.NotFound(w, r)
			return
		}
		u, p, _ := r.BasicAuth()
		if u != "AC1" || p != "SECRET" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = r.ParseForm()
		form = map[string]string{"From": r.PostForm.Get("From"), "To": r.PostForm.Get("To"), "Body": r.PostForm.Get("Body")}
		if r.PostForm.Get("To") == "whatsapp:+94770000000" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"code":21211,"message":"Invalid 'To' Phone Number"}`)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"sid":"SM1"}`)
	}))
	defer srv.Close()
	wa := NewWhatsAppTwilio(srv.URL, "AC1", "SECRET", "+14155238886", "")
	d, err := wa.Send(context.Background(), "+94771234567", Message{Title: "Hello"})
	if err != nil || d != "message SM1" || form["From"] != "whatsapp:+14155238886" || form["To"] != "whatsapp:+94771234567" || form["Body"] != "Hello" {
		t.Fatalf("Send = %q, %v, form %v", d, err, form)
	}
	if _, err := wa.Send(context.Background(), "+94770000000", Message{Title: "x"}); !IsGone(err) {
		t.Fatalf("21211 should be gone: %v", err)
	}
}

// fakeSMTP accepts one message without TLS or auth and records it.
func fakeSMTP(t *testing.T, rcptCode string) (addr string, got chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	got = make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		write := func(s string) { _, _ = io.WriteString(conn, s+"\r\n") }
		write("220 fake ESMTP")
		var data strings.Builder
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if inData {
				if line == ".\r\n" {
					inData = false
					got <- data.String()
					write("250 queued")
					continue
				}
				data.WriteString(line)
				continue
			}
			cmd := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
				write("250-fake\r\n250 8BITMIME")
			case strings.HasPrefix(cmd, "MAIL"):
				write("250 ok")
			case strings.HasPrefix(cmd, "RCPT"):
				write(rcptCode)
			case cmd == "DATA":
				inData = true
				write("354 go ahead")
			case cmd == "QUIT":
				write("221 bye")
				return
			default:
				write("250 ok")
			}
		}
	}()
	return ln.Addr().String(), got
}

func TestEmailSendMultipart(t *testing.T) {
	addr, got := fakeSMTP(t, "250 ok")
	host, port, _ := net.SplitHostPort(addr)
	p, _ := strconv.Atoi(port)
	em, err := NewEmail(host, p, "CSE Monitor <alerts@example.com>", "none", "", "")
	if err != nil {
		t.Fatal(err)
	}
	d, err := em.Send(context.Background(), "investor@example.com", Message{Title: "JKH.N0000: Dividend <declared>",
		Text: "Final dividend Rs 1.50", Link: "https://x.test/?stock=JKH.N0000", Footer: "Rule: announcements for JKH"})
	if err != nil || !strings.HasPrefix(d, "accepted") {
		t.Fatalf("Send = %q, %v", d, err)
	}
	msg := <-got
	for _, want := range []string{"Subject: JKH.N0000: Dividend <declared>", "multipart/alternative",
		"Content-Type: text/plain; charset=utf-8", "Content-Type: text/html; charset=utf-8", "Dividend &lt;declared&gt;",
		"To: investor@example.com", "Auto-Submitted: auto-generated"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message lacks %q:\n%s", want, msg)
		}
	}
}

func TestEmailRejectedRecipientIsGone(t *testing.T) {
	addr, _ := fakeSMTP(t, "550 no such user")
	host, port, _ := net.SplitHostPort(addr)
	p, _ := strconv.Atoi(port)
	em, _ := NewEmail(host, p, "alerts@example.com", "none", "", "")
	_, err := em.Send(context.Background(), "nobody@example.com", Message{Title: "x"})
	if !IsGone(err) {
		t.Fatalf("550 at RCPT should be gone: %v", err)
	}
}

func TestEmailStartTLSRequired(t *testing.T) {
	addr, _ := fakeSMTP(t, "250 ok")
	host, port, _ := net.SplitHostPort(addr)
	p, _ := strconv.Atoi(port)
	em, _ := NewEmail(host, p, "alerts@example.com", "starttls", "", "")
	_, err := em.Send(context.Background(), "a@example.com", Message{Title: "x"})
	if !IsPermanent(err) || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("missing STARTTLS should fail permanently: %v", err)
	}
}
