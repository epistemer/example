package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
	"github.com/epistemer/auth/apikey/apikeytest"
	"github.com/epistemer/errors"
	"github.com/epistemer/handlers"

	"github.com/epistemer/example/internal/api/apiroutes"
)

type innerGuard struct{ checks int }

func (g *innerGuard) Prepare(handlers.Route) error { return nil }
func (g *innerGuard) Check(*http.Request, handlers.Route) error {
	g.checks++
	return nil
}
func (g *innerGuard) Admit(*http.Request) (func(handlers.Route) bool, error) {
	return func(handlers.Route) bool { return true }, nil
}

type users map[auth.UserID]auth.User

func (u users) Get(_ context.Context, id auth.UserID) (auth.User, error) {
	if x, ok := u[id]; ok {
		return x, nil
	}
	return auth.User{}, auth.ErrNoUser
}

// A key stops with its owner: a disabled or removed account's keys answer 401
// even though its group memberships remain; a wrong key goes on to the inner
// guard; a request without a key does too.
func TestOwnerGuardStopsADisabledOwnersKey(t *testing.T) {
	keys, _ := apikeytest.New(t)
	ctx := t.Context()
	read := []*access.Perm{apiroutes.PermApiTalksRead}
	_, live, err := keys.CreateFor(ctx, "u-live", "live", read)
	if err != nil {
		t.Fatal(err)
	}
	_, off, err := keys.CreateFor(ctx, "u-off", "off", read)
	if err != nil {
		t.Fatal(err)
	}
	_, gone, err := keys.CreateFor(ctx, "u-gone", "gone", read)
	if err != nil {
		t.Fatal(err)
	}
	inner := &innerGuard{}
	g := OwnerGuard{Guard: inner, Keys: keys, Header: KeyHeader, Users: users{
		"u-live": {ID: "u-live"}, "u-off": {ID: "u-off", Disabled: true},
	}}
	for _, c := range []struct {
		name, key string
		wantErr   bool
	}{
		{"a live owner", live, false},
		{"a disabled owner", off, true},
		{"a removed owner", gone, true},
		{"a wrong key", "cfk_nosuchkey_secret", false}, // the inner guard answers it
		{"no key", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/api/v1/talks", nil)
			if c.key != "" {
				r.Header.Set(KeyHeader, c.key)
			}
			before := inner.checks
			err := g.Check(r, handlers.Route{})
			if c.wantErr {
				if !errors.Is(err, auth.ErrNoSession) {
					t.Fatalf("Check = %v, want ErrNoSession", err)
				}
				if inner.checks != before {
					t.Error("the inner guard saw a refused key")
				}
				if _, err := g.Admit(r); !errors.Is(err, auth.ErrNoSession) {
					t.Errorf("Admit = %v, want ErrNoSession", err)
				}
				return
			}
			if err != nil || inner.checks != before+1 {
				t.Fatalf("Check = %v, inner checks %d->%d", err, before, inner.checks)
			}
		})
	}
}
