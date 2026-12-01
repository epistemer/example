package api

import (
	"net/http"
	"slices"
	"sync"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
	"github.com/epistemer/handlers"

	"github.com/epistemer/example/internal/confab"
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

func (g *KeyGuard) Check(r *http.Request, rt handlers.Route) error {
	key := r.Header.Get(KeyHeader)
	if key == "" {
		return g.Guard.Check(r, rt)
	}
	k, err := g.Store.VerifyAPIKey(r.Context(), key)
	if err != nil {
		return auth.ErrNoSession // 401 for a wrong key, as for no session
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

func (g *KeyGuard) Admit(r *http.Request) (func(handlers.Route) bool, error) {
	if r.Header.Get(KeyHeader) == "" {
		return g.Guard.Admit(r)
	}
	return func(rt handlers.Route) bool {
		if rt.Auth == handlers.Public {
			return true
		}
		return g.Check(r, rt) == nil
	}, nil
}
