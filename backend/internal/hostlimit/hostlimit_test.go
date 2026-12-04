package hostlimit

import (
	"context"
	"testing"
	"time"
)

func TestLimiterSpacesSameHost(t *testing.T) {
	l := New(40 * time.Millisecond)
	ctx := context.Background()
	start := time.Now()
	for i := 0; i < 3; i++ {
		if err := l.Wait(ctx, "https://www.cbsl.gov.lk/a"); err != nil {
			t.Fatal(err)
		}
	}
	if el := time.Since(start); el < 75*time.Millisecond {
		t.Fatalf("three same-host waits took %v, want >= 80ms spacing", el)
	}
	// A different host is not delayed by the first host's queue.
	other := time.Now()
	if err := l.Wait(ctx, "https://www.ft.lk/rss"); err != nil {
		t.Fatal(err)
	}
	if time.Since(other) > 20*time.Millisecond {
		t.Fatal("different host should not wait")
	}
}

func TestLimiterHonoursContext(t *testing.T) {
	l := New(time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	_ = l.Wait(ctx, "https://x.test/") // first is immediate
	cancel()
	if err := l.Wait(ctx, "https://x.test/"); err == nil {
		t.Fatal("expected context error")
	}
}

func TestBackoff(t *testing.T) {
	if Backoff(0, time.Second, time.Minute) != 0 {
		t.Fatal("no failures, no backoff")
	}
	if got := Backoff(3, time.Second, time.Minute); got != 4*time.Second {
		t.Fatalf("got %v", got)
	}
	if got := Backoff(20, time.Second, time.Minute); got != time.Minute {
		t.Fatalf("got %v", got)
	}
}
