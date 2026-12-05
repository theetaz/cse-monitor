package notify

import (
	"context"
	"log"
)

// Providers holds the providers configured on this server. A nil field
// means the channel is unavailable; Reasons explains why.
type Providers struct {
	Telegram *Telegram
	Email    *Email
	WhatsApp *WhatsApp
	Reasons  map[string]string
}

// FromEnv loads every provider from the environment. Misconfigured providers
// are disabled with a reason (and a log line) rather than failing start-up.
func FromEnv() *Providers {
	p := &Providers{Reasons: map[string]string{}}
	p.Telegram = TelegramFromEnv()
	if p.Telegram == nil {
		p.Reasons[ChannelTelegram] = "Telegram is not configured on this server (set TELEGRAM_BOT_TOKEN)"
	}
	em, err := EmailFromEnv()
	switch {
	case err != nil:
		p.Reasons[ChannelEmail] = "e-mail is misconfigured on this server: " + err.Error()
		log.Printf("notify: e-mail disabled: %v", err)
	case em == nil:
		p.Reasons[ChannelEmail] = "e-mail is not configured on this server (set SMTP_HOST and SMTP_FROM)"
	default:
		p.Email = em
	}
	wa, err := WhatsAppFromEnv()
	switch {
	case err != nil:
		p.Reasons[ChannelWhatsApp] = "WhatsApp is misconfigured on this server: " + err.Error()
		log.Printf("notify: WhatsApp disabled: %v", err)
	case wa == nil:
		p.Reasons[ChannelWhatsApp] = "WhatsApp is not configured on this server (set WHATSAPP_PROVIDER and its credentials)"
	default:
		p.WhatsApp = wa
	}
	return p
}

// Sender returns the provider for a channel (webhook is handled by the caller).
func (p *Providers) Sender(channel string) Sender {
	if p == nil {
		return nil
	}
	switch channel {
	case ChannelTelegram:
		if p.Telegram != nil {
			return p.Telegram
		}
	case ChannelEmail:
		if p.Email != nil {
			return p.Email
		}
	case ChannelWhatsApp:
		if p.WhatsApp != nil {
			return p.WhatsApp
		}
	}
	return nil
}

// Status reports whether channel can be used on this server.
func (p *Providers) Status(ctx context.Context, channel string) Status {
	st := Status{Channel: channel}
	if channel == ChannelWebhook {
		st.Available = true
		return st
	}
	if p == nil {
		st.Reason = "channels are not initialised"
		return st
	}
	if p.Sender(channel) == nil {
		st.Reason = p.Reasons[channel]
		return st
	}
	st.Available = true
	switch channel {
	case ChannelTelegram:
		st.BotUsername = p.Telegram.BotUsername(ctx)
		if st.BotUsername == "" {
			st.Reason = "the bot username is unknown (set TELEGRAM_BOT_USERNAME); linking needs it"
		}
	case ChannelWhatsApp:
		st.Provider = p.WhatsApp.Provider
	case ChannelEmail:
		st.Provider = "smtp"
	}
	return st
}
