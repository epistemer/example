package admin

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strconv"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
	"github.com/epistemer/errors"
	"github.com/epistemer/handlers"
	"github.com/epistemer/i18n"
	"github.com/epistemer/models/listing"
	"github.com/epistemer/models/option"
	"github.com/epistemer/ui/actions"
	"github.com/epistemer/ui/components"
	"github.com/epistemer/ui/forms"
	"github.com/epistemer/ui/forms/rule"
	"github.com/epistemer/ui/icons"
	"github.com/epistemer/ui/tables"

	"github.com/epistemer/example/internal/admin/adminroutes"
	"github.com/epistemer/example/internal/api/apiroutes"
	"github.com/epistemer/example/internal/models"
)

// Partner API keys (neozp roadmap I3, part C): staff create a key that
// names the API permissions it may use, copy it once, and revoke it. The
// guard on the JSON API (internal/api/keyguard.go) does the rest.

var (
	L10nKeyName    = i18n.Key("page.keys.name", "Name")
	L10nKeyScopes  = i18n.Key("page.keys.scopes", "Permissions")
	L10nKeyScopesH = i18n.Key("page.keys.scopes_help", "What the key may do on the JSON API. Never more than you may do yourself.")
	L10nKeyCreate  = i18n.Key("page.keys.create", "Create a key")
	L10nKeyCreated = i18n.Key("page.keys.created", "The key is shown once. Copy it now: Confab keeps only a hash.")
	L10nKeyRevoke  = i18n.Key("page.keys.revoke", "Revoke")
	L10nKeyRevokeQ = i18n.Key("page.keys.revoke_question", "Revoke this key? Requests that use it stop at once.")
	L10nKeyRevoked = i18n.Key("page.keys.revoked", "The key was revoked.")
	L10nKeyHeader  = i18n.Key("page.keys.header", "Send it in the %s header of every request.")
	ErrKeyNotYours = errors.Key("errors.confab.key_not_yours", "you can't give a key a permission you don't hold", errors.Forbidden)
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

var kc = models.ApiKeyViewColumns

var KeysTable = tables.New("api-keys", kc.ID,
	tables.Col(kc.Name).Searchable().Sortable(),
	tables.Col(kc.Prefix),
	tables.Col(kc.Owner).Sortable(),
	tables.Col(kc.Scopes),
	tables.Col(kc.Status).Filter(),
	tables.Col(kc.CreatedAt).Sortable(),
	tables.Col(kc.LastUsedAt).Sortable(),
).
	Label(adminroutes.L10nApiKeys).
	RowLabel(kc.Name).
	Sort(kc.CreatedAt, tables.Desc).
	Actions(keyActions)

var KeysView = components.TableOf(KeysTable).Cell(kc.Status, statusBadge(func(k models.ApiKeyView) option.SelectOption {
	return option.Static(k.Status, k.Status)
}))

var RevokeKey = actions.New(L10nKeyRevoke).Icon(icons.Trash()).Danger().Confirm(L10nKeyRevokeQ)

func keyActions(ctx context.Context, k models.ApiKeyView) []actions.Item {
	return actions.Resolve(ctx,
		RevokeKey.To(adminroutes.ApiKeysRevoke(k.ID)).If(k.Status == "active"),
	)
}

func (h *H) keysPage(w http.ResponseWriter, r *http.Request, status int, f *KeyForm, key string) error {
	if key != "" {
		// The only response that ever holds a key: no cache keeps it, and
		// nothing below may drop it, since the key is gone for good once
		// this page is: not the table's fragment, not a failed listing.
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
	}
	st := KeysTable.Bind(r)
	v := st.Rejected()
	if st.Valid() {
		rows, total, err := h.Store.ListApiKeyView(r.Context(), st)
		switch {
		case err != nil && key == "":
			return err
		case err != nil:
			slog.ErrorContext(r.Context(), "admin: listing API keys after creating one", "err", err)
			v = st.Page(nil, 0)
		default:
			v = st.Page(rows, total)
		}
	}
	if status == http.StatusOK && key == "" {
		status = st.Answer(w, r)
	}
	if key == "" && tables.Targeted(r, KeysTable) {
		return render(w, r, status, KeysView.Page(v))
	}
	return h.page(w, r, status, adminroutes.L10nApiKeys, keysPageBody(f, key, KeysView.Page(v)))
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
//h:desc Create an API key
func (h *H) ApiKeysCreate(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	f := NewKeyForm(keyScopes())
	if !f.Submit(ctx, r) {
		return h.keysPage(w, r, http.StatusUnprocessableEntity, f, "")
	}
	sess, _ := auth.From(ctx)
	// A key never holds more than its creator does.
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
	}
	_, key, err := h.Store.NewAPIKey(ctx, string(sess.User), f.Name.Value(), f.Scopes.Value())
	if err != nil {
		return err
	}
	return h.keysPage(w, r, http.StatusOK, NewKeyForm(keyScopes()), key)
}

//h:key api_keys.revoke
//h:method POST
//h:path /api-keys/{id}/revoke
//h:perm api_keys.manage
//h:param id label Key number
//h:desc Revoke an API key
func (h *H) ApiKeysRevoke(w http.ResponseWriter, r *http.Request, id int64) error {
	ctx := r.Context()
	if err := h.Store.Revoke(ctx, id); err != nil {
		return err
	}
	rows, _, err := h.Store.ListApiKeyView(ctx, byKeyID(id))
	if err != nil || len(rows) == 0 {
		return components.Reply(w, r).Toast(L10nKeyRevoked).Refresh(KeysTable.ID()).Else(adminroutes.ApiKeys())
	}
	return components.Reply(w, r).Toast(L10nKeyRevoked).
		Replace(KeysTable.RowID(strconv.FormatInt(id, 10)), KeysView.Row(rows[0])).Else(adminroutes.ApiKeys())
}

func permByKey(key string) *access.Perm {
	for _, p := range access.Permissions() {
		if p.Key() == key {
			return p
		}
	}
	return nil
}

func byKeyID(id int64) listing.Query {
	return listing.Query{Filters: []listing.Filter{{Column: kc.ID.Name, Op: listing.Eq, Value: id}}, Limit: 1}
}
