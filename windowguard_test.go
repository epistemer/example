package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/epistemer/handlers"
)

type recordingGuard struct{ seen []time.Duration }

func (g *recordingGuard) Prepare(rt handlers.Route) error {
	g.seen = append(g.seen, rt.Within)
	return nil
}
func (g *recordingGuard) Check(_ *http.Request, rt handlers.Route) error {
	g.seen = append(g.seen, rt.Within)
	return nil
}
func (g *recordingGuard) Admit(*http.Request) (func(handlers.Route) bool, error) {
	return func(rt handlers.Route) bool { g.seen = append(g.seen, rt.Within); return true }, nil
}

// The setting shortens a route's window and never lengthens it (F52, F84).
func TestCappedGuardOnlyShortens(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range []struct{ route, max, want time.Duration }{
		{5 * time.Minute, 4 * time.Second, 4 * time.Second},
		{5 * time.Minute, time.Hour, 5 * time.Minute},
		{0, 4 * time.Second, 0}, // a route with no window stays without one
	} {
		rec := &recordingGuard{}
		g := capWithin(rec, c.max)
		rt := handlers.Route{Within: c.route}
		_ = g.Prepare(rt)
		_ = g.Check(r, rt)
		admit, err := g.Admit(r)
		if err != nil {
			t.Fatal(err)
		}
		admit(rt)
		// Prepare and Check see the capped window; Admit, which decides what a
		// person is shown, sees none, so a stale proof doesn't hide an action.
		wants := []time.Duration{c.want, c.want, 0}
		for i, got := range rec.seen {
			if got != wants[i] {
				t.Errorf("route %v, max %v: call %d saw %v, want %v", c.route, c.max, i, got, wants[i])
			}
		}
		if len(rec.seen) != 3 {
			t.Errorf("seen %d calls, want 3", len(rec.seen))
		}
	}
	if g := capWithin(&recordingGuard{}, 0); g == nil {
		t.Fatal("a zero cap must keep the guard")
	}
}
