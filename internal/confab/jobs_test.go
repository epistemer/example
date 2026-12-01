package confab_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/epistemer/example/internal/confab"
)

var t0 = time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)

// clock is a settable time for a runner.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time      { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) Add(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

func jobName(t *testing.T) string { return fmt.Sprintf("test.%s.%d", t.Name(), time.Now().UnixNano()) }

func TestJobRunsOnceAtItsDate(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	name := jobName(t)
	clk := &clock{t: t0}
	var runs atomic.Int32
	r := &confab.JobRunner{Store: s, Now: clk.Now, Handlers: map[string]confab.JobHandler{
		name: func(context.Context, confab.Job) error { runs.Add(1); return nil },
	}}
	if _, err := s.Schedule(ctx, name, "k", t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n, err := r.RunDue(ctx); err != nil || n != 0 {
		t.Fatalf("before its date: ran %d, %v", n, err)
	}
	clk.Add(time.Hour)
	if n, err := r.RunDue(ctx); err != nil || n != 1 {
		t.Fatalf("at its date: ran %d, %v", n, err)
	}
	if n, _ := r.RunDue(ctx); n != 0 || runs.Load() != 1 {
		t.Fatalf("a finished job ran again: %d runs", runs.Load())
	}
	j, err := s.JobOf(ctx, name, "k")
	if err != nil || j.State != "done" {
		t.Fatalf("state %q, %v", j.State, err)
	}
	// Scheduling the pair again moves it and makes it fresh.
	if ok, err := s.Schedule(ctx, name, "k", t0.Add(2*time.Hour)); err != nil || !ok {
		t.Fatalf("reschedule: %v %v", ok, err)
	}
	clk.Add(time.Hour)
	if n, _ := r.RunDue(ctx); n != 1 || runs.Load() != 2 {
		t.Fatalf("rescheduled job: %d runs", runs.Load())
	}
}

func TestJobRetriesWithBackoffThenFails(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	name := jobName(t)
	clk := &clock{t: t0}
	var runs atomic.Int32
	r := &confab.JobRunner{Store: s, Now: clk.Now, Log: nil, Handlers: map[string]confab.JobHandler{
		name: func(context.Context, confab.Job) error { runs.Add(1); return errors.New("boom") },
	}}
	if _, err := s.Schedule(ctx, name, "k", t0); err != nil {
		t.Fatal(err)
	}
	var last time.Duration
	for attempt := 1; attempt <= 5; attempt++ {
		if n, _ := r.RunDue(ctx); n != 1 {
			t.Fatalf("attempt %d: ran %d", attempt, n)
		}
		j, _ := s.JobOf(ctx, name, "k")
		if attempt < 5 {
			if j.State != "queued" || j.LastError != "boom" {
				t.Fatalf("attempt %d: %+v", attempt, j)
			}
			wait := j.RunAt.Sub(clk.Now())
			if wait <= last {
				t.Fatalf("attempt %d: wait %v didn't grow from %v", attempt, wait, last)
			}
			last = wait
			if n, _ := r.RunDue(ctx); n != 0 {
				t.Fatalf("attempt %d: ran again before its backoff", attempt)
			}
			clk.Add(wait)
		} else if j.State != "failed" {
			t.Fatalf("after 5 attempts: %+v", j)
		}
	}
	clk.Add(24 * time.Hour)
	if n, _ := r.RunDue(ctx); n != 0 || runs.Load() != 5 {
		t.Fatalf("a failed job ran again: %d runs", runs.Load())
	}
}

func TestJobLeaseEndsAndAnotherRunnerTakesOver(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	name := jobName(t)
	clk := &clock{t: t0}
	started := make(chan struct{})
	r1 := &confab.JobRunner{Store: s, Now: clk.Now, Lease: time.Minute, Handlers: map[string]confab.JobHandler{
		// A handler cut off by shutdown: it gives up with its context.
		name: func(ctx context.Context, _ confab.Job) error { close(started); <-ctx.Done(); return ctx.Err() },
	}}
	if _, err := s.Schedule(ctx, name, "k", t0); err != nil {
		t.Fatal(err)
	}
	cut, stop := context.WithCancel(ctx)
	done := make(chan int)
	go func() { n, _ := r1.RunDue(cut); done <- n }()
	<-started
	stop()
	<-done
	if j, _ := s.JobOf(ctx, name, "k"); j.State != "running" {
		t.Fatalf("a job cut off by shutdown is %q, want running until its lease ends", j.State)
	}
	var runs atomic.Int32
	r2 := &confab.JobRunner{Store: s, Now: clk.Now, Handlers: map[string]confab.JobHandler{
		name: func(context.Context, confab.Job) error { runs.Add(1); return nil },
	}}
	if n, _ := r2.RunDue(ctx); n != 0 {
		t.Fatal("another runner took a job still under lease")
	}
	clk.Add(2 * time.Minute)
	if n, _ := r2.RunDue(ctx); n != 1 || runs.Load() != 1 {
		t.Fatalf("after the lease: ran %d", n)
	}
}

func TestJobsRunInOneRunnerOnly(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	name := jobName(t)
	clk := &clock{t: t0}
	var mu sync.Mutex
	seen := map[string]int{}
	h := map[string]confab.JobHandler{name: func(_ context.Context, j confab.Job) error {
		mu.Lock()
		seen[j.Key]++
		mu.Unlock()
		time.Sleep(time.Millisecond)
		return nil
	}}
	for i := range 40 {
		if _, err := s.Schedule(ctx, name, fmt.Sprint(i), t0); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { _, _ = (&confab.JobRunner{Store: s, Now: clk.Now, Handlers: h}).RunDue(ctx) })
	}
	wg.Wait()
	if len(seen) != 40 {
		t.Fatalf("%d of 40 jobs ran", len(seen))
	}
	for k, n := range seen {
		if n != 1 {
			t.Errorf("job %s ran %d times", k, n)
		}
	}
}

func TestUnscheduleWithdrawsAQueuedJob(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	name := jobName(t)
	if _, err := s.Schedule(ctx, name, "k", t0); err != nil {
		t.Fatal(err)
	}
	if err := s.Unschedule(ctx, name, "k"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.JobOf(ctx, name, "k"); !errors.Is(err, confab.ErrNotFound) {
		t.Fatalf("after unscheduling: %v", err)
	}
}

// A handler that panics fails that job and nothing else, and a job whose
// lease ends with its attempts spent isn't claimed again.
func TestJobPanicIsAFailureAndSpentAttemptsEnd(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	name := jobName(t)
	clk := &clock{t: t0}
	r := &confab.JobRunner{Store: s, Now: clk.Now, Lease: time.Minute, Handlers: map[string]confab.JobHandler{
		name: func(context.Context, confab.Job) error { panic("bug") },
	}}
	if _, err := s.Schedule(ctx, name, "k", t0); err != nil {
		t.Fatal(err)
	}
	if n, err := r.RunDue(ctx); err != nil || n != 1 {
		t.Fatalf("a panicking job: ran %d, %v", n, err)
	}
	j, err := s.JobOf(ctx, name, "k")
	if err != nil || j.State != "queued" || j.LastError == "" {
		t.Fatalf("after a panic: %+v, %v", j, err)
	}
	// Five attempts end in failed, and a 'running' job whose lease ended on
	// its last attempt is failed too, not claimed a sixth time.
	for i := 0; i < 10; i++ {
		clk.Add(24 * time.Hour)
		_, _ = r.RunDue(ctx)
	}
	if j, _ := s.JobOf(ctx, name, "k"); j.State != "failed" || j.Attempts != 5 {
		t.Fatalf("after its attempts: %+v", j)
	}
}
