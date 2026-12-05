package webpush

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func mustB64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := decodeB64(s)
	if err != nil {
		t.Fatalf("decode %q: %v", s, err)
	}
	return b
}

// RFC 8291 Appendix A.
func TestEncryptRFC8291Vector(t *testing.T) {
	asPriv, err := ecdh.P256().NewPrivateKey(mustB64(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	if got := b64.EncodeToString(asPriv.PublicKey().Bytes()); got != "BP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A8" {
		t.Fatalf("as_public = %s", got)
	}
	body, err := encrypt([]byte("When I grow up, I want to be a watermelon"),
		mustB64(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"),
		mustB64(t, "BTBZMqHH6r4Tts7J_aSIgg"),
		mustB64(t, "DGv6ra1nlYgDCS1FRnbzlw"), asPriv)
	if err != nil {
		t.Fatal(err)
	}
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if got := b64.EncodeToString(body); got != want {
		t.Fatalf("body mismatch\n got %s\nwant %s", got, want)
	}
}

// decrypt is the user-agent side of RFC 8291, used to round-trip Encrypt.
func decrypt(t *testing.T, body []byte, uaPriv *ecdh.PrivateKey, auth []byte) []byte {
	t.Helper()
	salt, idlen := body[:16], int(body[20])
	asPub := body[21 : 21+idlen]
	ct := body[21+idlen:]
	asKey, err := ecdh.P256().NewPublicKey(asPub)
	if err != nil {
		t.Fatal(err)
	}
	shared, _ := uaPriv.ECDH(asKey)
	prkKey, _ := hkdf.Extract(sha256.New, shared, auth)
	info := append(append([]byte("WebPush: info\x00"), uaPriv.PublicKey().Bytes()...), asPub...)
	ikm, _ := hkdf.Expand(sha256.New, prkKey, string(info), 32)
	prk, _ := hkdf.Extract(sha256.New, ikm, salt)
	cek, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	pt, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if pt[len(pt)-1] != 0x02 {
		t.Fatalf("missing last-record delimiter")
	}
	return pt[:len(pt)-1]
}

func TestEncryptRoundTrip(t *testing.T) {
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := []byte("0123456789abcdef")
	sub := Subscription{Endpoint: "https://fcm.googleapis.com/fcm/send/x", P256dh: b64.EncodeToString(ua.PublicKey().Bytes()), Auth: b64.EncodeToString(auth)}
	msg := []byte(`{"title":"JKH.N0000 price above 215.00"}`)
	body, err := Encrypt(msg, sub)
	if err != nil {
		t.Fatal(err)
	}
	if got := decrypt(t, body, ua, auth); string(got) != string(msg) {
		t.Fatalf("round trip = %q", got)
	}
	if _, err := Encrypt(make([]byte, MaxPayload+1), sub); err == nil {
		t.Fatal("oversized payload accepted")
	}
}

func TestVAPIDAuthorization(t *testing.T) {
	keys, err := GenerateKeys()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewVAPID(keys.Public, keys.Private, "alerts@example.com"); err == nil {
		t.Fatal("subject without mailto:/https:// accepted")
	}
	other, _ := GenerateKeys()
	if _, err := NewVAPID(other.Public, keys.Private, "mailto:a@b.c"); err == nil {
		t.Fatal("mismatched key pair accepted")
	}
	v, err := NewVAPID(keys.Public, keys.Private, "mailto:a@b.c")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	h, err := v.Authorization("https://fcm.googleapis.com/fcm/send/abc", now)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "vapid t=") || !strings.HasSuffix(h, ", k="+keys.Public) {
		t.Fatalf("header shape: %s", h)
	}
	jwt := strings.TrimSuffix(strings.TrimPrefix(h, "vapid t="), ", k="+keys.Public)
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		t.Fatalf("jwt parts: %d", len(parts))
	}
	var claims struct {
		Aud string `json:"aud"`
		Exp int64  `json:"exp"`
		Sub string `json:"sub"`
	}
	if err := json.Unmarshal(mustB64(t, parts[1]), &claims); err != nil {
		t.Fatal(err)
	}
	if claims.Aud != "https://fcm.googleapis.com" || claims.Sub != "mailto:a@b.c" || claims.Exp != now.Add(12*time.Hour).Unix() {
		t.Fatalf("claims: %+v", claims)
	}
	sig := mustB64(t, parts[2])
	pub := mustB64(t, keys.Public)
	x, y := elliptic.Unmarshal(elliptic.P256(), pub)
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(&ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y}, digest[:],
		new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("ES256 signature does not verify")
	}
}

func TestValidateSubscription(t *testing.T) {
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	good := Subscription{Endpoint: "https://fcm.googleapis.com/fcm/send/abc", P256dh: b64.EncodeToString(ua.PublicKey().Bytes()), Auth: "BTBZMqHH6r4Tts7J_aSIgg"}
	if err := ValidateSubscription(good); err != nil {
		t.Fatal(err)
	}
	for _, ep := range []string{"http://fcm.googleapis.com/x", "https://evil.example.com/x", "https://127.0.0.1/x", "https://fcm.googleapis.com.evil.com/x"} {
		bad := good
		bad.Endpoint = ep
		if err := ValidateSubscription(bad); err == nil {
			t.Errorf("endpoint %s accepted", ep)
		}
	}
	bad := good
	bad.Auth = "short"
	if err := ValidateSubscription(bad); err == nil {
		t.Error("bad auth accepted")
	}
}

func TestSendHeadersAndGone(t *testing.T) {
	keys, _ := GenerateKeys()
	v, _ := NewVAPID(keys.Public, keys.Private, "mailto:a@b.c")
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := []byte("0123456789abcdef")
	var gotHeaders http.Header
	var gotBody []byte
	status := http.StatusCreated
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeaders = r.Header.Clone()
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(status)
	}))
	defer srv.Close()
	s := &Sender{VAPID: v, Client: srv.Client()}
	sub := Subscription{Endpoint: srv.URL + "/push/1", P256dh: b64.EncodeToString(ua.PublicKey().Bytes()), Auth: b64.EncodeToString(auth)}
	res, err := s.Send(context.Background(), sub, Message{Payload: []byte("hi"), TTL: time.Hour, Urgency: "high", Topic: "a1"})
	if err != nil || res.Status != http.StatusCreated {
		t.Fatalf("send: %v %+v", err, res)
	}
	if gotHeaders.Get("Content-Encoding") != "aes128gcm" || gotHeaders.Get("TTL") != "3600" ||
		gotHeaders.Get("Urgency") != "high" || gotHeaders.Get("Topic") != "a1" || !strings.HasPrefix(gotHeaders.Get("Authorization"), "vapid t=") {
		t.Fatalf("headers: %v", gotHeaders)
	}
	if string(decrypt(t, gotBody, ua, auth)) != "hi" {
		t.Fatal("body does not decrypt")
	}
	status = http.StatusGone
	res, err = s.Send(context.Background(), sub, Message{Payload: []byte("hi")})
	if err == nil || !res.Gone {
		t.Fatalf("410 must report Gone: %v %+v", err, res)
	}
}
