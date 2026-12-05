package admin

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/epistemer/auth"
	"github.com/epistemer/cfgx"
	"github.com/epistemer/cfgx/store"
	"github.com/epistemer/handlers/middleware"
	"github.com/epistemer/i18n"
	"github.com/epistemer/models/option"
	"github.com/epistemer/ui/components"
	"github.com/epistemer/ui/forms"

	"github.com/epistemer/example/internal/admin/adminroutes"
	"github.com/epistemer/example/internal/confab"
	"github.com/epistemer/example/internal/settings"
)

// Settings pages (epistemer, 2026-12-05: "one per config group"). A setting
// lives at one path in cfgx's group tree, so it is on one page: the page of
// its top-level group. Nested groups are fieldsets of that page. The pages
// come from cfgx's own description of the mutable keys (store.Keys and
// store.List), not from code per setting, so a Mutable key added to the
// schema shows on its group's page, or on a new page, without an edit here.
// Labels are cfgx's settings.<path> keys (the generated labels file).

var (
	L10nSettingsSaved = i18n.Key("page.settings.saved", "The settings were saved; they apply at once.")
	L10nSettingsNav   = i18n.Key("page.settings.nav", "Settings")
	L10nTimeUTC       = i18n.Key("page.settings.time_utc", "In UTC.")
	L10nDurationHelp  = i18n.Key("page.settings.duration_help", "A length of time such as 30m or 1h30m.")
)

// settingsGroup is one top-level group that has a mutable key.
type settingsGroup struct {
	Name  string // the group's first path segment
	Label i18n.Ter
	Keys  []store.Setting // its mutable keys, in the schema's order
}

// settingsGroups lists the pages: every top-level group with a mutable key,
// in the order the schema declares them.
func (h *H) settingsGroups() []settingsGroup {
	var out []settingsGroup
	idx := map[string]int{}
	for _, s := range h.Settings.Store().List() {
		if !s.Mutable {
			continue
		}
		name, _, _ := strings.Cut(s.Key, ".")
		i, ok := idx[name]
		if !ok {
			i = len(out)
			idx[name] = i
			out = append(out, settingsGroup{Name: name, Label: labelOf(name)})
		}
		out[i].Keys = append(out[i].Keys, s)
	}
	return out
}

func (h *H) settingsGroupNamed(name string) (settingsGroup, error) {
	for _, g := range h.settingsGroups() {
		if g.Name == name {
			return g, nil
		}
	}
	return settingsGroup{}, ErrNoSettingsPage
}

var ErrNoSettingsPage = errors.New("no such settings page") // answered as not found below

// labelOf is a group's or key's label: cfgx's generated settings.<path>
// text, or the path when the labels file doesn't know it.
func labelOf(path string) i18n.Ter {
	if l := settings.L10n(path); l != nil {
		return l
	}
	return i18n.Static(path)
}

// readable makes an enum value readable: in_review becomes "In review".
func readable(v string) string {
	v = strings.ReplaceAll(v, "_", " ")
	for i, r := range v {
		return string(unicode.ToUpper(r)) + v[i+len(string(r)):]
	}
	return v
}

// timeKeys are the keys whose text is a time (RFC 3339): cfgx reports them as
// kind "text" (dsl.Text[time.Time]), which says nothing of the value, so the
// few an app has are named here to get a date-and-time input.
var timeKeys = map[string]bool{"cfp.closes_at": true}

// settingField is one key's form field, in the key's canonical text.
type settingField interface {
	text() string
	setText(string)
	fail(error)
}

type boolField struct{ f *forms.Field[bool] }

func (b boolField) text() string { return strconv.FormatBool(b.f.Value()) }
func (b boolField) setText(s string) {
	v, _ := strconv.ParseBool(s)
	b.f.Set(v)
}
func (b boolField) fail(err error) { b.f.Fail(err) }

type intField struct{ f *forms.Field[int] }

func (i intField) text() string { return strconv.Itoa(i.f.Value()) }
func (i intField) setText(s string) {
	if n, err := strconv.Atoi(s); err == nil {
		i.f.Set(n)
	}
}
func (i intField) fail(err error) { i.f.Fail(err) }

type timeField struct{ f *forms.Field[time.Time] }

func (t timeField) text() string {
	if v := t.f.Value(); !v.IsZero() {
		return v.UTC().Format(time.RFC3339)
	}
	return "" // not set
}
func (t timeField) setText(s string) {
	if s == "" {
		t.f.Set(time.Time{})
	} else if v, err := time.Parse(time.RFC3339, s); err == nil {
		t.f.Set(v.UTC())
	}
}
func (t timeField) fail(err error) { t.f.Fail(err) }

type textField struct{ f *forms.Field[string] }

func (t textField) text() string     { return t.f.Value() }
func (t textField) setText(s string) { t.f.Set(s) }
func (t textField) fail(err error)   { t.f.Fail(err) }

// settingsForm is a page's form: one field per mutable key, a nested group
// per nested path segment, field names the key's path below the page's group.
type settingsForm struct {
	*forms.Form
	keys   []store.Setting
	fields map[string]settingField // by the key's full path
}

type settingsNode struct {
	name     string // path segment ("" for the page's root)
	path     string // full path of the group
	keys     []store.Setting
	children []*settingsNode
}

func (n *settingsNode) child(name string) *settingsNode {
	for _, c := range n.children {
		if c.name == name {
			return c
		}
	}
	c := &settingsNode{name: name, path: strings.TrimPrefix(n.path+"."+name, ".")}
	n.children = append(n.children, c)
	return c
}

func newSettingsForm(g settingsGroup) *settingsForm {
	root := &settingsNode{path: g.Name}
	for _, k := range g.Keys {
		rel := strings.Split(strings.TrimPrefix(k.Key, g.Name+"."), ".")
		n := root
		for _, seg := range rel[:len(rel)-1] {
			n = n.child(seg)
		}
		n.keys = append(n.keys, k)
	}
	f := &settingsForm{Form: forms.New(), keys: g.Keys, fields: map[string]settingField{}}
	f.build(root, f.Form)
	return f
}

func (f *settingsForm) build(n *settingsNode, form *forms.Form) {
	for _, k := range n.keys {
		name := k.Key[strings.LastIndex(k.Key, ".")+1:]
		label := labelOf(k.Key)
		switch {
		case k.Type == "bool":
			fl := form.Checkbox(name).Label(label)
			f.fields[k.Key] = boolField{fl}
		case k.Type == "int":
			fl := form.Int(name).Label(label)
			f.fields[k.Key] = intField{fl}
		case k.Type == "time" || timeKeys[k.Key]:
			fl := form.Time(name, "2006-01-02T15:04").Label(label).Help(L10nTimeUTC)
			f.fields[k.Key] = timeField{fl}
		default:
			fl := form.Text(name).Label(label)
			switch {
			case len(k.Enum) > 0:
				opts := make([]option.SelectOption, len(k.Enum))
				for i, v := range k.Enum {
					opts[i] = option.Static(v, readable(v))
				}
				fl.Options(opts...)
			case k.Type == "duration":
				fl.Help(L10nDurationHelp)
			}
			f.fields[k.Key] = textField{fl}
		}
	}
	for _, c := range n.children {
		c := c
		form.Group(c.name, func(g *forms.Form) struct{} {
			g.Label(labelOf(c.path))
			f.build(c, g)
			return struct{}{}
		})
	}
}

// fill sets every field from the key's current value.
func (f *settingsForm) fill() {
	for _, k := range f.keys {
		if fl := f.fields[k.Key]; fl != nil {
			fl.setText(k.Value)
		}
	}
}

// changed is the keys whose submitted value differs from the current one,
// as canonical text. Only those are written: saving a page must not pin the
// settings it didn't change (a stored value hides later changes of a default).
func (f *settingsForm) changed() map[string]string {
	out := map[string]string{}
	for _, k := range f.keys {
		fl := f.fields[k.Key]
		if fl == nil {
			continue
		}
		if now := fl.text(); now != k.Value {
			out[k.Key] = now
		}
	}
	return out
}

//h:key settings
//h:method GET
//h:path /settings
//h:perm settings.manage Change settings
//h:desc Settings
func (h *H) SettingsEdit(w http.ResponseWriter, r *http.Request) error {
	gs := h.settingsGroups()
	if len(gs) == 0 {
		return confab.ErrNotFound
	}
	return middleware.Redirect(w, r, adminroutes.SettingsGroup(gs[0].Name))
}

//h:key settings.group
//h:method GET
//h:path /settings/{group}
//h:perm settings.manage Change settings
//h:param group label Settings page
//h:desc A settings page
func (h *H) SettingsGroup(w http.ResponseWriter, r *http.Request, group string) error {
	g, err := h.settingsGroupNamed(group)
	if err != nil {
		return confab.ErrNotFound
	}
	f := newSettingsForm(g)
	f.fill()
	return h.page(w, r, http.StatusOK, g.Label, settingsPage(g, f))
}

//h:key settings.group_save
//h:method POST
//h:path /settings/{group}
//h:perm settings.manage Change settings
//h:param group label Settings page
//h:desc Save a settings page
func (h *H) SettingsGroupSave(w http.ResponseWriter, r *http.Request, group string) error {
	ctx := r.Context()
	g, err := h.settingsGroupNamed(group)
	if err != nil {
		return confab.ErrNotFound
	}
	f := newSettingsForm(g)
	if !f.Submit(ctx, r) {
		return h.page(w, r, http.StatusUnprocessableEntity, g.Label, settingsPage(g, f))
	}
	who := "unknown"
	if s, ok := auth.From(ctx); ok {
		who = string(s.User)
	}
	changed := f.changed()
	if err := h.Settings.Store().Update(ctx, changed, cfgx.By(who)); err != nil {
		// Each refused setting fails its field with the validator's own error.
		var probs cfgx.Errors
		if !errors.As(err, &probs) {
			return err
		}
		for _, p := range probs {
			slog.WarnContext(ctx, "settings: a value was refused", "key", p.Key, "why", p.Message)
			if fl := f.fields[p.Key]; fl != nil && p.Err != nil {
				fl.fail(p.Err)
			} else {
				f.Fail(ErrSettingsRefused.With(p.Key))
			}
		}
		return h.page(w, r, http.StatusUnprocessableEntity, g.Label, settingsPage(g, f))
	}
	// The closing job follows the date (a new one moves it, an empty one
	// withdraws it) and the reminders queued for the old date are dropped.
	if _, ok := changed["cfp.closes_at"]; ok {
		if err := h.Store.ScheduleCFP(ctx, h.Settings.CFPClosesAt()); err != nil {
			return err
		}
		h.WakeJobs()
	}
	return components.Reply(w, r).Toast(L10nSettingsSaved).Go(adminroutes.SettingsGroup(group))
}
