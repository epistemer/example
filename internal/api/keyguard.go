package api

import (
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
	"github.com/epistemer/errors"
	"github.com/epistemer/handlers"

	"github.com/epistemer/example/internal/confab"
	"github.com/epistemer/example/internal/models"
)

// KeyHeader carries a partner API key. It is not Authorization: that
// header is the bearer carrier's, and a key is not a session.
const KeyHeader = "X-API-Key"

// KeyGuard admits a request that presents an API key to the permission
// routes its scopes name, and anything else to the guard it wraps. A key
// never reaches a route that needs a session (a key isn't one), a route
// whose permission it wasn't given, or one its owner no longer holds.
type KeyGuard struct {
	handlers.Guard
	Store  *confab.Store
	Access *access.Access

	once  sync.Once
	perms map[string]*access.Perm

	// Wrong keys per client; the zero value lets ten a minute through.
	limitOnce sync.Once
	limit     *failureLimiter
}

var _ handlers.Guard = (*KeyGuard)(nil)

func (g *KeyGuard) perm(key string) *access.Perm {
	g.once.Do(func() {
		g.perms = map[string]*access.Perm{}
		for _, p := range access.Permissions() {
			g.perms[p.Key()] = p
		}
	})
	return g.perms[key]
}

// verify answers the key a request presented: nil, nil without one;
// ErrNoSession for one that is wrong, revoked or whose owner is gone or
// disabled; any other error as it is (an outage is a 500, not a 401 that
// tells a partner to give up).
func (g *KeyGuard) verify(r *http.Request) (*models.ApiKey, error) {
	key := r.Header.Get(KeyHeader)
	if key == "" {
		return nil, nil
	}
	g.limitOnce.Do(func() {
		if g.limit == nil {
			g.limit = newFailureLimiter(10, time.Minute)
		}
	})
	who := client(r)
	if wait := g.limit.retry(who); wait > 0 {
		return nil, ErrKeyRateLimited.With(retryAfter(wait))
	}
	k, err := g.Store.VerifyAPIKey(r.Context(), key)
	if errors.Is(err, confab.ErrKeyInvalid) {
		g.limit.fail(who)
		return nil, auth.ErrNoSession // 401 for a wrong key, as for no session
	}
	if err != nil {
		return nil, err
	}
	// A key works while its owner does: a suspended or removed account's
	// keys stop, even if its group memberships remain.
	owner, err := (confab.Directory{S: g.Store}).Get(r.Context(), auth.UserID(k.Owner))
	if errors.Is(err, auth.ErrNoUser) || err == nil && owner.Disabled {
		return nil, auth.ErrNoSession
	}
	if err != nil {
		return nil, err
	}
	return &k, nil
}

// allows says whether an authenticated key may use a route.
func (g *KeyGuard) allows(r *http.Request, k models.ApiKey, rt handlers.Route) error {
	if rt.Auth == handlers.Public {
		return nil
	}
	if rt.Auth != handlers.Permission || !slices.Contains(k.Scopes, rt.Permission) {
		return auth.ErrForbidden
	}
	p := g.perm(rt.Permission)
	if p == nil {
		return auth.ErrForbidden
	}
	// The owner may have lost the permission since the key was made.
	return g.Access.Check(r.Context(), auth.UserID(k.Owner), p)
}

func (g *KeyGuard) Check(r *http.Request, rt handlers.Route) error {
	k, err := g.verify(r)
	if err != nil {
		return err
	}
	if k == nil {
		return g.Guard.Check(r, rt)
	}
	if err := g.allows(r, *k, rt); err != nil {
		return err
	}
	g.Store.UsedAPIKey(r.Context(), *k)
	return nil
}

// Admit authenticates the key once and answers per route.
func (g *KeyGuard) Admit(r *http.Request) (func(handlers.Route) bool, error) {
	k, err := g.verify(r)
	if err != nil {
		return nil, err
	}
	if k == nil {
		return g.Guard.Admit(r)
	}
	return func(rt handlers.Route) bool { return g.allows(r, *k, rt) == nil }, nil
}
