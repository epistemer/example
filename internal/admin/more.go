package admin

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/epistemer/cfgx"
	"github.com/epistemer/errors"
	"github.com/epistemer/handlers/middleware"
	"github.com/epistemer/i18n"
	"github.com/epistemer/models/column"
	"github.com/epistemer/models/listing"
	"github.com/epistemer/ui"
	"github.com/epistemer/ui/actions"
	"github.com/epistemer/ui/components"
	"github.com/epistemer/ui/forms"
	"github.com/epistemer/ui/forms/rule"
	"github.com/epistemer/ui/icons"
	"github.com/epistemer/ui/tables"

	"github.com/epistemer/auth"

	"github.com/epistemer/example/internal/admin/adminroutes"
	"github.com/epistemer/example/internal/ids"
	"github.com/epistemer/example/internal/models"
	"github.com/epistemer/example/internal/settings"
)

var (
	L10nWelcome       = i18n.Key("page.dashboard.welcome", "Welcome back")
	L10nUnverified    = i18n.Key("page.dashboard.unverified", "You signed in with one proof: pages that change the programme ask for the emailed code too.")
	L10nClosesAtHelp  = i18n.Key("page.settings.closes_at_help", "In UTC. The call closes by itself then, and speakers with talks waiting get a reminder three days before.")
	L10nCFPOpen       = i18n.Key("page.dashboard.cfp_open", "The call for papers is open.")
	L10nCFPShut       = i18n.Key("page.dashboard.cfp_closed", "The call for papers is closed.")
	L10nSettingsSaved = i18n.Key("page.settings.saved", "The settings were saved; they apply at once.")
	L10nCFPSection    = i18n.Key("page.settings.cfp", "Call for papers")
	L10nThemeSection  = i18n.Key("page.settings.theme", "Look")
	L10nTranslation   = i18n.Key("page.translations.text", "Translation")
	L10nKey           = i18n.Key("page.translations.key", "Key")
	L10nSourceText    = i18n.Key("page.translations.source", "English")
	L10nEdited        = i18n.Key("page.translations.edited", "Edited")
	L10nTransSaved    = i18n.Key("page.translations.saved", "The translation was saved.")
	L10nTransReset    = i18n.Key("page.translations.reset", "Back to the English")
	L10nResetQ        = i18n.Key("page.translations.reset_question", "Drop this translation?")
	L10nLanguage      = i18n.Key("page.translations.language", "Language")
	L10nOrphans       = i18n.Key("page.translations.orphans", "Some texts are no longer in the app: their translations stay until you remove them.")
	L10nPrune         = i18n.Key("page.translations.prune", "Remove them")
	L10nPruneQ        = i18n.Key("page.translations.prune_question", "Remove the translations of texts the app no longer has, in every language?")
	L10nPruned        = i18n.Key("page.translations.pruned", "Texts removed: %d.")
)

//h:key dashboard
//h:method GET
//h:path /
//h:auth unverified
//h:perm staff Use the back office
//h:search
//h:desc Dashboard
func (h *H) Dashboard(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	count := func(f func(context.Context, listing.Source) (int64, error)) int64 {
		n, _ := f(ctx, listing.Query{Limit: 1})
		return n
	}
	ev := count(func(ctx context.Context, s listing.Source) (int64, error) {
		_, n, err := h.Store.ListEventView(ctx, s)
		return n, err
	})
	tk := count(func(ctx context.Context, s listing.Source) (int64, error) {
		_, n, err := h.Store.ListTalkView(ctx, s)
		return n, err
	})
	sp := count(func(ctx context.Context, s listing.Source) (int64, error) {
		_, n, err := h.Store.ListSpeakerView(ctx, s)
		return n, err
	})
	sess, _ := auth.From(ctx)
	return h.page(w, r, http.StatusOK, adminroutes.L10nDashboard, dashboardPage(sess, h.Settings.CFPClosed(), ev, tk, sp))
}

//h:key account
//h:method GET
//h:path /account
//h:auth unverified
//h:perm staff Use the back office
//h:desc Your account
func (h *H) Account(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	sess, _ := auth.From(ctx)
	sessions, err := h.Auth.Sessions(ctx, sess.User)
	if err != nil {
		return err
	}
	return h.page(w, r, http.StatusOK, adminroutes.L10nAccount, accountPage(sess, sessions))
}

//h:key file
//h:method GET
//h:path /files/{key...}
//h:auth session
//h:param key label File
//h:desc A stored file
func (h *H) File(w http.ResponseWriter, r *http.Request, key string) error {
	f, err := h.Files.Open(r.Context(), key)
	if err != nil {
		return err
	}
	defer f.Close()
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", f.ModTime(), f)
	return nil
}

//h:key palette.search
//h:method GET
//h:path /palette
//h:auth session
//h:desc Search pages
func (h *H) PaletteSearch(w http.ResponseWriter, r *http.Request) error {
	return h.Palette.Search(w, r)
}

//h:key palette.form
//h:method GET
//h:path /palette/{key}/form
//h:auth session
//h:param key label Page
//h:desc Fill in a page's address
func (h *H) PaletteForm(w http.ResponseWriter, r *http.Request, key string) error {
	return h.Palette.Form(w, r, key)
}

//h:key palette.go
//h:method GET
//h:path /palette/{key}/go
//h:auth session
//h:param key label Page
//h:desc Open a page
func (h *H) PaletteGo(w http.ResponseWriter, r *http.Request, key string) error {
	return h.Palette.Go(w, r, key)
}

//h:key locales.search
//h:method GET
//h:path /locales/search
//h:perm translations.manage Edit translations
//h:desc Find a language
func (h *H) LocalesSearch(w http.ResponseWriter, r *http.Request) error {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	var out []components.Suggestion
	for _, l := range h.Tr.Locales() {
		if q == "" || strings.Contains(strings.ToLower(l.Code+" "+l.NativeName), q) {
			out = append(out, components.Suggestion{Value: l.Code, Label: i18n.Static(l.NativeName)})
		}
	}
	return render(w, r, http.StatusOK, components.Suggestions(out...))
}

// localeLabels names a locale by its code, for the palette's language
// field.
type localeLabels struct{ tr *i18n.Translator }

func (l localeLabels) LabelOf(_ context.Context, code string) (string, bool, error) {
	if loc, ok := l.tr.Locale(code); ok {
		return loc.NativeName, true, nil
	}
	return "", false, nil
}

// SettingsForm edits the mutable settings: the call for papers and the
// theme. Its rules repeat cfgx's and theme's checks (findings F12).
type SettingsForm struct {
	*forms.Form
	Closed          *forms.Field[bool]
	ClosesAt        *forms.Field[time.Time]
	MaxTalks        *forms.Field[int]
	DefaultLevel    *forms.Field[models.TalkLevel]
	DefaultDuration *forms.Field[time.Duration]
	Brand           *forms.Field[string]
	Danger          *forms.Field[string]
	Warning         *forms.Field[string]
	Success         *forms.Field[string]
	Info            *forms.Field[string]
	FontSans        *forms.Field[string]
	FontMono        *forms.Field[string]
	Radius          *forms.Field[string]
}

func NewSettingsForm() *SettingsForm {
	f := &SettingsForm{Form: forms.New()}
	// Labels are cfgx's: settings.<path>, generated from the schema.
	f.Closed = f.Checkbox("cfp_closed").Label(settings.L10nCFPClosed)
	f.ClosesAt = f.Time("cfp_closes_at", "2006-01-02T15:04").Label(settings.L10nCFPClosesAt).Help(L10nClosesAtHelp)
	f.MaxTalks = f.Int("cfp_max_talks").Label(settings.L10nCFPMaxTalks).Required().Is(rule.Between(1, 10))
	f.DefaultLevel = f.Enum("cfp_default_level", models.AllTalkLevelValues()).Label(settings.L10nCFPDefaultLevel).Required()
	f.DefaultDuration = f.Int("cfp_default_duration").Label(settings.L10nCFPDefaultDuration).Required().
		Is(rule.Between(5, 240)).As(minutes)
	color := func(name string, l i18n.Ter) *forms.Field[string] {
		return f.Text(name).Label(l).Required()
	}
	f.Brand = color("theme_brand_color", settings.L10nThemeBrandColor)
	f.Danger = color("theme_danger_color", settings.L10nThemeDangerColor)
	f.Warning = color("theme_warning_color", settings.L10nThemeWarningColor)
	f.Success = color("theme_success_color", settings.L10nThemeSuccessColor)
	f.Info = color("theme_info_color", settings.L10nThemeInfoColor)
	f.FontSans = f.Text("theme_font_sans").Label(settings.L10nThemeFontSans).Required()
	f.FontMono = f.Text("theme_font_mono").Label(settings.L10nThemeFontMono).Required()
	f.Radius = f.Text("theme_radius").Label(settings.L10nThemeRadius).Required()
	return f
}

// field is the form field for a setting's key, for cfgx's problems. The
// theme's checks run once, in cfgx (themeschema's Validate), and come back
// through Problem.Err.
func (f *SettingsForm) field(key string) interface{ Fail(error) } {
	switch key {
	case "theme.brand_color":
		return f.Brand
	case "theme.danger_color":
		return f.Danger
	case "theme.warning_color":
		return f.Warning
	case "theme.success_color":
		return f.Success
	case "theme.info_color":
		return f.Info
	case "theme.font_sans":
		return f.FontSans
	case "theme.font_mono":
		return f.FontMono
	case "theme.radius":
		return f.Radius
	}
	return nil
}

func (f *SettingsForm) Fill(s *settings.Serve) {
	f.Closed.Set(s.CFPClosed())
	if at := s.CFPClosesAt(); !at.IsZero() {
		f.ClosesAt.Set(at.UTC())
	}
	f.MaxTalks.Set(s.CFPMaxTalks())
	f.DefaultLevel.Set(s.CFPDefaultLevel())
	f.DefaultDuration.Set(s.CFPDefaultDuration())
	f.Brand.Set(s.ThemeBrandColor())
	f.Danger.Set(s.ThemeDangerColor())
	f.Warning.Set(s.ThemeWarningColor())
	f.Success.Set(s.ThemeSuccessColor())
	f.Info.Set(s.ThemeInfoColor())
	f.FontSans.Set(s.ThemeFontSans())
	f.FontMono.Set(s.ThemeFontMono())
	f.Radius.Set(s.ThemeRadius())
}

func (f *SettingsForm) apply(u *settings.Update) error {
	u.SetCFPClosed(f.Closed.Value())
	u.SetCFPClosesAt(f.ClosesAt.Value()) // the zero time when it was left empty
	u.SetCFPMaxTalks(f.MaxTalks.Value())
	u.SetCFPDefaultLevel(f.DefaultLevel.Value())
	u.SetCFPDefaultDuration(f.DefaultDuration.Value())
	u.SetThemeBrandColor(f.Brand.Value())
	u.SetThemeDangerColor(f.Danger.Value())
	u.SetThemeWarningColor(f.Warning.Value())
	u.SetThemeSuccessColor(f.Success.Value())
	u.SetThemeInfoColor(f.Info.Value())
	u.SetThemeFontSans(f.FontSans.Value())
	u.SetThemeFontMono(f.FontMono.Value())
	u.SetThemeRadius(f.Radius.Value())
	return nil
}

//h:key settings
//h:method GET
//h:path /settings
//h:perm settings.manage Change settings
//h:search
//h:desc Settings
func (h *H) SettingsEdit(w http.ResponseWriter, r *http.Request) error {
	f := NewSettingsForm()
	f.Fill(h.Settings)
	return h.page(w, r, http.StatusOK, adminroutes.L10nSettingsEdit, settingsPage(f))
}

//h:key settings.save
//h:method POST
//h:path /settings
//h:perm settings.manage Change settings
//h:desc Save the settings
func (h *H) SettingsSave(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	f := NewSettingsForm()
	if !f.Submit(ctx, r) {
		return h.page(w, r, http.StatusUnprocessableEntity, adminroutes.L10nSettingsEdit, settingsPage(f))
	}
	who := "unknown"
	if s, ok := auth.From(ctx); ok {
		who = string(s.User)
	}
	if err := h.Settings.Update(ctx, f.apply, cfgx.By(who)); err != nil {
		// Each refused setting fails its field with the validator's own error.
		var probs cfgx.Errors
		if !errors.As(err, &probs) {
			return err
		}
		for _, p := range probs {
			if fl := f.field(p.Key); fl != nil && p.Err != nil {
				fl.Fail(p.Err)
			} else {
				f.Fail(ErrSettingsRefused.With(p.Key))
			}
		}
		return h.page(w, r, http.StatusUnprocessableEntity, adminroutes.L10nSettingsEdit, settingsPage(f))
	}
	// The closing job follows the date (a new one moves it, an empty one
	// withdraws it) and the reminders queued for the old date are dropped.
	if err := h.Store.ScheduleCFP(ctx, h.Settings.CFPClosesAt()); err != nil {
		return err
	}
	h.WakeJobs()
	return components.Reply(w, r).Toast(L10nSettingsSaved).Go(adminroutes.SettingsEdit())
}

var ErrSettingsRefused = errors.Key1[string]("errors.confab.settings_refused", "the setting %s was refused", errors.Invalid)

// Translations: a ui table over i18n's catalogue, not over SQL. Its
// columns are built by hand, as models would generate them.
var (
	trKey = column.Column[i18n.Entry]{Name: "key", Label: dataKey(L10nKey), Kind: column.Text,
		Get: func(e i18n.Entry) column.Value { return column.Value{Text: e.Key} }}
	trSource = column.Column[i18n.Entry]{Name: "source", Label: dataKey(L10nSourceText), Kind: column.Text,
		Get: func(e i18n.Entry) column.Value { return column.Value{Text: e.Source} }}
	trText = column.Column[i18n.Entry]{Name: "text", Label: dataKey(L10nTranslation), Kind: column.Text,
		Get: func(e i18n.Entry) column.Value { return column.Value{Text: e.Text} }}
	trEdited = column.Column[i18n.Entry]{Name: "override", Label: dataKey(L10nEdited), Kind: column.Bool,
		Get: func(e i18n.Entry) column.Value { return column.Value{Bool: e.Override} }}
)

// dataKey is a TKer from a key handle, as column.Column wants.
func dataKey(k i18n.TKer) i18n.TKer { return k }

var TranslationsTable = tables.New("translations", trKey,
	tables.Col(trKey).Searchable(),
	tables.Col(trSource).Searchable(),
	tables.Col(trText).Searchable(),
	tables.Col(trEdited),
).
	Label(adminroutes.L10nTranslations).
	RowLabel(trKey).
	Sizes(25, 50, 100).
	Actions(translationActions)

var TranslationsView = components.TableOf(TranslationsTable)

var (
	EditTranslation  = actions.New(L10nEdit).Icon(icons.Pencil()).Dialog()
	ResetTranslation = actions.New(L10nTransReset).Confirm(L10nResetQ)
)

// translationActions needs the locale the page shows: it comes through
// the context, set by the handler.
var pageLocale = ui.NewProvider[ids.Locale]("en")

func translationActions(ctx context.Context, e i18n.Entry) []actions.Item {
	loc := pageLocale.Value(ctx)
	return actions.Resolve(ctx,
		EditTranslation.To(adminroutes.TranslationsEdit(loc, e.Key)),
		ResetTranslation.To(adminroutes.TranslationsReset(loc, e.Key)).If(e.Override),
	)
}

// search runs a table's state against i18n's catalogue: the listing
// query's search and paging, with the total from a second, unpaged read.
func (h *H) searchTranslations(loc ids.Locale, q listing.Query) ([]i18n.Entry, int64, error) {
	all, err := h.Tr.Search(string(loc), i18n.Query{Contains: q.Search})
	if err != nil {
		return nil, 0, err
	}
	total := int64(len(all))
	lo := min(int(q.Offset), len(all))
	hi := len(all)
	if q.Limit > 0 {
		hi = min(lo+int(q.Limit), len(all))
	}
	return all[lo:hi], total, nil
}

//h:key translations
//h:method GET
//h:path /translations/{locale}
//h:perm translations.manage Edit translations
//h:view
//h:search
//h:param locale from locales.search label Language
//h:desc Translations
func (h *H) Translations(w http.ResponseWriter, r *http.Request, locale ids.Locale) error {
	l, ok := h.Tr.Locale(string(locale))
	if !ok {
		// Locale reports a bool; Search returns i18n's public error, which
		// people can read (a 404), unlike the bare variable (findings F35).
		_, err := h.Tr.Search(string(locale), i18n.Query{})
		return err
	}
	ctx := pageLocale.With(r.Context(), locale)
	r = r.WithContext(ctx)
	st := TranslationsTable.Bind(r)
	v := st.Rejected()
	if st.Valid() {
		rows, total, err := h.searchTranslations(locale, st.ListingQuery())
		if err != nil {
			return err
		}
		v = st.Page(rows, total)
	}
	status := st.Answer(w, r)
	if tables.Targeted(r, TranslationsTable) {
		return render(w, r, status, TranslationsView.Page(v))
	}
	orphans, err := h.Tr.Orphans()
	if err != nil {
		return err
	}
	return h.page(w, r, status, adminroutes.L10nTranslations, translationsPage(h.Tr.Locales(), l, TranslationsView.Page(v), len(orphans), locale))
}

//h:key translations.prune
//h:method POST
//h:path /translations/{locale}/prune
//h:perm translations.manage Edit translations
//h:param locale label Language
//h:desc Remove the translations of keys the code no longer has
func (h *H) TranslationsPrune(w http.ResponseWriter, r *http.Request, locale ids.Locale) error {
	// Prune drops every translation of a key gone from the code, in every
	// language: as dangerous as deleting an event, so it asks for a fresh proof.
	if stale, err := h.requireFresh(w, r, adminroutes.Translations(locale).URL()); stale || err != nil {
		return err
	}
	removed, err := h.Tr.Prune()
	if err != nil {
		return err
	}
	h.Flash.Add(r.Context(), middleware.LevelSuccess, L10nPruned, len(removed))
	return middleware.Redirect(w, r, adminroutes.Translations(locale))
}

// TranslationForm edits one key in one locale.
type TranslationForm struct {
	*forms.Form
	Body *forms.Field[string] // not Text: the embedded Form has a method Text (findings)
}

func NewTranslationForm(e i18n.Entry) *TranslationForm {
	f := &TranslationForm{Form: forms.New()}
	f.Body = f.Text("text").Raw().Hint(forms.KindMultiline).Label(L10nTranslation).Help(i18n.Static(e.Source)).Required()
	return f
}

func (h *H) entry(locale ids.Locale, key string) (i18n.Entry, error) {
	es, err := h.Tr.Search(string(locale), i18n.Query{Prefix: key})
	if err != nil {
		return i18n.Entry{}, err
	}
	for _, e := range es {
		if e.Key == key {
			return e, nil
		}
	}
	return i18n.Entry{}, ErrNoSuchKey.With(key)
}

// ErrNoSuchKey is i18n's own unknown-key error, declared again with the same
// key and kind (i18n §8.5), because Search can't say a key is missing.
var ErrNoSuchKey = errors.Key1[string]("errors.i18n.unknown_key", "there's no text with the key %s", errors.NotFound)

//h:key translations.edit
//h:method GET
//h:path /translations/{locale}/keys/{key...}
//h:perm translations.manage Edit translations
//h:param locale label Language
//h:param key label Key
//h:desc Edit a translation
func (h *H) TranslationsEdit(w http.ResponseWriter, r *http.Request, locale ids.Locale, key string) error {
	e, err := h.entry(locale, key)
	if err != nil {
		return err
	}
	f := NewTranslationForm(e)
	f.Body.Set(e.Text)
	return h.dialogOrPage(w, r, http.StatusOK, i18n.Static(key), translationBody(locale, e, f))
}

//h:key translations.save
//h:method POST
//h:path /translations/{locale}/keys/{key...}
//h:perm translations.manage Edit translations
//h:param locale label Language
//h:param key label Key
//h:desc Save a translation
func (h *H) TranslationsSave(w http.ResponseWriter, r *http.Request, locale ids.Locale, key string) error {
	ctx := r.Context()
	e, err := h.entry(locale, key)
	if err != nil {
		return err
	}
	f := NewTranslationForm(e)
	if !f.Submit(ctx, r) {
		return h.dialogOrPage(w, r, http.StatusUnprocessableEntity, i18n.Static(key), translationBody(locale, e, f))
	}
	if err := h.Tr.Set(string(locale), key, f.Body.Value()); err != nil {
		f.Body.Fail(err)
		return h.dialogOrPage(w, r, http.StatusUnprocessableEntity, i18n.Static(key), translationBody(locale, e, f))
	}
	return components.Reply(w, r).Toast(L10nTransSaved).Refresh(TranslationsTable.ID()).Else(adminroutes.Translations(locale))
}

//h:key translations.reset
//h:method DELETE
//h:path /translations/{locale}/keys/{key...}
//h:perm translations.manage Edit translations
//h:param locale label Language
//h:param key label Key
//h:desc Drop a translation
func (h *H) TranslationsReset(w http.ResponseWriter, r *http.Request, locale ids.Locale, key string) error {
	if _, err := h.Tr.Reset(string(locale), key); err != nil {
		return err
	}
	return components.Reply(w, r).Toast(L10nTransSaved).Refresh(TranslationsTable.ID()).Else(adminroutes.Translations(locale))
}

// LocaleForm picks the language of the pages.
type LocaleForm struct {
	*forms.Form
	Code *forms.Field[string]
}

//h:key locale
//h:method POST
//h:path /locale
//h:auth public
//h:desc Change the language
func (h *H) Locale(w http.ResponseWriter, r *http.Request) error {
	if err := h.Tr.SetCookie(w, r.FormValue("code")); err != nil {
		return err
	}
	back, ok := localReferer(r)
	if !ok {
		back = adminroutes.Dashboard().URL()
	}
	http.Redirect(w, r, back, http.StatusSeeOther)
	return nil
}

// localReferer returns the path and query of the request's Referer when it
// names a page of this site, and false otherwise. Only a relative reference
// or one whose host is the request's own is accepted, so a Referer from
// another site can't turn /locale into an open redirect.
func localReferer(r *http.Request) (string, bool) {
	ref := r.Header.Get("Referer")
	if ref == "" {
		return "", false
	}
	u, err := url.Parse(ref)
	if err != nil || u.Opaque != "" || u.User != nil {
		return "", false
	}
	if u.Scheme != "" || u.Host != "" {
		if u.Scheme != "http" && u.Scheme != "https" || !strings.EqualFold(u.Host, r.Host) {
			return "", false
		}
	}
	p := u.EscapedPath()
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.Contains(u.Path, `\`) {
		return "", false
	}
	if u.RawQuery != "" {
		p += "?" + u.RawQuery
	}
	return p, true
}
