package api

import (
	"context"
	"net/http"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/apikey"
	"github.com/epistemer/errors"
	"github.com/epistemer/handlers"
)

// OwnerGuard refuses a request whose key belongs to someone who is gone or
// disabled. authguard.WithAPIKeys asks the key's scopes and the owner's
// permissions, and knows nothing of an account's state: a suspended account
// keeps its group memberships. A key's owner is looked up per request, as the
// hand-written guard did, so a disabled account's keys stop at once
// (apikey's guide: RevokeOwner on removal, and this for a disabling that
// happens elsewhere, F66-F75). A wrong key goes on to the inner guard, which
// answers and counts it.
type OwnerGuard struct {
	handlers.Guard
	Keys  *apikey.Store
	Users interface {
		Get(context.Context, auth.UserID) (auth.User, error)
	}
	Header string
}

var _ handlers.Guard = OwnerGuard{}

func (g OwnerGuard) owner(r *http.Request) error {
	presented := r.Header.Get(g.Header)
	if presented == "" {
		return nil
	}
	k, err := g.Keys.Verify(r.Context(), presented)
	if err != nil {
		return nil // wrong, revoked or an outage: the inner guard answers it
	}
	u, err := g.Users.Get(r.Context(), k.Owner)
	if errors.Is(err, auth.ErrNoUser) || err == nil && u.Disabled {
		return auth.ErrNoSession // as a wrong key: 401
	}
	return err
}

func (g OwnerGuard) Check(r *http.Request, rt handlers.Route) error {
	if err := g.owner(r); err != nil {
		return err
	}
	return g.Guard.Check(r, rt)
}

func (g OwnerGuard) Admit(r *http.Request) (func(handlers.Route) bool, error) {
	if err := g.owner(r); err != nil {
		return nil, err
	}
	return g.Guard.Admit(r)
}
