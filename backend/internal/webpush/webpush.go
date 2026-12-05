// Package webpush sends Web Push messages: VAPID authentication (RFC 8292)
// and aes128gcm payload encryption (RFC 8291, RFC 8188). It uses only the
// standard library.
package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/netguard"
)

// recordSize is the aes128gcm record size. Push services accept bodies of at
// most 4096 bytes, so a payload always fits one record.
const recordSize = 4096

// MaxPayload is the largest plaintext Send accepts (4096 minus the 86-byte
// header, the 16-byte tag and the padding delimiter, rounded down).
const MaxPayload = 3800

var b64 = base64.RawURLEncoding

// decodeB64 accepts base64url with or without padding, and standard base64
// (some browsers' toJSON output and copy-pasted keys differ).
func decodeB64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, "=")
	s = strings.NewReplacer("+", "-", "/", "_").Replace(s)
	return b64.DecodeString(s)
}

// Keys is a VAPID key pair in the encoding browsers expect: the public key is
// the uncompressed P-256 point, the private key the 32-byte scalar, both
// base64url without padding.
type Keys struct {
	Public  string `json:"publicKey"`
	Private string `json:"privateKey"`
}

// GenerateKeys creates a new VAPID key pair.
func GenerateKeys() (Keys, error) {
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return Keys{}, err
	}
	return Keys{Public: b64.EncodeToString(k.PublicKey().Bytes()), Private: b64.EncodeToString(k.Bytes())}, nil
}

// VAPID signs push requests for one application server.
type VAPID struct {
	public  []byte
	signer  *ecdsa.PrivateKey
	subject string
}

// NewVAPID loads a key pair and a contact subject ("mailto:…" or "https://…").
func NewVAPID(public, private, subject string) (*VAPID, error) {
	priv, err := decodeB64(private)
	if err != nil || len(priv) != 32 {
		return nil, errors.New("VAPID private key must be a base64url 32-byte P-256 scalar")
	}
	k, err := ecdh.P256().NewPrivateKey(priv)
	if err != nil {
		return nil, fmt.Errorf("VAPID private key: %w", err)
	}
	pub := k.PublicKey().Bytes()
	if public != "" {
		given, err := decodeB64(public)
		if err != nil || !bytes.Equal(given, pub) {
			return nil, errors.New("VAPID public key does not match the private key")
		}
	}
	subject = strings.TrimSpace(subject)
	if !strings.HasPrefix(subject, "mailto:") && !strings.HasPrefix(subject, "https://") {
		return nil, errors.New(`VAPID subject must start with "mailto:" or "https://"`)
	}
	x, y := elliptic.Unmarshal(elliptic.P256(), pub) //nolint:staticcheck // uncompressed point from crypto/ecdh
	if x == nil {
		return nil, errors.New("VAPID public key is not a P-256 point")
	}
	signer := &ecdsa.PrivateKey{
		PublicKey: ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y},
		D:         new(big.Int).SetBytes(priv),
	}
	return &VAPID{public: pub, signer: signer, subject: subject}, nil
}

// FromEnv loads VAPID_PUBLIC_KEY, VAPID_PRIVATE_KEY and VAPID_SUBJECT. It
// returns (nil, nil) when no private key is configured (push disabled).
func FromEnv() (*VAPID, error) {
	priv := strings.TrimSpace(os.Getenv("VAPID_PRIVATE_KEY"))
	if priv == "" {
		return nil, nil
	}
	subject := strings.TrimSpace(os.Getenv("VAPID_SUBJECT"))
	if subject == "" {
		subject = "mailto:alerts@cse-monitor.invalid"
	}
	return NewVAPID(strings.TrimSpace(os.Getenv("VAPID_PUBLIC_KEY")), priv, subject)
}

// PublicKey is the application server key the browser subscribes with.
func (v *VAPID) PublicKey() string { return b64.EncodeToString(v.public) }

// Authorization builds the "vapid t=…, k=…" header for an endpoint.
func (v *VAPID) Authorization(endpoint string, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", errors.New("invalid push endpoint")
	}
	header := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	claims, err := json.Marshal(map[string]any{
		"aud": u.Scheme + "://" + u.Host,
		"exp": now.Add(12 * time.Hour).Unix(),
		"sub": v.subject,
	})
	if err != nil {
		return "", err
	}
	signing := header + "." + b64.EncodeToString(claims)
	digest := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, v.signer, digest[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return fmt.Sprintf("vapid t=%s.%s, k=%s", signing, b64.EncodeToString(sig), v.PublicKey()), nil
}

// Subscription is a browser PushSubscription.
type Subscription struct {
	Endpoint string `json:"endpoint"`
	P256dh   string `json:"p256dh"`
	Auth     string `json:"auth"`
}

// Encrypt encrypts plaintext for a subscription with a fresh ephemeral key
// and salt (RFC 8291 §3.4).
func Encrypt(plaintext []byte, sub Subscription) ([]byte, error) {
	uaPub, err := decodeB64(sub.P256dh)
	if err != nil {
		return nil, fmt.Errorf("p256dh: %w", err)
	}
	auth, err := decodeB64(sub.Auth)
	if err != nil {
		return nil, fmt.Errorf("auth: %w", err)
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	asPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return encrypt(plaintext, uaPub, auth, salt, asPriv)
}

func encrypt(plaintext, uaPub, authSecret, salt []byte, asPriv *ecdh.PrivateKey) ([]byte, error) {
	if len(authSecret) != 16 {
		return nil, errors.New("auth secret must be 16 bytes")
	}
	if len(plaintext) > MaxPayload {
		return nil, fmt.Errorf("payload of %d bytes exceeds %d", len(plaintext), MaxPayload)
	}
	uaKey, err := ecdh.P256().NewPublicKey(uaPub)
	if err != nil {
		return nil, fmt.Errorf("p256dh is not a P-256 point: %w", err)
	}
	shared, err := asPriv.ECDH(uaKey)
	if err != nil {
		return nil, err
	}
	asPub := asPriv.PublicKey().Bytes()

	prkKey, err := hkdf.Extract(sha256.New, shared, authSecret)
	if err != nil {
		return nil, err
	}
	keyInfo := append(append([]byte("WebPush: info\x00"), uaPub...), asPub...)
	ikm, err := hkdf.Expand(sha256.New, prkKey, string(keyInfo), 32)
	if err != nil {
		return nil, err
	}
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	// Single (last) record: plaintext followed by the 0x02 delimiter.
	padded := append(append([]byte{}, plaintext...), 0x02)

	out := make([]byte, 0, 16+4+1+len(asPub)+len(padded)+gcm.Overhead())
	out = append(out, salt...)
	out = binary.BigEndian.AppendUint32(out, recordSize)
	out = append(out, byte(len(asPub)))
	out = append(out, asPub...)
	return gcm.Seal(out, nonce, padded, nil), nil
}

// DefaultAllowedHosts are the push services of the major browsers.
var DefaultAllowedHosts = []string{
	"fcm.googleapis.com",        // Chrome, Edge (Android), Opera, Samsung
	"push.services.mozilla.com", // Firefox
	"notify.windows.com",        // Edge on Windows (WNS)
	"push.apple.com",            // Safari / iOS home-screen apps
	"android.googleapis.com",    // legacy GCM endpoints
}

// AllowedHosts returns DefaultAllowedHosts plus WEBPUSH_ALLOWED_HOSTS (comma
// separated) for self-hosted push services.
func AllowedHosts() []string {
	out := append([]string(nil), DefaultAllowedHosts...)
	for _, h := range strings.Split(os.Getenv("WEBPUSH_ALLOWED_HOSTS"), ",") {
		if h = strings.TrimSpace(h); h != "" {
			out = append(out, h)
		}
	}
	return out
}

// ValidateSubscription checks a browser subscription before it is stored: an
// https endpoint on a known push service and well-formed keys.
func ValidateSubscription(sub Subscription) error {
	if _, err := netguard.ValidateURL(sub.Endpoint, netguard.Options{AllowedHosts: AllowedHosts()}); err != nil {
		return fmt.Errorf("endpoint: %w", err)
	}
	p, err := decodeB64(sub.P256dh)
	if err != nil {
		return errors.New("p256dh is not base64url")
	}
	if _, err := ecdh.P256().NewPublicKey(p); err != nil {
		return errors.New("p256dh is not a P-256 public key")
	}
	a, err := decodeB64(sub.Auth)
	if err != nil || len(a) != 16 {
		return errors.New("auth must be a base64url 16-byte secret")
	}
	return nil
}

// Message is one push.
type Message struct {
	Payload []byte
	TTL     time.Duration // how long the push service keeps an undelivered message
	Urgency string        // very-low | low | normal | high
	Topic   string        // replaces an undelivered message with the same topic
}

// Result is the push service's answer.
type Result struct {
	Status int
	// Gone means the subscription expired or was revoked (404 / 410) and
	// should be deleted.
	Gone bool
}

// Sender delivers messages.
type Sender struct {
	VAPID  *VAPID
	Client *http.Client
}

// NewSender returns a sender whose client refuses private destinations.
func NewSender(v *VAPID) *Sender {
	return &Sender{VAPID: v, Client: netguard.NewClient(15*time.Second, false)}
}

// Send encrypts and posts one message.
func (s *Sender) Send(ctx context.Context, sub Subscription, msg Message) (Result, error) {
	if s == nil || s.VAPID == nil {
		return Result{}, errors.New("web push is not configured")
	}
	body, err := Encrypt(msg.Payload, sub)
	if err != nil {
		return Result{}, err
	}
	auth, err := s.VAPID.Authorization(sub.Endpoint, time.Now())
	if err != nil {
		return Result{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return Result{}, err
	}
	ttl := msg.TTL
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	req.Header.Set("TTL", fmt.Sprintf("%d", int(ttl.Seconds())))
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Authorization", auth)
	if msg.Urgency != "" {
		req.Header.Set("Urgency", msg.Urgency)
	}
	if msg.Topic != "" {
		req.Header.Set("Topic", msg.Topic)
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	detail, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	res := Result{Status: resp.StatusCode, Gone: resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return res, nil
	}
	return res, fmt.Errorf("push service HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(detail)))
}
