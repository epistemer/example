package api

import (
	"net"
	"net/http"
	"sync"
	"time"
)

// failureLimiter counts the wrong API keys a client presents, so a partner's
// key can't be guessed by trying: after max failures inside window, the client
// is refused (ErrKeyRateLimited, kind RateLimited, so a 429) until the oldest
// failure leaves the window. It is per process, like the sessions' throttle in
// auth: a deployment with several replicas lets each count its own.
type failureLimiter struct {
	max    int
	window time.Duration
	now    func() time.Time

	mu   sync.Mutex
	seen map[string][]time.Time
}

func newFailureLimiter(max int, window time.Duration) *failureLimiter {
	return &failureLimiter{max: max, window: window, now: time.Now, seen: map[string][]time.Time{}}
}

// client is who a request is from: its address, without the port. A proxy in
// front would set it from a header it trusts; Confab serves directly.
func client(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// retry says how long the client must wait, or 0 when it may try.
func (l *failureLimiter) retry(who string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	live := l.prune(who)
	if len(live) < l.max {
		return 0
	}
	return live[0].Add(l.window).Sub(l.now())
}

// fail records a wrong key.
func (l *failureLimiter) fail(who string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	live := l.prune(who)
	if len(l.seen) > 10_000 { // a flood of addresses: forget the oldest, not the memory
		l.seen = map[string][]time.Time{}
	}
	l.seen[who] = append(live, l.now())
}

func (l *failureLimiter) prune(who string) []time.Time {
	cut := l.now().Add(-l.window)
	live := l.seen[who][:0]
	for _, t := range l.seen[who] {
		if t.After(cut) {
			live = append(live, t)
		}
	}
	if len(live) == 0 {
		delete(l.seen, who)
	} else {
		l.seen[who] = live
	}
	return live
}
