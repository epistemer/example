// Package portal is the speakers' side of Confab: a second routes package,
// /portal, for a second population. A speaker signs in with the same auth
// as the staff and edits only their own talks; the permission opens the
// portal, and the resource check, in the store, scopes it to one speaker.
package portal

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/a-h/templ"
	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
	"github.com/epistemer/errors"
	"github.com/epistemer/handlers"
	"github.com/epistemer/handlers/middleware"
	"github.com/epistemer/i18n"
	"github.com/epistemer/ui/actions"
	"github.com/epistemer/ui/components"
	"github.com/epistemer/ui/inputs"
	"github.com/epistemer/ui/theme"

	"github.com/epistemer/example/internal/admin"
	"github.com/epistemer/example/internal/admin/adminroutes"
	"github.com/epistemer/example/internal/confab"
	"github.com/epistemer/example/internal/ids"
	"github.com/epistemer/example/internal/models"
	"github.com/epistemer/example/internal/portal/portalroutes"
)

// H holds what the portal's handlers need.
type H struct {
	Store  *confab.Store
	Auth   *auth.Auth
	Access *access.Access
	Guard  handlers.Guard
	Theme  *theme.Theme
	Tr     *i18n.Translator
	Rules  confab.Rules
	Flash  *middleware.Flash
}

// Middleware gives the request what pages read from the context.
func (h *H) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { next.ServeHTTP(w, h.request(r)) })
}

func (h *H) request(r *http.Request) *http.Request {
	admit, err := h.Guard.Admit(r)
	if err != nil {
		slog.WarnContext(r.Context(), "portal: admit", "err", err)
	}
	ctx := actions.Gate.With(r.Context(), handlers.Gate(admit))
	ctx = inputs.WithLabelCache(ctx)
	ctx = admin.CurrentTheme.With(ctx, h.Theme)
	ctx = components.Flash.With(ctx, h.Flash)
	return r.WithContext(ctx)
}

// speaker is the signed-in speaker's id: a user of the other population is
// refused here, whatever permission they hold.
func speaker(ctx context.Context) (ids.SpeakerID, error) {
	s, ok := auth.From(ctx)
	if !ok {
		return 0, auth.ErrNoSession
	}
	id, ok := confab.SpeakerOf(s.User)
	if !ok {
		return 0, auth.ErrForbidden
	}
	return id, nil
}

func render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) error {
	var b bytes.Buffer
	if err := c.Render(r.Context(), &b); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, err := w.Write(b.Bytes())
	return err
}

func (h *H) page(w http.ResponseWriter, r *http.Request, status int, title i18n.Ter, body templ.Component) error {
	return render(w, r, status, shell(r, title, body))
}

// ErrorPage answers the portal's errors in the portal's shell. Someone
// without a session goes to the one sign-in page, which is the admin's.
func (h *H) ErrorPage(w http.ResponseWriter, r *http.Request, err error) {
	middleware.ErrorPage(h.errorPage)(w, h.request(r), err)
}

func (h *H) errorPage(w http.ResponseWriter, r *http.Request, status int, err error) error {
	if errors.Is(err, auth.ErrNoSession) && r.Method == http.MethodGet {
		return middleware.Redirect(w, r, adminroutes.SignIn())
	}
	if d, ok := auth.RetryAfter(err); ok {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int((d+time.Second-1)/time.Second))))
	}
	if middleware.HTMX(r) {
		w.Header().Set("HX-Reswap", "none")
		return render(w, r, status, errorToast(err))
	}
	return render(w, r, status, shell(r, L10nErrorTitle, errorBody(status, err)))
}

var _ = portalroutes.Prefix

// ownTalk is the talk of the signed-in speaker, or confab.ErrNotFound: auth's
// scoped permission (talk.edit, with the store's TalkOwner) says whether it
// is theirs, and the store's own SpeakerTalk check stays under it. Another
// speaker's talk is a 404, as one that doesn't exist, so a number says nothing.
func (h *H) ownTalk(ctx context.Context, sp ids.SpeakerID, id ids.TalkID) (models.Talk, error) {
	err := h.Auth.Check(ctx, h.Access.CanOn(confab.PermTalkEdit, auth.Resource{Kind: "talk", ID: strconv.FormatInt(int64(id), 10)}))
	switch {
	case errors.Is(err, auth.ErrForbidden):
		return models.Talk{}, confab.ErrNotFound
	case err != nil:
		return models.Talk{}, err
	}
	return h.Store.SpeakerTalk(ctx, sp, id)
}
