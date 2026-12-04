package db

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
)

// CreateScratchDatabase creates an empty, uniquely named database on the
// server behind baseURL and returns its URL plus a function that drops it.
// Integration tests use it so that test packages running in parallel never
// share tables, and so that the database named in CSE_TEST_DATABASE_URL is
// never modified. Not for application code.
func CreateScratchDatabase(ctx context.Context, baseURL, prefix string) (string, func(), error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return "", nil, fmt.Errorf("parse test database url: %w", err)
	}
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", nil, err
	}
	name := pgx.Identifier{fmt.Sprintf("%s_%s", prefix, hex.EncodeToString(b[:]))}

	conn, err := pgx.Connect(ctx, baseURL)
	if err != nil {
		return "", nil, fmt.Errorf("connect test database: %w", err)
	}
	defer conn.Close(context.Background())
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+name.Sanitize()); err != nil {
		return "", nil, fmt.Errorf("create scratch database: %w", err)
	}

	scratch := *u
	scratch.Path = "/" + name[0]
	drop := func() {
		dctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		c, err := pgx.Connect(dctx, baseURL)
		if err != nil {
			return
		}
		defer c.Close(context.Background())
		_, _ = c.Exec(dctx, "DROP DATABASE IF EXISTS "+name.Sanitize()+" WITH (FORCE)")
	}
	return scratch.String(), drop, nil
}
