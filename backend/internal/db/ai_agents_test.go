package db

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestAPITokensAndBriefSchedule(t *testing.T) {
	repo := isolatedRepo(t, nil)
	ctx := context.Background()
	for _, id := range []string{"gst_a", "gst_b", "gst_c"} {
		if _, err := repo.CreateGuestUser(ctx, id); err != nil {
			t.Fatalf("CreateGuestUser: %v", err)
		}
	}

	// Tokens: live lookup, expiry, revocation and the per-user cap.
	tok, err := repo.CreateAPIToken(ctx, "gst_a", "desk", "hash-a", "csm_abcdef", []string{"read"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := repo.LookupAPIToken(ctx, "hash-a"); err != nil || got.UserID != "gst_a" || len(got.Scopes) != 1 {
		t.Fatalf("lookup = %+v %v", got, err)
	}
	past := time.Now().Add(-time.Hour)
	if _, err := repo.CreateAPIToken(ctx, "gst_a", "old", "hash-old", "csm_old000", []string{"read"}, &past); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.LookupAPIToken(ctx, "hash-old"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired token err = %v", err)
	}
	if err := repo.RevokeAPIToken(ctx, "gst_b", tok.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign revoke err = %v", err)
	}
	if err := repo.TouchAPIToken(ctx, tok.ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.RevokeAPIToken(ctx, "gst_a", tok.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.LookupAPIToken(ctx, "hash-a"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoked token err = %v", err)
	}
	list, _ := repo.ListAPITokens(ctx, "gst_a")
	if len(list) != 2 {
		t.Fatalf("tokens = %+v", list)
	}
	for i := 0; i < MaxAPITokensPerUser; i++ {
		_, err = repo.CreateAPIToken(ctx, "gst_c", "t", "hash-c-"+itoaDB(i), "csm_cccccc", []string{"read"}, nil)
		if err != nil {
			t.Fatalf("token %d: %v", i, err)
		}
	}
	if _, err := repo.CreateAPIToken(ctx, "gst_c", "t", "hash-c-x", "csm_cccccc", []string{"read"}, nil); !errors.Is(err, ErrTooManyTokens) {
		t.Fatalf("cap err = %v", err)
	}

	// Brief schedule: due once per day after the chosen time, only when opted in.
	if s, _ := repo.GetBriefSettings(ctx, "gst_a"); s.MorningEnabled || s.MorningTime != "08:45" {
		t.Fatalf("defaults = %+v", s)
	}
	_ = repo.SaveBriefSettings(ctx, "gst_a", BriefSettings{MorningEnabled: true, MorningTime: "08:30", DigestTime: "16:00", Push: true})
	_ = repo.SaveBriefSettings(ctx, "gst_b", BriefSettings{MorningEnabled: true, MorningTime: "09:00", DigestEnabled: true, DigestTime: "15:00"})
	due := func(kind, now string) []string {
		subs, err := repo.DueBriefSubscribers(ctx, kind, "2026-12-04", now)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, s := range subs {
			ids = append(ids, s.UserID)
		}
		return ids
	}
	if got := due("morning", "08:25"); len(got) != 0 {
		t.Fatalf("too early: %v", got)
	}
	if got := due("morning", "08:35"); len(got) != 1 || got[0] != "gst_a" {
		t.Fatalf("08:35 due = %v", got)
	}
	_ = repo.MarkBriefDelivered(ctx, "gst_a", "morning", "2026-12-04")
	if got := due("morning", "09:05"); len(got) != 1 || got[0] != "gst_b" {
		t.Fatalf("09:05 due = %v", got)
	}
	if got := due("digest", "15:10"); len(got) != 1 || got[0] != "gst_b" {
		t.Fatalf("digest due = %v", got)
	}
	if _, err := repo.DueBriefSubscribers(ctx, "weekly", "2026-12-04", "10:00"); err == nil {
		t.Fatal("unknown kind accepted")
	}
	if s, _ := repo.GetBriefSettings(ctx, "gst_a"); s.LastMorningDate != "2026-12-04" {
		t.Fatalf("last morning = %+v", s)
	}

	// Briefs: one per user, kind and day; regenerating replaces it.
	b1, err := repo.SaveBrief(ctx, "gst_a", Brief{Kind: "morning", ForDate: "2026-12-04", Title: "v1", Trigger: "manual", Payload: json.RawMessage(`{"text":"a"}`)})
	if err != nil {
		t.Fatal(err)
	}
	b2, err := repo.SaveBrief(ctx, "gst_a", Brief{Kind: "morning", ForDate: "2026-12-04", Title: "v2", Trigger: "schedule", Payload: json.RawMessage(`{"text":"b"}`)})
	if err != nil || b2.ID != b1.ID {
		t.Fatalf("upsert = %+v %v (first %d)", b2, err, b1.ID)
	}
	briefs, _ := repo.ListBriefs(ctx, "gst_a", "", 10)
	if len(briefs) != 1 || briefs[0].Title != "v2" {
		t.Fatalf("briefs = %+v", briefs)
	}
	if _, err := repo.GetBrief(ctx, "gst_b", b1.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign brief err = %v", err)
	}

	// Signing in moves a guest's tokens, settings and briefs; the account's own settings win.
	keep, _ := repo.CreateAPIToken(ctx, "gst_a", "keep", "hash-keep", "csm_keep00", []string{"read"}, nil)
	if _, err := repo.ReassignUserData(ctx, "gst_a", "gst_b"); err != nil {
		t.Fatalf("ReassignUserData: %v", err)
	}
	if got, err := repo.LookupAPIToken(ctx, "hash-keep"); err != nil || got.UserID != "gst_b" || got.ID != keep.ID {
		t.Fatalf("token after reassign = %+v %v", got, err)
	}
	if s, _ := repo.GetBriefSettings(ctx, "gst_b"); s.MorningTime != "09:00" || !s.DigestEnabled {
		t.Fatalf("target settings overwritten: %+v", s)
	}
	if moved, _ := repo.ListBriefs(ctx, "gst_b", "", 10); len(moved) != 1 || moved[0].Title != "v2" {
		t.Fatalf("briefs after reassign = %+v", moved)
	}
}

func itoaDB(i int) string { return string(rune('a'+i/26)) + string(rune('a'+i%26)) }
