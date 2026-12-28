package admin

import (
	"log/slog"
	"net/http"
	"slices"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
	"github.com/epistemer/auth/apikey"
	"github.com/epistemer/errors"
	"github.com/epistemer/handlers"
	"github.com/epistemer/i18n"
	"github.com/epistemer/models/option"
	"github.com/epistemer/ui/components"
	"github.com/epistemer/ui/forms"
	"github.com/epistemer/ui/forms/rule"

	"github.com/epistemer/example/internal/admin/adminroutes"
	"github.com/epistemer/example/internal/api/apiroutes"
	"github.com/epistemer/example/internal/confab"
)

// Partner API keys (neozp roadmap I3, part C): staff create a key that
// names the API permissions it may use, copy it once, and revoke it. The keys
// are auth/apikey's, and the guard on the JSON API is handlers'
// authguard.WithAPIKeys (F56, auth A33, handlers A13): Confab keeps only these
// pages.

var (
	L10nKeyName      = i18n.Key("page.keys.name", "Name")
	L10nKeyID        = i18n.Key("page.keys.id", "Key")
	L10nKeyOwner     = i18n.Key("page.keys.owner", "Created by")
	L10nKeyStatus    = i18n.Key("page.keys.status", "Status")
	L10nKeyCreatedAt = i18n.Key("page.keys.created_at", "Created")
	L10nKeyLastUsed  = i18n.Key("page.keys.last_used", "Last used")
	L10nKeyScopes    = i18n.Key("page.keys.scopes", "Permissions")
	L10nKeyScopesH   = i18n.Key("page.keys.scopes_help", "What the key may do on the JSON API. Never more than you may do yourself.")
	L10nKeyCreate    = i18n.Key("page.keys.create", "Create a key")
	L10nKeyCreated   = i18n.Key("page.keys.created", "The key is shown once. Copy it now: Confab keeps only a hash.")
	L10nKeyRevoke    = i18n.Key("page.keys.revoke", "Revoke")
	L10nKeyRevokeQ   = i18n.Key("page.keys.revoke_question", "Revoke this key? Requests that use it stop at once.")
	L10nKeyRevoked   = i18n.Key("page.keys.revoked", "The key was revoked.")
	L10nKeyHeader    = i18n.Key("page.keys.header", "Send it in the %s header of every request.")
	ErrKeyNotYours   = errors.Key("errors.confab.key_not_yours", "you can't give a key a permission you don't hold", errors.Forbidden)
)

// KeyForm names a key and the permissions it may use.
type KeyForm struct {
	*forms.Form
	Name   *forms.Field[string]
	Scopes *forms.Field[[]string]
}

func NewKeyForm(opts []option.SelectOption) *KeyForm {
	f := &KeyForm{Form: forms.New()}
	f.Name = f.Text("name").Label(L10nKeyName).Required().Is(rule.MaxLen(80))
	f.Scopes = f.Texts("scopes").Label(L10nKeyScopes).Help(L10nKeyScopesH).Options(opts...).Is(rule.MinItems[string](1))
	return f
}

// keyScopes are the permissions the JSON API's routes use: what a key can
// be given.
func keyScopes() []option.SelectOption {
	var out []option.SelectOption
	seen := map[string]bool{}
	for _, rt := range apiroutes.Routes {
		if rt.Auth != handlers.Permission || seen[rt.Permission] {
			continue
		}
		seen[rt.Permission] = true
		out = append(out, option.Static(rt.Permission, rt.Permission))
	}
	slices.SortFunc(out, func(a, b option.SelectOption) int { return compareStrings(a.Value(), b.Value()) })
	return out
}

func compareStrings(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// keysPage lists every key, the newest first, beside the create form. A key
// just made is shown once, in the one response that ever holds it.
func (h *H) keysPage(w http.ResponseWriter, r *http.Request, status int, f *KeyForm, key string) error {
	if key != "" {
		// No cache keeps it, and nothing below may drop it, since the key is
		// gone for good once this page is.
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
	}
	keys, err := h.Keys.ListAll(r.Context())
	if err != nil {
		if key == "" {
			return err
		}
		// The listing failed after the key was made: show the key anyway.
		slog.ErrorContext(r.Context(), "admin: listing API keys after creating one", "err", err)
		keys = nil
	}
	slices.SortFunc(keys, func(a, b apikey.Key) int { return b.Created.Compare(a.Created) })
	return h.page(w, r, status, adminroutes.L10nApiKeys, keysPageBody(f, key, keys))
}

//h:key api_keys
//h:method GET
//h:path /api-keys
//h:perm api_keys.manage Manage API keys
//h:view
//h:search
//h:desc API keys
func (h *H) ApiKeys(w http.ResponseWriter, r *http.Request) error {
	return h.keysPage(w, r, http.StatusOK, NewKeyForm(keyScopes()), "")
}

//h:key api_keys.create
//h:method POST
//h:path /api-keys
//h:perm api_keys.manage
//h:within 5m
//h:desc Create an API key
func (h *H) ApiKeysCreate(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	f := NewKeyForm(keyScopes())
	if !f.Submit(ctx, r) {
		return h.keysPage(w, r, http.StatusUnprocessableEntity, f, "")
	}
	sess, _ := auth.From(ctx)
	// A key never holds more than its creator does.
	perms := make([]*access.Perm, 0, len(f.Scopes.Value()))
	for _, s := range f.Scopes.Value() {
		p := permByKey(s)
		if p == nil {
			f.Scopes.Fail(ErrKeyNotYours)
			return h.keysPage(w, r, http.StatusUnprocessableEntity, f, "")
		}
		if err := h.Access.Check(ctx, sess.User, p); err != nil {
			f.Scopes.Fail(ErrKeyNotYours)
			return h.keysPage(w, r, http.StatusUnprocessableEntity, f, "")
		}
		perms = append(perms, p)
	}
	_, token, err := h.Keys.CreateFor(ctx, sess.User, f.Name.Value(), perms)
	if err != nil {
		return err
	}
	return h.keysPage(w, r, http.StatusOK, NewKeyForm(keyScopes()), token)
}

//h:key api_keys.revoke
//h:method POST
//h:path /api-keys/{id}/revoke
//h:perm api_keys.manage
//h:param id label Key
//h:desc Revoke an API key
func (h *H) ApiKeysRevoke(w http.ResponseWriter, r *http.Request, id string) error {
	if err := h.Keys.Revoke(r.Context(), id); err != nil {
		if errors.Is(err, apikey.ErrNotFound) {
			return confab.ErrNotFound
		}
		return err
	}
	return components.Reply(w, r).Success(L10nKeyRevoked).Go(adminroutes.ApiKeys())
}

func permByKey(key string) *access.Perm {
	return access.Lookup(key)
}

// permKeys are the permissions' keys, for display.
func permKeys(perms []*access.Perm) []string {
	keys := make([]string, len(perms))
	for i, p := range perms {
		keys[i] = p.Key()
	}
	return keys
}
