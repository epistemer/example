package admin

import (
	"context"
	"time"

	"github.com/a-h/templ"
	"github.com/epistemer/auth/apikey"
	"github.com/epistemer/errors"
	"github.com/epistemer/models/option"
	"github.com/epistemer/ui/catalog"
	"github.com/shopspring/decimal"

	"github.com/epistemer/example/internal/confab"
	"github.com/epistemer/example/internal/models"
)

// Stories are Confab's own components in the ui catalogue (neozp roadmap I2):
// what the pages build from ui that ui doesn't ship. `catalogtest.Check` keeps
// their goldens, ids, names and selectors in the tests, and every rule of
// confab.css must be selected by one of them.
//
// in gives a variant the context of a locale (the app's translator in it), for
// the components that read it (ui A14, F46): nil keeps the bare context.
func Stories(in func(ctx context.Context, locale string) context.Context) []catalog.Story {
	badge := func(values ...string) []catalog.Variant {
		out := make([]catalog.Variant, len(values))
		for i, v := range values {
			out[i] = catalog.Variant{Name: v, Render: func(context.Context) templ.Component {
				return enumBadge(option.Static(v, v))
			}}
		}
		return out
	}
	return []catalog.Story{
		{Name: "confab/status-badge", Variants: badge("draft", "published", "archived", "submitted", "accepted", "rejected", "scheduled")},
		{Name: "confab/error-body", Variants: []catalog.Variant{
			{Name: "not-found", Render: func(context.Context) templ.Component { return errorBody(404, confab.ErrNotFound) }},
			{Name: "conflict", Render: func(context.Context) templ.Component { return errorBody(409, confab.ErrHasTalks.With(3)) }},
			{Name: "plain", Render: func(context.Context) templ.Component { return errorBody(500, errors.New("boom")) }},
		}},
		{Name: "confab/error-toast", Variants: []catalog.Variant{
			{Name: "not-found", Render: func(context.Context) templ.Component { return errorToast(confab.ErrNotFound) }},
		}},
		{Name: "confab/form-errors", Variants: []catalog.Variant{
			{Name: "none", Render: func(context.Context) templ.Component { return formErrors(NewCodeForm().Form) }},
			{Name: "refused", Render: func(context.Context) templ.Component {
				f := NewSignInForm()
				f.Fail(confab.ErrNotFound)
				return formErrors(f.Form)
			}},
		}},
		{Name: "confab/locale-picker", Variants: []catalog.Variant{
			{Name: "default", Render: func(context.Context) templ.Component { return localePicker() }, Context: in, Locales: localesOf(in)},
		}},
		{Name: "confab/public-event", Variants: []catalog.Variant{
			{Name: "in-person", Render: func(context.Context) templ.Component {
				name, city := "Cairo Conference Centre", "Cairo"
				e := models.Event{Name: "GopherCon Delta", Summary: "Three days of Go by the Nile.", StartsOn: day(4, 12), EndsOn: day(4, 14), Currency: "EGP", VenueName: &name, VenueCity: &city}
				tiers := []confab.Tier{{Name: "Early bird", Price: decimal.RequireFromString("1500.00"), Quantity: 150}}
				at := day(4, 12)
				talks := []models.PublicScheduleRow{{Title: "Idempotent payments with Go", Speaker: "Layla Hassan", StartsAt: &at, DurationMinutes: 40, Level: models.TalkLevelIntermediate, Format: models.TalkFormatTalk}}
				return publicEventBody(e, tiers, talks)
			}},
			{Name: "online-no-schedule", Render: func(context.Context) templ.Component {
				e := models.Event{Name: "Web Days Online", StartsOn: day(9, 3), EndsOn: day(9, 3), Currency: "EUR", Online: true}
				return publicEventBody(e, nil, nil)
			}},
		}},
		{Name: "confab/api-keys", Variants: []catalog.Variant{
			{Name: "empty", Render: func(context.Context) templ.Component {
				return keysPageBody(NewKeyForm(keyScopes()), "", nil)
			}},
			{Name: "just-created", Render: func(context.Context) templ.Component {
				return keysPageBody(NewKeyForm(keyScopes()), "cfk_abcdefgh_exampleexampleexampleexampleexampleexa", nil)
			}},
			{Name: "listed", Render: func(context.Context) templ.Component {
				at := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
				return keysPageBody(NewKeyForm(keyScopes()), "", []apikey.Key{
					{ID: "abcdefgh", Owner: "u-ada", Name: "Partner reader", Scopes: []string{"api.talks.read"}, Created: at, LastUsed: at.Add(time.Hour)},
					{ID: "ijklmnop", Owner: "u-ada", Name: "Old key", Scopes: []string{"api.talks.read"}, Created: at, Revoked: at.Add(24 * time.Hour)},
				})
			}},
		}},
		{Name: "confab/speaker-overview", Variants: []catalog.Variant{
			{Name: "full", Render: func(context.Context) templ.Component {
				web := "https://example.org"
				return speakerProfilePage(models.Speaker{ID: 1, Name: "Layla Hassan", Email: "layla@example.org", Country: "EG", Website: &web, Bio: "Builds payment systems in Go."}, "overview", nil)
			}},
			{Name: "no-website", Render: func(context.Context) templ.Component {
				return speakerProfilePage(models.Speaker{ID: 2, Name: "Tomás Ruiz", Email: "tomas@example.org", Country: "ES", Bio: "Database person."}, "overview", nil)
			}},
		}},
	}
}

func day(m time.Month, d int) time.Time { return time.Date(2027, m, d, 0, 0, 0, 0, time.UTC) }

// localesOf is where the locale picker is shown: in English and in Arabic
// once there is a context to give each its language.
func localesOf(in func(context.Context, string) context.Context) []string {
	if in == nil {
		return nil
	}
	return []string{"en", "ar"}
}
