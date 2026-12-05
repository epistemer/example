package main

import (
	"net/http"
	"time"

	"github.com/epistemer/handlers"
)

// cappedGuard lets the setting security.step_up_window shorten what a route's
// //h:within says. A directive's window is fixed in the source (5m), and
// handlers has no way for an app to scale it (finding F84), so Confab wraps its
// guard: a route asks for the shorter of its own window and the setting's. The
// browser tests set the setting to four seconds to meet a stale proof without
// waiting five minutes; a deployment may shorten the window the same way and
// never lengthen it. Admit ignores the window, as below.
type cappedGuard struct {
	handlers.Guard
	max time.Duration
}

func capWithin(g handlers.Guard, max time.Duration) handlers.Guard {
	if max <= 0 {
		return g
	}
	return cappedGuard{Guard: g, max: max}
}

func (g cappedGuard) cap(rt handlers.Route) handlers.Route {
	if rt.Within > g.max {
		rt.Within = g.max
	}
	return rt
}

func (g cappedGuard) Prepare(rt handlers.Route) error { return g.Guard.Prepare(g.cap(rt)) }

func (g cappedGuard) Check(r *http.Request, rt handlers.Route) error {
	return g.Guard.Check(r, g.cap(rt))
}

// Admit answers which routes a person may see, with the window left out: an
// action whose proof has gone stale stays on the page, and clicking it sends
// the person through the step-up (the error page's ErrStale redirect). With the
// window in, authguard's Admit would hide the action and leave nothing to click
// (finding F87).
func (g cappedGuard) Admit(r *http.Request) (func(handlers.Route) bool, error) {
	ok, err := g.Guard.Admit(r)
	if err != nil {
		return nil, err
	}
	return func(rt handlers.Route) bool {
		rt.Within = 0
		return ok(rt)
	}, nil
}
