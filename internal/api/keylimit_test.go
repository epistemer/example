package api

import (
	"testing"
	"time"

	"github.com/epistemer/errors"

	"github.com/epistemer/example/internal/confab"
)

func TestFailureLimiter(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	l := newFailureLimiter(3, time.Minute)
	l.now = func() time.Time { return now }

	for i := 0; i < 3; i++ {
		if w := l.retry("a"); w != 0 {
			t.Fatalf("refused after %d failures: %v", i, w)
		}
		l.fail("a")
		now = now.Add(5 * time.Second)
	}
	// Three failures inside the minute: the oldest leaves it at 12:01:00.
	if w := l.retry("a"); w != 45*time.Second {
		t.Errorf("wait = %v, want 45s", w)
	}
	if w := l.retry("b"); w != 0 {
		t.Errorf("another client is refused: %v", w)
	}
	now = now.Add(46 * time.Second)
	if w := l.retry("a"); w != 0 {
		t.Errorf("still refused a minute on: %v", w)
	}
}

func TestRetryAfterRoundsUp(t *testing.T) {
	for in, want := range map[time.Duration]int{0: 1, 400 * time.Millisecond: 1, time.Second: 1, 1500 * time.Millisecond: 2, 45 * time.Second: 45} {
		if got := retryAfter(in); got != want {
			t.Errorf("retryAfter(%v) = %d, want %d", in, got, want)
		}
	}
}

// The two errors are told apart by their kind, which is what turns them into
// a 429 and a 503 at the edge (errors' kinds, KindOf).
func TestKeyErrorKinds(t *testing.T) {
	if k := errors.KindOf(ErrKeyRateLimited.With(5)); k != errors.RateLimited {
		t.Errorf("rate limit kind = %v", k)
	}
	if k := errors.KindOf(confab.ErrKeyUnavailable.Wrap(errors.New("connection refused"))); k != errors.Unavailable {
		t.Errorf("unavailable kind = %v", k)
	}
	if k := errors.KindOf(confab.ErrKeyInvalid); k != errors.Unauthenticated {
		t.Errorf("invalid kind = %v", k)
	}
}
