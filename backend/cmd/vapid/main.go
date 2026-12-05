// Command vapid generates a VAPID key pair for Web Push and prints it as
// environment variables for the server:
//
//	go run ./cmd/vapid >> ../.env
//
// Keep the private key secret and stable: changing it invalidates every
// browser's push subscription.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/theetaz/cse-monitor/backend/internal/webpush"
)

func main() {
	subject := flag.String("subject", "mailto:admin@example.com", `contact for push services ("mailto:…" or "https://…")`)
	flag.Parse()
	keys, err := webpush.GenerateKeys()
	if err != nil {
		fmt.Fprintln(os.Stderr, "generate keys:", err)
		os.Exit(1)
	}
	if _, err := webpush.NewVAPID(keys.Public, keys.Private, *subject); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("VAPID_PUBLIC_KEY=%s\nVAPID_PRIVATE_KEY=%s\nVAPID_SUBJECT=%s\n", keys.Public, keys.Private, *subject)
}
