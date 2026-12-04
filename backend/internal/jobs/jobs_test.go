package jobs

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
)

func colombo(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, marketcal.Colombo)
	if err != nil {
		panic(err)
	}
	return t
}

func TestCronNext(t *testing.T) {
	cases := []struct {
		expr, after, want string
	}{
		{"30 15 * * 1-5", "2026-12-04 15:29", "2026-12-04 15:30"},
		{"30 15 * * 1-5", "2026-12-04 15:30", "2026-12-07 15:30"}, // Fri -> Mon
		{"*/15 * * * *", "2026-12-04 10:07", "2026-12-04 10:15"},
		{"0 6 * * 6", "2026-12-04 10:00", "2026-12-05 06:00"},
		{"0 0 1 * *", "2026-12-04 10:00", "2027-01-01 00:00"},
		{"5,35 9-10 * * *", "2026-12-04 10:35", "2026-12-05 09:05"},
		{"0 12 * * 7", "2026-12-04 10:00", "2026-12-06 12:00"}, // 7 == Sunday
	}
	for _, c := range cases {
		s, err := Cron(c.expr)
		if err != nil {
			t.Fatalf("%s: %v", c.expr, err)
		}
		got := s.Next(colombo(c.after))
		if !got.Equal(colombo(c.want)) {
			t.Errorf("%s after %s = %s, want %s", c.expr, c.after, got.Format("2006-01-02 15:04"), c.want)
		}
	}
}

func TestCronUsesColomboTime(t *testing.T) {
	s := MustCron("30 15 * * *")
	// 2026-12-04 09:00 UTC = 14:30 Colombo, so next is 15:30 Colombo = 10:00 UTC.
	got := s.Next(time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC))
	if want := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("got %s want %s", got.UTC(), want)
	}
}

func TestCronRejectsBadExpressions(t *testing.T) {
	for _, e := range []string{"", "* * * *", "60 * * * *", "* 24 * * *", "* * 0 * *", "*/0 * * * *", "a * * * *", "5-1 * * * *"} {
		if _, err := Cron(e); err == nil {
			t.Errorf("Cron(%q) accepted", e)
		}
	}
}

func TestTradingDaysOnlySkipsHolidays(t *testing.T) {
	cal := marketcal.New([]marketcal.Holiday{{Date: "2026-12-07", Name: "test holiday"}}, []int{2026})
	s := New(cal, nil, nil)
	j := Job{Name: "x", Schedule: MustCron("30 15 * * *"), Run: func(context.Context) error { return nil }, TradingDaysOnly: true}
	got := s.nextRun(j, colombo("2026-12-04 16:00"))
	if want := colombo("2026-12-08 15:30"); !got.Equal(want) {
		t.Fatalf("next = %s, want %s (skip weekend and holiday)", got, want)
	}
}

func TestExecuteRecordsStatusAndSkips(t *testing.T) {
	store := NewMemoryStore()
	s := New(marketcal.New(nil, nil), store, nil)
	boom := errors.New("boom")
	s.MustAdd("ok", Every(time.Hour), func(context.Context) error { return nil })
	s.MustAdd("fail", Every(time.Hour), func(context.Context) error { return boom })
	s.MustAdd("skip", Every(time.Hour), func(context.Context) error { return Skipped("nothing new") })
	s.MustAdd("panic", Every(time.Hour), func(context.Context) error { panic("bad") })

	ctx := context.Background()
	if err := s.RunSync(ctx, "ok"); err != nil {
		t.Fatal(err)
	}
	if err := s.RunSync(ctx, "fail"); !errors.Is(err, boom) {
		t.Fatalf("fail err = %v", err)
	}
	if err := s.RunSync(ctx, "skip"); err != nil {
		t.Fatalf("skip err = %v", err)
	}
	if err := s.RunSync(ctx, "panic"); err == nil {
		t.Fatal("panic not converted to error")
	}

	byName := map[string]JobStatus{}
	for _, st := range s.Status() {
		byName[st.Name] = st
	}
	if st := byName["ok"]; st.LastStatus != StatusOK || st.RunCount != 1 || st.LastSuccessAt == nil {
		t.Errorf("ok status = %+v", st)
	}
	if st := byName["fail"]; st.LastStatus != StatusError || st.FailCount != 1 || st.LastError != "boom" {
		t.Errorf("fail status = %+v", st)
	}
	if st := byName["skip"]; st.LastStatus != StatusSkipped || st.LastError != "nothing new" {
		t.Errorf("skip status = %+v", st)
	}
	if st := byName["panic"]; st.LastStatus != StatusError {
		t.Errorf("panic status = %+v", st)
	}
	recs, _ := store.LoadJobRecords(ctx)
	if recs["fail"].FailCount != 1 || len(store.Runs()) != 4 {
		t.Errorf("store not updated: %+v runs=%d", recs["fail"], len(store.Runs()))
	}
}

func TestRunsOneAtATime(t *testing.T) {
	s := New(marketcal.New(nil, nil), nil, nil)
	release := make(chan struct{})
	var active, maxActive int32
	s.MustAdd("slow", Every(time.Hour), func(context.Context) error {
		n := atomic.AddInt32(&active, 1)
		for {
			m := atomic.LoadInt32(&maxActive)
			if n <= m || atomic.CompareAndSwapInt32(&maxActive, m, n) {
				break
			}
		}
		<-release
		atomic.AddInt32(&active, -1)
		return nil
	})
	var wg sync.WaitGroup
	errs := make(chan error, 5)
	started := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		close(started)
		errs <- s.RunSync(context.Background(), "slow")
	}()
	<-started
	// Wait until the first run is active.
	deadline := time.Now().Add(2 * time.Second)
	for atomic.LoadInt32(&active) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	for i := 0; i < 4; i++ {
		if err := s.RunSync(context.Background(), "slow"); !errors.Is(err, ErrAlreadyRunning) {
			t.Errorf("concurrent run err = %v", err)
		}
	}
	if err := s.RunNow("slow"); !errors.Is(err, ErrAlreadyRunning) {
		t.Errorf("RunNow while running = %v", err)
	}
	close(release)
	wg.Wait()
	if err := <-errs; err != nil {
		t.Fatal(err)
	}
	if maxActive != 1 {
		t.Fatalf("max concurrent runs = %d", maxActive)
	}
}

type denyLocker struct{}

func (denyLocker) TryJobLock(context.Context, string) (func(), bool, error) {
	return func() {}, false, nil
}

func TestLockerPreventsRun(t *testing.T) {
	s := New(marketcal.New(nil, nil), nil, denyLocker{})
	ran := false
	s.MustAdd("x", Every(time.Hour), func(context.Context) error { ran = true; return nil })
	if err := s.RunSync(context.Background(), "x"); !errors.Is(err, ErrAlreadyRunning) || ran {
		t.Fatalf("err=%v ran=%v", err, ran)
	}
}

func TestStartRunsOnStartAndSchedules(t *testing.T) {
	s := New(marketcal.New(nil, nil), nil, nil)
	s.startDelay = time.Millisecond
	var n int32
	s.MustAdd("tick", Every(20*time.Millisecond), func(context.Context) error { atomic.AddInt32(&n, 1); return nil }, RunOnStart())
	ctx, cancel := context.WithCancel(context.Background())
	s.Start(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for atomic.LoadInt32(&n) < 3 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	s.Wait()
	if atomic.LoadInt32(&n) < 3 {
		t.Fatalf("job ran %d times", n)
	}
	if st := s.Status(); len(st) != 1 || st[0].NextRunAt == nil {
		t.Fatalf("status = %+v", st)
	}
	if err := s.Add("tick", Every(time.Second), func(context.Context) error { return nil }); err == nil {
		t.Fatal("duplicate registration accepted")
	}
}
