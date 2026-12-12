# Findings: building Confab on neozp

What it was like to build this app as a framework user. Each entry says
what I tried, what happened, and what would have helped. Kinds:

- **bug**: a package does something its contract says it doesn't.
- **contradiction**: two packages, or a package and its docs, disagree.
- **friction**: works as documented, but costs the app time or clarity.
- **gap**: the app needed something no package offers.
- **doc**: the docs or skills misled or left out something needed.

Severity: **high** (blocks or forces a workaround that loses a promise of
the framework), **medium** (a workaround in the app), **low** (a papercut).

Versions: cfgx v0.2.0, i18n v0.3.1, genx v0.2.0, models v0.4.0, errors
v0.1.0, auth v0.3.0, handlers v0.3.0, ui v0.4.0, Go 1.27.4, sqlc v1.29.0.

## Iteration 1 (2026-11-23)

### F1 — cfgx init names the app after the module path (friction, low)

`cfgx init github.com/epistemer/example` made an app called `example`:
binary, cobra `Use`, env prefix `EXAMPLE_`, `example.example.yaml`,
`.gitignore`. There is no flag for the app's name, so naming it `confab`
meant editing the schema's `dsl.App`, `main.go` and `.gitignore`, then
deleting the generated `example.*` artifacts by hand.

*Would help:* `cfgx init -name confab <module>`.

### F2 — a table prefix leaks into every sqlc name; models strips it only from labels (friction, medium; models + sqlc)

With tables named `cf_event`, `cf_talk_view` and `table_prefix: cf_`,
models' labels read `L10nEvent_Name`, but sqlc's types are `CfEvent`,
`CfTalkView`, so the generated listing is `ListCfTalkView` and the column
set `CfTalkViewColumns`. sqlc's only way out is a `rename` per relation,
which models' views refuse to follow (skill, "Limits"). An app on zp's
`zp_` convention therefore reads `models.ZpTalkView` everywhere while its
labels and keys don't carry the prefix: two names for one thing.

*Workaround:* this app drops the prefix (`staff` instead of `user`, which
PostgreSQL reserves).

*Would help:* models documenting the trade-off where `table_prefix` is
introduced, or following sqlc's `rename` for views.

### F3 — a cfgx enum over an sqlc enum gets a second set of labels (friction, low; cfgx + models)

`dsl.Enum("default_level", …, models.TalkLevelBeginner, …)` works and its
getter returns `models.TalkLevel` (nice). But `App.Labels()` writes
`settings.cfp.default_level.beginner` etc., while models already wrote
`enum.talk_level.beginner`. A translator translates "beginner" twice, and a
settings page that shows cfgx's labels disagrees with every other page once
one of them is translated.

*Would help:* cfgx skipping value labels for an enum whose Go type already
has `Label()` (an `option.SelectOption`), or the settings page using the
type's own labels. Here the settings form uses `models.AllTalkLevelValues()`
and so models' labels; cfgx's value labels are dead keys.

### F4 — `handlers gen` refuses the handler package while it imports its own output (friction, high; handlers)

A handler package uses its generated builders everywhere (redirects, links,
actions, table links). On the first run, and every time a route is added
and used in the same edit, `handlers gen` stops with
`the package doesn't type-check: could not import …/adminroutes`. The skill
mentions it in passing ("internal/admin cannot import adminroutes before
adminroutes exists"), but the consequence is that **no real handler
package can be generated from scratch**: every page links to another page.

*Workaround:* `scripts/stub`, a program that replaces every
function body with `panic(0)`, drops package-level values that use the
routes package (transitively) and unused imports; generate on the stubbed
copy, then restore. It took four attempts to get right.

*Would help:* `handlers gen` ignoring type errors that come from the
`-out` package (go/types keeps checking after an error; the parameter types
it needs come from other packages), or reading signatures from the AST
alone when the package doesn't type-check, and reporting the type errors
as warnings.

### F5 — forms' nullable values are pointers; models' views require pgx's pgtype (contradiction, medium; ui/forms + models)

`Field.Ptr()` / `SetPtr()` read and write `*T` for nullable columns, as
the skill says. models' views require `sql_package: pgx/v5`, where sqlc
generates `pgtype.Text`, `pgtype.Date`, `pgtype.Numeric`, … and the obvious
fix, `emit_pointers_for_null_types`, breaks models' column sets (skill:
"Breaks with emit_pointers_for_null_types"). So every nullable column is
converted by hand, both ways: `internal/pg` is 110 lines of that, and every
`Fill`/`Input` calls it.

*Would help:* models generating `Ptr`/`FromPtr` helpers per pgtype it
meets, or supporting `emit_pointers_for_null_types` in column sets; or forms
accepting `interface{ Value() (driver.Value, error) }`-style nullables.

### F6 — ui needs htmx but nothing serves it, and its order matters (gap, medium; ui)

Tables, actions, the remote select and lists need htmx; ui's `theme`
serves its CSS and script but not htmx, and the only copy is embedded in
`ui/catalog`'s private assets. The app vendors it
(`internal/admin/assets/htmx.min.js`) and writes the `htmx-config` meta
itself. Then the order bites: ui's script is a module (deferred), and
`<ui-combobox>` checks `globalThis.htmx` once, when it connects; with htmx
loaded `defer` after `th.Head()` the combobox silently stays a text input
of ids. htmx has to come first in `Document.Head(...)`.

*Would help:* `theme` serving a pinned htmx with the config (an option,
`th.Head(theme.WithHTMX())`), or the combobox upgrading when htmx appears.

### F7 — nav items ignore the actions gate (friction, low; ui)

`layout.NavItem(link)` shows a link whatever the request's gate says, while
`actions.Resolve` drops what the guard refuses. Every app will wrap NavItem
in `if actions.Allowed(ctx, link)` (here `navItem` in layout.templ).

*Would help:* NavItem consulting `actions.Gate` the way actions do, or a
`layout.NavItemIf`.

### F8 — `option.SelectOption` wants a key for data labels (friction, low; models + ui/forms)

The talk form's event select lists rows. `Field.Options` takes
`option.SelectOption`, whose `Label()` returns `i18n.TKer`, a key; an event's
name is data, and `i18n.Static` returns only a `Ter`. The app declares
`dataLabel` with an empty `K()` to fit.

*Would help:* `Label() i18n.Ter` in `SelectOption` (K is never needed for
display), or an `option.Static(value, text)` in models.

### F9 — `rule.PostCode(country)` panics for a country outside its table (bug-ish, medium; ui/forms)

A post code's pattern depends on the country the person picked, so the
rule must be built at check time from a field's value; for a country the
table doesn't have, `PostCode` panics. The app recovers from that panic
(`postCode` in events.go). There's no way to ask whether a country is
known.

*Would help:* `rule.PostCodeFor(func() string)` or a non-panicking lookup
(`rule.HasPostCode(country)`), and the rule passing unknown countries.

### F10 — a form struct can't name a field after a Form method (friction, low; ui/forms)

`type TranslationForm struct { *forms.Form; Text *forms.Field[string] }`
doesn't compile once `f.Text("text")` is called: the field `Text` hides the
embedded method `Text`. Natural field names are taken: Text, Date, Time,
File, Files, Int, Float, Bool, Label, Group, List, Check, Fail, Valid,
Err, Errors, When, Control.

*Would help:* documenting it in the skill; it's the cost of embedding.

### F11 — a table with a remote filter can't be a package-level declaration (friction, medium; ui/tables)

Tables are declared once at package level, like forms' rules, and seal at
first use. `Column.Remote(search, labeler)` takes the `listing.Labeler` at
declaration, and a labeler reads the database, which exists only at run
time. So the talks table is built lazily on the handler (`sync.Once`), and
a declaration mistake there (a `Sort` on a column not in the table) only
panics at the first request. The panic inside `Once` then left the table
nil, and every later request panicked too.

*Workaround:* `H.Check()` builds and checks every table at start.

*Would help:* the labeler reaching the table per request (on `Bind`, or
through the context like the actions gate), so the table stays a
declaration.

### F12 — cfgx flattens a validator's error into English text (contradiction, medium; cfgx + errors)

The settings page saves through `Serve.Update`. cfgx validates with the
same checks as the form (`theme.CheckColor` returns `errors.Key` values),
but reports `cfgx.Errors{Problem{Key, Message: err.Error()}}`: the
translated, public error is gone, and the key is a cfgx path, not a form
field. The page can only show "the settings were refused: …" in English.
The form therefore repeats every check (`checked(theme.CheckColor)`) to get
messages people can read, and maps settings to fields by hand (12 lines of
`Fill`, 12 of `apply`).

*Would help:* `Problem.Err error` keeping the original error, and a
generated mapping from settings to a forms.Form (a settings form is
schema-shaped, like a table is view-shaped).

### F13 — route search returns routes, not links (friction, low; handlers)

`Table.Search` returns `Hit{Route, Text}`. To link a hit the app parses
`Route.Pattern` ("GET /events") and prepends `Prefix`; a route with
parameters can't be linked at all, which is why only parameterless routes
are marked `//h:search` here.

*Would help:* `Hit.Link` (a `handlers.Link`) when the route has no
parameters.

### F14 — the cfgx skeleton bridges slog for cfgx only (friction, low; cfgx init + auth + handlers)

`cfgx init` writes a logrus app with an slog bridge that it passes to
`cfgx.WithLogger`. auth, handlers and i18n log through `slog.Default()`,
which still writes Go's default text format to stderr, so the app's logs
come out in two formats.

*Fix in the app:* `slog.SetDefault(logging.Slog(log))` in main. *Would
help:* the skeleton doing that.

### F15 — an enum array column needs pgx type registration nobody does (gap, medium; models + sqlc)

`topics talk_topic[]` generates `[]models.TalkTopic`, and the first insert
fails: `unable to encode []models.TalkTopic … unknown type (OID 16425)`.
pgx must be told the types on every connection (`LoadTypes` in
`AfterConnect`). models knows every enum and could generate
`models.RegisterTypes(ctx, conn)`.

### F16 — `handlers` has no recovering wrapper: a panic drops the connection (gap, medium; handlers)

The F11 panic reached `net/http`, which logs it and closes the connection;
the browser shows a network error, not a 500 page. This is the open
decision "handlers: recovering wrapper so a render panic becomes a 500
page" on the project board; this app is a second user asking for it.

### F17 — forms may answer 400, but ui's script swaps only 422 (contradiction, medium; ui)

The forms skill: "re-render with the status you choose (400 from
errors.Invalid, or 422)". With `hx-boost` (or any htmx form), ui's script
swaps 4xx only for 422 (actions.js). The talk form re-rendered with
`handlers.Status(err)` — 400 for "the talk must start between …", 409 for
an overlap — and the page silently didn't change. Every admin form here now
answers 422.

*Would help:* the skill saying "422 whenever htmx may be involved", or the
script swapping any 4xx whose response is a page (`HX-Reswap`/a header the
server sets).

### F18 — non-POST actions need htmx, while tables promise to work without script (contradiction, low; ui + handlers)

ui renders a DELETE/PATCH/PUT action as a submit button with
`formmethod=post` (requestAttrs in components/actions.go), so with script
off the browser POSTs to a route handlers registered for DELETE only, and
ServeMux answers 405. handlers has no method override.

*Here:* delete, publish and state changes keep DELETE/PATCH/PUT (to use
every `//h:method`), so they need script.

*Closed* (2026-11-30, neozp D11): epistemer dropped H6. ui's contract
(v0.9.0, A13) now says a DELETE, PATCH or PUT action needs script, and an
action that must work without it takes a POST route. The contradiction is
gone; Confab's choice stands.

### F19 — enum values' English labels are their SQL values (friction, low; models)

Badges and selects read "draft", "published", "workshop": lower-case SQL
values, because an enum value's English text "is itself" and SQL has no
comment per enum value. Until someone edits the English in the
translations page, every enum shows raw.

*Would help:* a convention models reads, such as `COMMENT ON TYPE
talk_state IS 'submitted: Submitted; accepted: Accepted'`.

### F20 — the icon set is small for an admin (gap, low; ui)

There is no pencil, trash, external-link, upload, download or calendar
icon; the actions here carry no icons except the public page's eye.

### F21 — a shared permission's text is its key made readable (friction, low; handlers)

Permissions shared by several routes get the readable key as text:
"Events Manage", "Talks Review", "Api Talks Read". These are the names an
admin sees when granting permissions to a group. There's no directive or
extension to name a permission (`//h:desc` names the route).

*Would help:* `//h:perm events.manage Manage events` (a text after the key)
and the same in `x-permission`.

### F22 — the API and the admin can't share a permission (contradiction, medium; handlers)

"One routes package per permission": declaring `talks.review` in both the
admin's `//h:perm` and the spec's `x-permission` fails generation. So a
reviewer needs `talks.review` *and* `api.talks.review`, granted separately
(seed.go grants both). Both surfaces feed one `routes/v1` domain, so the
permission could be declared once and used by both.

*Would help:* permissions generated once per app (a merged permissions
package), or a route allowed to name a permission another routes package
declares.

### F23 — hidden labels escape a table's scroller and widen the page (bug, medium; ui)

A wide table scrolls inside `.ui-table-scroll`, but the visually hidden
spans in its cells are absolutely positioned and the scroller isn't their
containing block, so they stretch the document: 1747 px of scroll width
in a 1265 px window. In RTL the whole page shifts and the nav goes off
screen. `.ui-table-scroll { position: relative }` fixes it (in
`internal/admin/assets/confab.css`).

### F24 — after a boosted language change, `<html lang dir>` stay the old ones (bug, medium; ui + htmx)

`layout.Document` sets `lang` and `dir` from the locale, and `BodyAttrs`
takes `hx-boost`. With boost on, switching to Arabic swapped the body,
showed Arabic text, and kept `<html dir="ltr" lang="en">`: an Arabic page
laid out left to right until a full reload.

*Would help:* ui's script copying `lang` and `dir` from a boosted
response's `<html>` (htmx swaps the body only), or the docs saying to mark
the language switcher `hx-boost="false"`.

### F25 — `Reply.Go` after a toast panics, after the save committed (friction, medium; ui)

`components.Reply(w, r).Toast(saved).Go(link)` panics by design ("the
redirect drops them; the app's flash carries a message"), but:

- it panics after the handler saved, and with no recovering wrapper (F16)
  the connection dropped; Chrome sent the POST again, and the second save
  failed the version check with "someone changed this event while you
  edited it". The real cause took a while to find.
- there is no flash: "the app's flash" is the app's to write
  (`internal/admin/flash.go`, a cookie with an i18n key).

*Would help:* make it a compile error: `Toast`, `Replace`, `Remove` and
`Refresh` return a type without `Go`; and a flash in ui (the toast survives
the redirect).

### F26 — `KindToggle` is a three-state select, not a switch (doc, low; ui/forms)

The name reads as an on/off switch. It's `Bool`'s Yes/No/unset select.
`Checkbox().Hint(KindToggle)` is accepted and silently turns a two-state
checkbox into a select with an empty "Choose…" choice.

*Would help:* naming it `KindYesNo`, and Hint refusing it on a Checkbox.

### F27 — left-to-right values read backwards in right-to-left pages (bug, low; ui/inputs)

In Arabic the settings page shows `c62828#` for `#c62828`. Colours, emails,
URLs, phone numbers, codes and slugs are left to right whatever the page;
the rules know which fields hold them (`Email`, `URL`, `Phone`, `Matches`)
but inputs get no `dir`.

*Would help:* `dir="ltr"` (or `dir="auto"`) from those rules through
`Control.Attrs`.

### F28 — an enum path parameter takes any string (gap, medium; handlers + models)

`EventsStatus(id ids.EventID, status models.EventStatus)` gives a typed
builder, which is excellent; but reading the path, handlers converts any
string to the named type, so `/events/3/status/bogus` reaches PostgreSQL
and answers 500. The API side validates against the spec's enum; the HTML
side doesn't.

*Would help:* models generating `UnmarshalText` on enum types (refusing
other values), which handlers already prefers.

### F29 — i18n's errors aren't public (gap, medium; i18n + errors)

`/admin/translations/xx` answers 500 "something went wrong":
`i18n.ErrUnknownLocale` has no kind and no message for people (i18n can't
import errors, which imports i18n). The same goes for `ErrFormat`: a
translation whose verbs don't fit is refused with "something went wrong"
on the field, when the person needs to be told to keep `%d`.

*Workaround:* none yet in the app (the page should map them).

*Would help:* i18n's sentinels implementing `i18n.Ter` and a `Kind()`
(errors reads them structurally, no import needed).

### F30 — `AssertLabelled` wants a label on a hidden field (friction, low; ui/forms)

The event's `version` is a hidden input nobody sees; `formstest.AssertLabelled`
fails until it has a label.

### F31 — templ isn't part of genx (friction, low; genx + templ)

`handlers gen` type-checks the admin package, templates included, so
`templ generate` must run first; `genx check` can't see a stale
`_templ.go`. main.go runs `templ generate` then `genx` from `go:generate`.

### F32 — genx can't run one producer (friction, low; genx)

Bootstrapping (F4) meant commenting producers out of `genx.yaml`. A
`genx run <producer>` would have helped, as would a way to declare that a
producer's input may not type-check yet.

## What worked well

Not every note is a problem. These were better than expected:

- **Typed links everywhere.** `adminroutes.EventsStatus(id,
  models.EventStatusPublished)` can't be built with a talk's id or a
  misspelled status; actions, nav items, table links and redirects all take
  the same value, and a route the user can't reach makes its action vanish
  without a second permission check.
- **An sqlc enum as a cfgx setting.** `CFPDefaultLevel() models.TalkLevel`
  flows straight into the talk form's `Set`.
- **`Parsed[ids.Slug]`** reports the type's own error (`errors.confab.bad_slug`),
  so a domain type validates itself in forms and in route parameters.
- **`As`** turned an `Int` into a `time.Duration` and a `Texts` into
  `[]models.TalkTopic`, with rules on the first stage and the typed value
  on the second.
- **One translations page for everything.** Route labels, table and enum
  labels, settings labels, form texts and errors all land in one catalogue;
  the page is a ui table over `i18n.Search` with hand-made columns.
- **The API's errors.** Domain errors declared once come out of the API as
  `{"code": "errors.confab.not_scheduled", "message": …}` with a 409, and
  the spec's validation answers 400 before the handler runs.
- **Conditions run on both sides.** The workshop's seats appear in the
  browser and are cleared on the server from one `When`.

## Summary

| # | Package | Kind | Severity |
|---|---|---|---|
| F1 | cfgx | friction | low |
| F2 | models + sqlc | friction | medium |
| F3 | cfgx + models | friction | low |
| F4 | handlers | friction | **high** |
| F5 | ui/forms + models | contradiction | medium |
| F6 | ui | gap | medium |
| F7 | ui | friction | low |
| F8 | models + ui/forms | friction | low |
| F9 | ui/forms | bug | medium |
| F10 | ui/forms | friction | low |
| F11 | ui/tables | friction | medium |
| F12 | cfgx + errors | contradiction | medium |
| F13 | handlers | friction | low |
| F14 | cfgx init | friction | low |
| F15 | models | gap | medium |
| F16 | handlers | gap | medium |
| F17 | ui | contradiction | medium |
| F18 | ui + handlers | contradiction | low |
| F19 | models | friction | low |
| F20 | ui | gap | low |
| F21 | handlers | friction | low |
| F22 | handlers | contradiction | medium |
| F23 | ui | bug | medium |
| F24 | ui | bug | medium |
| F25 | ui | friction | medium |
| F26 | ui/forms | doc | low |
| F27 | ui/inputs | bug | low |
| F28 | handlers + models | gap | medium |
| F29 | i18n + errors | gap | medium |
| F30 | ui/forms | friction | low |
| F31 | genx + templ | friction | low |
| F32 | genx | friction | low |

## Closing iteration 1 (2026-11-25)

Confab moved to handlers v0.4.0, ui v0.5.0, models v0.5.1, cfgx v0.3.1,
i18n v0.4.0 and errors v0.2.0, which build epistemer's answers of
2026-11-24 ([neozp decisions](https://github.com/epistemer/neozp/blob/main/docs/decisions.md)),
and deleted the workarounds. A finding is closed when its workaround is
gone (neozp roadmap I1).

| # | Status | How |
|---|---|---|
| F1 | closed | cfgx v0.3.0: `cfgx init -name` (A17) |
| F2 | closed | models documents `table_prefix`'s trade-off |
| F3 | closed | cfgx v0.3.0 takes an enum's labels from its Go type (A16); the dead `settings.cfp.default_level.*` keys are gone |
| F4 | closed, low | handlers v0.4.0's error names the missing builder; the order is handler, `handlers gen`, then the link. `scripts/stub` deleted |
| F5 | closed | models v0.5.0 reads `*T` and overridden types; sqlc's config now uses pointers and overrides, as zp's does. `internal/pg` deleted |
| F6 | closed | ui v0.7.0 serves htmz from `theme.Head` and the combobox waits for it; Confab deleted its vendored htmx and its `htmx-config` meta (ui v0.8.0, 2026-11-29) |
| F7 | closed | `NavItem` asks the actions gate (ui A9); `navItem` only marks the current page |
| F8 | closed | `option.Static`; `dataLabel` deleted |
| F9 | closed | `PostCode` passes unknown countries (ui A9); the recover deleted |
| F10 | closed | documented |
| F11 | closed | documented: build such tables at startup, as `H.Check` does |
| F12 | closed | `Problem.Err` (cfgx A15): the settings page shows themeschema's own error on the field; the repeated checks deleted |
| F13 | closed | handlers v0.5.0 (`Hit.Link`, `Table.Link`, `//h:param <name> from <key>`) and ui v0.6.0's palette (neozp ADR 0002): the top bar is `ui/palette`'s element; `/search`, `searchPage` and `hitLink` deleted; events, speakers and languages have sources |
| F14 | closed | cfgx's skeleton calls `slog.SetDefault` |
| F15 | closed | `models.RegisterTypes`; the hand-written `LoadTypes` deleted |
| F16 | closed | `Register` and `Mount` recover; `Recover` and `ErrPanic` deleted |
| F17 | closed | documented: 422 whenever htmx may be involved |
| F18 | closed | neozp D11 (2026-11-30): no `_method`; ui v0.9.0's contract says a non-POST action needs script. Confab keeps DELETE and PATCH, so those actions need script |
| F19 | closed | enum values read as words ("Submitted"), neozp D7 |
| F20 | closed | Lucide generated; edit, delete, calendar and external-link actions carry icons |
| F21 | closed | permissions carry their text (`//h:perm events.manage Manage events`) |
| F22 | closed | the API takes `talks.review from adminroutes`; the seed grants one permission, and `TestReviewPermissionShared` holds it |
| F23 | closed | ui v0.5.0; the CSS rule deleted from `confab.css` |
| F24 | closed | checked: a boosted switch to Arabic sets `dir="rtl" lang="ar"` |
| F25 | closed | `Reply(...).Toast(m).Go(l)` carries the toast through handlers' flash; `flash.go` deleted (see F34) |
| F26 | closed | `<ui-tristate>` renders `KindToggle` (ui A9) |
| F27 | closed | text inputs carry `dir="auto"` |
| F28 | closed | enums refuse unknown text: `/events/1/status/bogus` answers 400 |
| F29 | closed | i18n v0.4.0 and errors v0.2.0: `/translations/xx` answers 404 "there's no locale with the code xx" (see F35) |
| F30 | closed | the hidden version field has no label |
| F31 | closed | documented in genx |
| F32 | dropped, then met again | see F33 |
| F36 | closed | epistemer decided the default (2026-11-29): `palette.Page`'s shell takes the request (ui A12, v0.8.0); `pageRequest` deleted |

### F33 — a change to sqlc's options breaks the pipeline in two places (friction, medium; genx + models + handlers + cfgx) — closed 2026-12-05 (genx v0.3.0: `after:`; half 2 is documented behaviour)

Switching sqlc to `emit_pointers_for_null_types` and overrides changed
every nullable type. `go tool genx` then failed twice before any of models'
generators ran:

1. cfgx's producer compiles the settings schema, which imports the models
   package, and models' `zz_models_views.go` was still written for pgtype.
2. With that file deleted, `handlers gen` type-checks the admin package,
   which uses the column sets models hadn't written yet.

genx runs every producer before any trivial generator, so a producer
can't depend on a generator's output. Taking handlers out of `genx.yaml`
to break the loop (F32's workaround) made genx delete handlers' outputs
and drop them from `genx.lock`. Once restored, genx refused to overwrite
them ("exists and isn't in genx.lock"), until the lock was mended by hand.

*Would help:* genx ordering producers after the generators whose outputs
their inputs import, or a way to declare that dependency; and
`genx run <producer>…` (G1, dropped on 2026-11-24) after all.

### F34 — a toast carried across a redirect is always "info" (friction, low; ui) — closed 2026-12-05 (ui v0.10.0: Reply.Success, Warning, Error; Confab uses Success)

`Reply.Toast(msg)` takes no tone, and Reply flashes it at level `info`.
"The event was saved" used to be a success alert; now it's an
"Information:" toast.

*Would help:* a tone on `Toast` (or `Reply.Success(msg)`), passed to the
flash's level.

### F35 — an app that finds a locale missing has no public error to return (friction, low; i18n) — closed 2026-12-05 (i18n v0.5.0: ErrUnknownLocale is public; Confab returns it)

`Translator.Locale(code)` answers with a bool. The documented
`ErrUnknownLocale` is the bare variable, which isn't public (i18n §8.5),
so returning it still shows a 500. Confab now asks `Search`, which returns
the public error. For an unknown key it declares i18n's key again with
`errors.Key1` (`ErrNoSuchKey`), as §8.5 allows.

*Would help:* `Translator.Locale` returning the public error, or i18n
exporting constructors for its public errors.

### F36 — `palette.Page` gives the shell no request (friction, low; ui) — closed 2026-11-29, ui A12 (v0.8.0)

`palette.Page(func(title i18n.Ter, body templ.Component) templ.Component)`
wraps the palette's answers without htmx in the app's shell. Confab's shell
reads the request, for the current nav item (`r.URL.Path`) and the colour
scheme (`layout.ColorSchemeOf(r)`), as `h.page` passes it. Confab puts the
request in the context in its middleware (`pageRequest`) to read it back
inside `Page`.

*Would help:* `Page` taking the request:
`func(r *http.Request, title i18n.Ter, body templ.Component) templ.Component`.
This is a change to ui A10's locked signature, so epistemer decides it.

### F37 — linking a new route in the edit that declares it (friction, low; handlers) — closed 2026-12-05 for a builder that doesn't exist yet (handlers v0.6.0); a changed signature still stops `gen` (F86)

The palette's three routes were declared and linked (`adminroutes.PaletteSearch()`
in `NewPalette`) in one edit. `handlers gen` refuses, as A6 says, and the
previous `zz_adminroutes_routes.go` no longer compiled against v0.5.0
(`Route.Entity` is gone). So the links were taken out, the routes
generated, and the links put back: F4's dance, which A6 names but doesn't
remove.

*Would help:* `gen` generating the routes package when the only type
errors are links to the builders it is about to write (F4's original ask).

## messages in Confab (2026-11-29)

Confab's development `Outbox` (one text file per auth message) is replaced
by messages v0.1.0: `messagesschema.Group(Dir(), SMTP())` in the schema,
the outbox in its own bbolt file (`messages.db`), `wire.NewEmailTransport`,
and `authmessages` as auth's Sender (`messaging.go`). Versions: messages,
messagesschema and authmessages v0.1.0, cfgx v0.3.1.

### F38 — the app can't give messagesschema's keys its own defaults (friction, medium; messagesschema + cfgx) — closed 2026-11-29

`messages.email.transport` and `messages.email.from.address` are
`Required()`, and `messages.dir.path` defaults to `""`. Confab wanted
`dir`, `outbox`, `confab@confab.example` and `Confab` as defaults, but a
fragment's keys are built inside `Group()` and cfgx's DSL has no way to
reach one afterwards. So the four values live in `dev.env`, written by
hand, as auth's required keys already do; `confab.example.yaml` and
`docs/CONFIG.md` show the keys as required and empty, and
`go run . serve` without `dev.env` refuses to start.

*Would help:* options on the fragment (`messagesschema.Defaults{Transport:
..., FromAddress: ..., DirPath: ...}`), or a cfgx way to override a
fragment key's default (`group.Default("email.transport", "dir")`).

### F39 — messages.New needs a translator, so seed builds one (friction, low; messages) — closed 2026-11-29

`seed` sends nothing localized, but auth needs a Sender, the Sender needs
`*messages.Messages`, and `messages.New` takes an `*i18n.Translator`. Seed
now `Uses(I18n)`, builds a translator on the store and loads it, only to
satisfy the constructor.

*Would help:* `messages.New` accepting a nil translator (render in the
keys' English defaults), or taking the translator from the context.

### F40 — no setting names the outbox file (friction, low; messagesschema) — closed 2026-11-29

The guide says to give the outbox its own bbolt file, and the fragment
has no key for it. Confab derives `messages.db` from the directory of
`storage.bolt` in code, so it isn't in `config explain`, the example file
or `CONFIG.md`.

*Would help:* a `messages.outbox` path key in `messagesschema.Group()`,
or a documented convention for where the file goes.

### F41 — `from.name` is Mutable, so every command using the group gets the store (friction, low; messagesschema + cfgx) — closed 2026-11-29

The fragment's `messages.email.from.name` is `Mutable()`, so `Seed`, and
any one-shot command that sends mail, opens cfgx's store and holds
bbolt's lock. Seed's `.WithStore()` became redundant (kept, since seed
uses the store directly); a command that only sends mail would need
`serve` stopped.

*Would help:* `from.name` not Mutable by default, or an option to choose.

### F42 — authmessages ships English only (friction, low; authmessages + i18n) — Decision on the board

The eight kinds render `messages.auth.<kind>.{subject,text}` from the
keys' English defaults. An Arabic reader of Confab got an English sign-in
email until Confab seeded `messages.auth.sign_in_code.subject` and
`.text` in `seedArabic`; the other fourteen keys are still English. The
keys also have no labels file, so the app learns their names by reading
authmessages' source.

*Would help:* authmessages shipping translations for the locales i18n
seeds, or a labels/v1 file listing its keys for genx.

*Status (2026-12-01):* a labels file needs new API (messages' ownership.md reserves shipped keys and exported names; genx has no module-shipped producers), so it is a Ready Decision on the neozp board, "messages: F42, how authmessages publishes its keys", with a default. Shipped translations stay out, as people edit them in the running app. Until then the keys table in messages' interface.md §9 lists all sixteen.

### F43 — Run stops with the server's context, before in-flight requests finish (friction, low; messages) — closed 2026-11-29

Serve runs `m.Run(ctx)` on the context a signal cancels, as the guide
does. On SIGTERM, Run starts stopping while `srv.Shutdown` still lets
in-flight requests finish, so a sign-in code a request sends during
shutdown is queued after the loop has gone, and the secret is lost.
Giving Run its own context, cancelled after `Shutdown` returns, would
avoid it, but the guide doesn't say so.

*Would help:* the guide's serve example ordering the two (shut the server
down, then cancel Run), or `Run` draining what is queued once its context
ends, up to `attempt_timeout`.

Resolution of F38–F43 (2026-11-29): epistemer took the defaults. messages v0.2.0 and messagesschema v0.2.0 (A4) close F38, F39, F40, F41 and F43; Confab moved onto them in the same change and deleted the four mail lines of `dev.env`, the derived `messages.db` path, `seed`'s translator and `serve`'s shared shutdown context. F42 (authmessages ships English only) stays open.

messages v0.3.0 (2026-11-29, messages' ADR 0006): the outbox stores protobuf records instead of JSON, as epistemer's rule for binary serialization asks. Confab moved onto it with no code change. The first start on v0.3.0 upgrades an existing `messages.db` in place and keeps its queued notices. There is no way back to v0.2, so copy the file first if you might need one. This was checked end to end: Confab at v0.2.0 wrote an outbox through `openMessages`, with one notice sent and one left queued. A copy was opened on v0.3.0, and the queued notice was delivered once.

## CI (2026-11-29)

Confab's CI (`.github/workflows/ci.yml`) and its nightly against every
neozp package's default branch (`nightly.yml`), neozp roadmap I2. Versions:
those of `go.mod`, Go 1.27.4. Running its steps the first time found F44.

### F44 — oapi-codegen's output sits outside genx, so nothing saw it go stale (friction, low; genx + handlers) — closed 2026-11-29

The API has two generators over one spec. `handlers openapi`, a genx
producer, writes `apiroutes`. oapi-codegen writes the server's types and
the embedded spec, `internal/api/zz_apigen.go`, from a `go:generate`
directive in `internal/api`. `go generate .` and `make generate` ran only
main.go's directives (templ, then genx), so when 581314c (2026-11-25)
changed an `x-permission` in `api/openapi.yaml`, apiroutes was regenerated
and `zz_apigen.go` wasn't: its embedded spec kept the old value for four
days. `genx check`, `make check` and `TestGenerated` all passed, as F31
says for templ: genx can't see a file it doesn't write. The stale value
was only an extension, which request validation ignores; the permission
enforced comes from apiroutes.

Running the directive then wrote `internal/internal/api/zz_apigen.go`:
oapi-codegen reads `output` relative to where it runs, not to its config
file, and `api/oapi-codegen.yaml` said `../internal/api/zz_apigen.go`.

*Fixed in the same change:* `output: zz_apigen.go`, the file regenerated,
`make generate` runs `go generate ./...`, and CI checks the tree is clean
after it, untracked files included.

*Would help:* the handlers skill's OpenAPI recipe saying that oapi-codegen's
output is outside genx, so `genx check` doesn't cover it; or genx checking a
producer without a `check` command by running it on a scratch copy and
comparing.

### The detail page with tabs and an embedded table (I2) — closed 2026-12-01

A speaker's profile (`/speakers/{id}/profile`, `internal/admin/profile.go`):
`components.Tabs` of two routes, Overview (a `DetailList`) and Talks (an
embedded table of that speaker's talks). The table is the talks table
without its speaker column and row actions, and its handler wraps the
table's `Source` in a filter the person can't remove (`speakerScoped`), so
`tables.Targeted` answers just the results and the tabs stay. The speakers
and talks tables now link names to the profile. `TestSpeakerProfile` opens
it, follows the tab and searches the embedded table.

- **F37 again.** Linking the two new routes from the template in the edit
  that declares them stopped `handlers gen` ("generate the route before
  linking to it"), so the links came out, `make generate` ran, and the links
  went back. The second time it cost a stage; F37's ask stands.
- No new finding in ui's tabs or tables: nothing in the embedded table
  needed an id, a prefix or a workaround. A table's `Sort` column has to be
  one of its sortable columns, and a mistake panics when the package loads,
  which the browser test and the unit tests both saw at once.

### ui catalogue stories for Confab's components (I2) — closed 2026-12-01

`internal/admin/stories.go` has Confab's own components as ui catalogue
stories (status badge, error body, error toast, form errors, a speaker's
overview, the locale picker, the public event body). `TestStories` runs
`catalogtest.Check` with `confab.css`, so each story's golden, ids, names and
selectors are checked in `make test` (and so in CI), and `confab.css`'s two
rules must be selected by a story. Two pages had to give up a part to be
storied: the app bar's language buttons (`localePicker`) and the public
page's `<main>` (`publicEventBody`), because the shell and the document need
a request and a theme a story doesn't have. No new package finding.

- **F46 — a story renders in a bare context (friction, low; ui).** A
  `catalog.Variant`'s `Render` gets `context.Background()`, so a component
  that reads the translator or the request (`i18n.Codes(ctx)`, the actions
  gate) renders its empty case: `confab/locale-picker` is a form with no
  buttons, and no variant shows Arabic. *Would help:* `Variant.Context`
  (or catalogtest's option) giving each variant a context, so an app can
  provide its translator, locale and gate. An API addition: ui's call.

## I3, part A: people (2026-12-01)

Confab's second population, invitations and recovery, on auth v0.4.0,
handlers v0.5.1 and messages v0.3.0. What was built:

- **Speakers sign in.** One auth, one `Directory` over two tables: staff
  (ids `u-…`) and speakers (`s-<number>`, `confab.SpeakerOf`). A speaker's
  policy is the emailed code every time (or a remembered device); staff keep
  theirs. A speaker has an account the moment they have a row, and no
  password until an invitation gives one.
- **The portal** (`internal/portal`, routes under `/portal`, its own routes
  package): a speaker lists their talks and edits their own while a talk is
  still submitted. One permission, `portal.talks`, opens it, and the group
  "Speakers" holds it; the store scopes it (`SpeakerTalk`, `EditOwnTalk`): a
  talk of another speaker is an `ErrNotFound`, to read and to save.
- **Invitations.** `/admin/staff/invite` invites a person into a group,
  and the speakers table has an action that joins a speaker to the portal's
  group and invites them. The mailed link is `/admin/accept?token=…`: its GET
  renders a button and writes nothing, its POST calls `Accept`, and a page
  to choose the password finishes (`NewPassword`).
- **Recovery.** `/admin/recover` takes an address and answers the same for a
  known and an unknown one (and sends no mail for the unknown); the link's
  GET renders a button, its POST calls `Follow`.
- Tests: `e2e/people_test.go` (invitation of a reviewer who can read talks
  and not change settings, a speaker who edits her own talk and meets 404 on
  everyone else's and 403 on the admin, recovery with a refused weak
  password and the old password stopping), and a store test of the scope.

### F47 — auth has no permission on one resource, so the portal's scope is the app's (friction, medium; auth) — closed 2026-12-05 (auth v0.5.0: ScopedPermission, CanOn, WithOwner; the portal asks auth, the store check stays under it)

I3's premise ("resource scope has a real app asking for it") holds: a
speaker may edit talk 3 and not talk 4. auth's permissions are on kinds of
things (`ac.Can(p)`), so `portal.talks` opens the portal and the only thing
between a speaker and everyone's talks is the store's `SpeakerTalk`: a check
the app must remember on every route that takes a talk. It's one function
here; in a bigger app it is the check that gets forgotten. A Decision on
the board: the default keeps ownership in the app's database and gives auth
only the evaluation.

*Would help:* `ac.CanOn(p, auth.Resource{Kind: "talk", ID: "3"})` in
`Require`, asking an app-supplied `Owner` for who owns it.

### F48 — a second routes package repeats the first's plumbing (friction, low; handlers, ui) — closed 2026-12-01 (the recipe is in the handlers skill, handlers#37; the helper alternative would be an API and is not requested)

The portal needed its own error page, middleware (the actions gate, the label
cache, the theme and flash values), render helpers, and a shell. The shell
differs, but the other four are the admin's code again, and the admin had to
export pieces for it (`admin.CurrentTheme`, `Minutes`, `Topics`,
`CSSHref`, in `shared.go`). Nothing here is a bug, and one more surface
would copy it a third time.

*Would help:* a recipe in the handlers skill for an app's second surface
(what to share, what is per surface), or `handlers/middleware` taking the
request's gate and error page as one value. The recipe is within handlers'
terms; the helper would be an API.

### F49 — a mailed link's token is read from the query by hand (friction, low; handlers) — closed 2026-12-01

`//h:param` binds path parameters, and a link's `?token=` is a query value:
the handler reads `r.URL.Query().Get("token")` and the GET page holds it in
a hidden field. vet, the labels and the palette know nothing of it, which is
right for a secret (the palette must not offer it). Kept as it is, with the
rule that the GET writes nothing (neozp D10); not worth a directive.

### F50 — `Invite` answers success when the send failed (friction, low; auth) — closed 2026-12-01 (by design)

`Auth.Invite` returns the token and no error when `Sender.Send` fails: it
records `message.not_sent` and leaves the delivery to an app that "delivers
it another way" (documented). I3's part B looked at what an app could do
about it, and the answer is that nothing here is a defect:
`authmessages.Sender.Send` only *queues* the message in messages' outbox, so
it fails when the outbox can't be written (a full disk), not when a mail
server refuses. A refused delivery happens later, in the delivery loop, and
shows in messages' own state and events; Invite could not have known it, and
a changed `Invite` would answer a question it can't. Confab's flash says "an
invitation was queued" in effect; the delivery's fate belongs on the activity
page (part C's `Recorder`), which is where F50 ends.

### F51 — one sign-in page for two populations (observation; closed)

A speaker signs in at `/admin/sign-in` (the page is public, and the cookie
is the same for the whole host), and the sign-in sends them to the portal.
`/admin` refuses them with its 403 page, in the admin's shell. Both facts
are right and a little odd for a person who is not staff.

## I3, part B: second factors and step-up (2026-12-01)

Confab's account has a security page (`/admin/account/security`) and the
sign-in follows what a user holds: a passkey, an authenticator app (TOTP),
or an identity at a provider, on top of the password and the emailed code.
`internal/admin/security.go` holds the routes (`webauthn.js` the browser
glue), `e2e/security_test.go` four browser tests: a passkey as the only
proof and as the second one (Chrome's virtual authenticator), an
authenticator app with a computed RFC 6238 code, a provider (a local OpenID
Connect provider in `e2e/idp_test.go`) linked, signed in with and refused
for a stranger, and a step-up before deleting an event once the proof is
older than `security.step_up_window`.

What each package gave, and what the app wrote:

- **auth** (v0.4.0, `passkey/v0.3.0`, `oidc/v0.3.0`): the flows worked as the
  skill says; `Flow.Offers` is the app's switch (a passkey first, else an
  app's code, else the emailed one), and an authenticator app takes the
  emailed code's place as the second factor on its own. The provider's
  callback finishes a sign-in or an enrollment on its GET, with `no-store`
  and `no-referrer` set first (neozp D10). A step-up and an enrollment both
  start from a POST, so no GET writes.
- **What the app wrote:** the passkey buttons' script, each route's guard
  for the flow's purpose (`flowOf`), the choice of the next page, and the
  redirect through the step-up.

### F52 — nothing in a route's directives asks for a fresh proof (friction, medium; handlers) — closed 2026-12-05 (handlers v0.6.0: //h:within; Confab caps it with the setting, F84)

`auth.Within(d)` is a `Requirement` for `Require`, but a route's
`//h:` directives name a permission and a level (`//h:auth session`), not a
window. So the delete's handler asks `h.Auth.Check(ctx, auth.Within(...))`
itself, and turns `ErrStale` into a redirect to the step-up: the same three
lines wherever a dangerous action sits, and the one that gets forgotten. A
Decision on the board; the default is `//h:within 5m`, which `authguard`
turns into `Within`, with the app's error page redirecting `ErrStale` to its
step-up, as it already does for `ErrNoSession`.

*Would help:* `//h:within <duration>` (or the window in the permission's
declaration), generated into the route table, `vet`ted, and in
`authguard`'s `Admit` so ui's actions can show a "confirm it's you" state.

### F53 — a boosted `<body>` submits a script-owned form twice (friction, low; ui, htmz) — closed 2026-12-01

The shell sets `hx-boost` on `<body>`, which htmz applies to every form. A
form the page's own script submits (the passkey one, which needs
`navigator.credentials` between two POSTs) was also posted by htmz, so two
enrollment flows started and the second overwrote the first's cookie. The
same boost would send a provider's redirect through `fetch`, which the
provider's host refuses. The fix is `hx-boost="false"` on such a form
(three here), which ui's skill now says: a form a script owns, or whose
answer leaves the site, opts out of the boost. No API change.

### F54 — an app writes the WebAuthn glue and the QR code itself (friction, medium; auth/passkey, ui) — closed 2026-12-05 (auth/passkey v0.4.0 embeds the script, ui v0.10.0 has components.QR; Confab deleted webauthn.js)

`webauthn.js` is 70 lines every app with passkeys would write: three calls
(options, `navigator.credentials.get/create`, post the answer), the JSON
helpers, and a status line. An authenticator app's enrollment page shows
the secret and the `otpauth://` link and no QR code, since auth leaves the
drawing to the app (documented in its "Out of v0.3"). Neither is a bug.
They are the two things between "auth supports passkeys and TOTP" and "a
page that does": a Decision on the board; the default is auth/passkey
embedding the script (`passkey.Script`, served by the app) with a stable data
attribute contract, and ui shipping a `components.QR`.

### F55 — the first proof's flow needs an app-side switch (observation; auth)

After a password, a provider or a passkey the app asks `Flow` what comes
next and writes the same switch each time: verified, so finish; a passkey is
offered, so ask for it; an authenticator app, so its code; an address, so
send a code. `afterFirst` is that switch (and auth's own `examples/shop`
has it). Right as an API, since the pages differ per app. Recorded as
the place a helper (`Flow.Next()`) would go if a second app asks.

### F37, again (three more times, I3 part B)

Three new routes' links in the same edit as their directives failed
`handlers gen` again, and the generate dance (stub the links, generate,
put them back) is a script of 20 lines in `/tmp`. The ask of F37 stands,
and it is now the most repeated finding of the iteration.

## I3, part C: the activity page and partner API keys (2026-12-01)

Built: `internal/confab/activity.go` (auth's `Recorder` and messages'
`Recorder`, both into one `activity` table), `internal/admin/activity.go`
(a table over `activity_view`, newest first, searchable, filtered by source
and by when) and `internal/admin/apikeys.go` with `internal/api/keyguard.go`
and `internal/confab/apikeys.go` (create, show once, list, revoke; a key on
the `X-API-Key` header reaches the permission routes its scopes name and its
owner still holds). `e2e/keys_test.go` drives both, and `TestPasskey` and
`TestProviderIdentity` now press "remove" and "unlink".

### F56 — auth has no API keys, so Confab wrote its own (friction, medium; auth, handlers) — closed 2026-12-05 (auth/apikey v0.1.0 and authguard.WithAPIKeys; Confab deleted its ~190 lines, the table and the guard)

The skill's "Out of v0.3" says it and handlers' backlog item 3 waits on it;
Confab is the app asking. What it needed, and wrote in 190 lines, is small
but all security-sensitive: a random key with a public prefix and a hashed
secret (a fast hash, since the secret is 256 random bits), shown once,
revocable, listed without its secret, with last use; a scope that is the
*least* of what the key names and what its owner still holds (checked each
request, so a demoted owner demotes the key); a guard that refuses a key on a
session route and answers 401 for a wrong key and 403 for a missing scope;
and a separate header, since `Authorization` is the bearer carrier's. None of
it is the app's business logic. The default of the Decision: `auth/apikey`
(nested module, bbolt, protobuf records) with `Create`, `Verify`, `Revoke`,
`List`, `authguard` admitting a key by option, and `authtest` fakes.

### F57 — `handlers vet -strict` pushes a one-route permission onto another's (observation; handlers) — closed

The activity page wanted its own permission (`activity.read`); `-strict`
warns "used by this route only", so the page took `settings.manage`. The
warning is the vet's design (a permission is for a group of routes), and
reusing one is fine here. Recorded because an audit page is exactly where a
permission of its own would be right.

### F58 — messages' event doesn't say for whom (friction, low; messages) — closed 2026-12-05 (messages v0.4.0: WithSubject; the activity page shows for whom)

The activity page shows `auth.sign_in_code.sent` from messages' `Recorder`
beside `session.created` from auth's, and can't join them: `messages.Event`
has the message id, the kind, the channel, the state and the reason, and
neither the user nor anything the sender passed. The address is left out on
purpose (PII), so the row says a sign-in code was sent and not to whom. The
default of the Decision: a send option `messages.WithSubject(id string)`
(an opaque tag the sender chooses, stored in the record and copied to the
`Event`), which `authmessages` sets to the user id. Additive.

### F37, again (three more times, I3 part C)

A new route's links in the templates and the Go code in the edit that
declares it, three times (the activity page, the keys page, its row actions).
What works without editing and restoring the links: a temporary
`adminroutes/stub_tmp.go` declaring the builders and `L10n` variables the code
names, `make generate`, then delete the stub. Ten lines and mechanical,
which is the case for `gen` doing it.

### F53, looked at again

F53 isn't a ui bug: htmx's boost applies to every form in a boosted subtree,
and `hx-boost="false"` is the documented way out. Nothing in ui or htmz to
fix; the ui skill says it.

## Iteration 4: background work (2026-12-01)

Confab hand-wrote what jobs and files will be, as messages' outbox was
hand-written first (neozp D5), so their briefs can cite code:

- **A scheduler** (`internal/confab/jobs.go`, table `job`): one row per
  (name, key), claimed with `FOR UPDATE SKIP LOCKED` and a lease, retried with
  backoff, run at its date; `JobRunner.Run` sleeps until the next job is
  due. It runs two jobs: closing the call for papers at `cfp.closes_at` (a new
  mutable setting), and a notice to speakers with talks still waiting, three
  days before.
- **Reminders through messages** (`reminders.go`, table `reminder`): a talk
  accepted gets a message with `NotBefore` a week before its event and
  `NotAfter` its last day, cancelled if the talk is no longer accepted; the
  closing notice is sent by the job.
- **A second storage backend** (`s3.go`): speaker photos in an S3-compatible
  bucket, signed by a hand-written Signature Version 4 client, tested against
  `internal/s3fake`, which re-derives the signature on its own.

Tests: `jobs_test.go` (a job runs once at its date; retries with growing
delays then fails; a lease ends and another runner takes over; four runners
over forty jobs run each once), `reminders_test.go`, `s3_test.go`, and three
browser tests (`TestCFPClosesAtItsDate`, `TestSpeakerPhotoGoesToS3`, and the
earlier ones unchanged).

### F59 — a job's effect on settings is per replica (observation; cfgx, jobs)

The `job` table is shared, so any replica may claim `cfp.close`, but its
effect is `Settings.Update(SetCFPClosed(true))`, and cfgx's runtime settings
are per instance (interface §7.3): only the replica that ran the job refuses
new talks. `cfp.closes_at` has the same limit: it is saved on the replica the
organiser reached. With one process (D2's premise until v1) nothing shows;
with two, the state a job changes must live in the database. The jobs brief
says so: a job's effect belongs in shared state, and the CFP's own state
(`closed`, `closes_at`) would move to Postgres.

### F60 — `retry.max_age` counts from the due date even before a first attempt (friction, low; messages) — closed 2026-12-05 (messages v0.4.0: the age limit applies after the first attempt)

A reminder due while the delivery loop wasn't running (a restart, an outage)
is judged late when the loop returns: `now >= FirstDueAt + max_age` makes it
`Failed` with reason `retry_limit_exceeded` before any attempt was made. With
the default 24 h, an outage longer than a day fails every message that fell
due meanwhile, untried. The test saw it by advancing the clock past a one-hour
limit. The default of the Decision: the age limit counts from the first
attempt (or the due date only once `Attempts > 0`); `NotAfter` stays the
deadline for a message that is useless late.

### F61 — a speaker has no locale, so a reminder is in the default language (friction, low; app) — closed 2026-12-01

`messages.Recipient.Locale` takes the recipient's language; the speaker row has
none, so every reminder is in English. A `locale` column on `speaker`, set from
the language of the request that created or edited the speaker (and the
portal's cookie), is the app's to add. Left out of I4; recorded for I5.

### F62 — the key is the only record of where a file lives (observation; files)

A photo's key starts `p-`, and that prefix is how `Open` and `Delete` choose
between the disk and the bucket. Nothing else in the database says which
backend holds a file, so changing the store behind a key means rewriting
keys. The files brief's `File` metadata (backend, size, checksum, scope)
answers this; the hand-written seam shows why `Store` needs to be chosen per
key, not per `Files`.

### F63 — an object in memory is the whole of the S3 client's design (observation; files)

`S3.Put` and `S3.Get` hold the object (S3 wants `Content-Length` before the
body, and the signature hashes the payload); `PutPhoto` caps a photo at 4 MiB
to bound it, and `Open` returns a `bytes.Reader` so `http.ServeContent` can
seek. A slide of 20 MiB or a video would need what the brief proposes:
`OpenRange(offset, length)`, a streamed multipart upload, and a presigned
redirect for large reads. SigV4 itself was about 60 lines and its fake server
about 40 (it re-derives the signature, so the client's was checked, not
mirrored).

### F64 — a reminder is sent at least once, and `Send` has no way to say "once" (friction, medium; messages) — Decision on the board

`RemindCFPClosing` sends, then records the message id in `reminder`; a crash
between the two sends the notice again when the job retries. The same holds
for `SyncTalkReminders`. `Cancel` of a message already claimed or sent answers
`ErrNotQueued`, which the app ignores. What would close it is a key on `Send`:
`messages.Once(key)` returns the first message's id when the key was used
within retention, so the job needs no table to be safe to repeat. The default
of the Decision: `Once(key string)` as a `Send` option, additive, the key kept
in the outbox's record for the retention window.

### F65 — the database and the outbox are two stores with no transaction between them (observation; messages, jobs)

`SetState` commits the talk's state, then queues the reminder; a failure
between leaves a decision without its reminder (the error reaches the caller,
which logs it). Saving the settings schedules the job after cfgx's update
commits. Neither can be one transaction (Postgres, bbolt, bbolt). What helps
is the pattern the job table makes possible: a reconcile job that makes the
reminders match the talks' states, safe to repeat. Not built; the jobs brief
lists it as the use case that decides whether jobs need a "run every N" kind
beside "run at".

## Closing I2, and moving onto this session's releases (2026-12-01)

Versions: cfgx v0.4.1 (v0.4.0's protobuf store, then F45's wording) and
handlers v0.5.2 (and `cmd` v0.5.2; `authguard` and `openapi` have no newer
tag). Every other neozp module is at the tag it was.

### F45 — `seed` can't run beside `serve`, and the error tells a settings user what to do (friction, low; cfgx) — closed 2026-12-01

neozp roadmap I2's check: can two commands of one app share the bbolt file?
They can't, as cfgx's interface §7.3 says: `serve` holds `confab.db`, and
`seed` started while it runs stops in about a second with `confab.db: store
is held by a running process; change settings through the application`. Run
`seed` first (it is idempotent) or stop `serve`.

The finding was the wording: it was written for `config set`, where "through
the application" is the way out; for `seed` the way out is to stop the
server. Closed in cfgx v0.4.1: "...; stop it, or change settings through the
application". The prefix is the same.

### The browser tests (I2) — closed 2026-12-01

`e2e/` drives the built app in headless Chrome with chromedp: sign in with
the password and the emailed code (read from the `dir` transport's outbox),
create an online event, publish it from the list (an htmx PATCH that swaps
the row) and accept a seeded talk (an htmx POST), then the later iterations'
flows. Each test runs against a throwaway database beside `dev.env`'s, so it
never touches a developer's data: `make e2e`, and a CI step after `make
test`. GitHub's ubuntu-24.04 runners forbid the user namespaces Chrome's
sandbox needs, so CI sets `CONFAB_E2E_NO_SANDBOX`.

What it taught about writing browser tests against ui (no package finding):

- A row action sits in a popover menu, so a test opens `<row>-actions` first.
- ui's date inputs take a value set by script (`input` and `change` events).
- A page that arrives by a boosted swap is still settling when its fields
  are visible: a click straight after `WaitVisible` sometimes lands where the
  button was and submits nothing (one run in six on the portal test). Wait
  for `.htmx-request`, `.htmx-swapping`, `.htmx-settling` and `.htmx-added`
  to go before the click.
- A toast is shown by script after the page loads, so a test waits for its
  text (and the proof of a save is the saved record, not the toast).

### cfgx v0.4.0's upgrade of a real store — checked 2026-12-01

The check messages v0.3.0 had, on Confab's own file. Confab at cfgx v0.3.1
migrated, seeded and served, and an organiser changed the call for papers'
`max_talks` three times through the settings page. That store had format `1`
and, among others: 13 stored settings, 14 history entries (three of them
`cfp.max_talks`), 831 i18n catalog values with 14 Arabic translations, a
session, a credential and five grants. A copy of `confab.db` was opened by
Confab at cfgx v0.4.1 (`serve`), the organiser signed in with the old
password and saw `max_talks` = 5, and changed it to 6.

The new file has `cfgx/meta/format` = `2`, 13 settings, `cfp.max_talks` with
four history entries (the three old ones, and the new change), every other
history bucket as before, the same catalog and translations, and auth's
records and grants unchanged (the first sign-in on the new binary added a
second session). Nothing was refused or dropped.


## Cross-model review of I2–I4 (2026-12-01)

example#12–#17 merged without a cross-model review. Gemini 4 Carbon (High)
reviewed the security-bearing code in four parts (the portal, invitations and
recovery; the API keys; the OIDC, passkey and TOTP code and the development
provider; the S3 client, the scheduler and the reminders), and each claim was
checked against the code before anything changed. What was real is fixed in
this change, with a test; what wasn't, or isn't Confab's to fix, is here too.

### F66 — anyone who may invite staff may invite into root (security, high; Confab) — closed 2026-12-01

`groupOptions` listed every group but the speakers', root included. A staff
member holding only `staff.manage` could invite a second account into root,
and the posted `group` wasn't checked against the options. `groupOptionsFor`
now lists only groups no stronger than the inviter's own (root only for a
member of root, and no group holding a permission the inviter lacks), and
`StaffInviteSend` refuses a group outside that list.
`TestStaffInviteGroupsStayWithinTheInvitersOwn`.

### F67 — adding a second factor needed no fresh proof (security, high; Confab) — closed 2026-12-01

Removing a factor and unlinking an identity required a step-up, adding one
didn't. A stale session could enrol its own passkey, authenticator or
identity, then answer the step-up with it and remove the owner's. The three
enrolments now need the same fresh proof (the passkey page's script follows a
`stale` answer to the step-up). The authenticator's secret page and the
recovery codes carry `Cache-Control: no-store` and `Referrer-Policy:
no-referrer`. The two cookie-carried sites also sit behind
`http.CrossOriginProtection`, beside SameSite=Lax.
`TestAddingAFactorNeedsAFreshProof`.

### F68 — an enrolment's flow cookie isn't bound to the session that began it (security, medium; auth) — closed 2026-12-01

The OIDC callback finishes an enrolment from the flow cookie alone. If the
enroller signs out between the redirect and the callback, whoever returns
from the provider with that cookie in the browser links their identity to the
enroller's account. Confab refuses the enrolment's end when no session is
present, but it can't say whose session: `auth.Flow` doesn't expose the
flow's user.

*Resolution:* the signed-out case was already refused by auth (`Finish` needs
the flow's own session, and the flow dies with it). What was open was another
live session adding a proof to the flow: `Challenge` and `Prove` only checked
the flow's session was live. auth v0.4.1 (A30, auth#40) binds them: another
session is `ErrFlowExpired`, and an `Enroll` flow's proofs need the session
(`ErrNoSession`). Confab moved onto v0.4.1; its own check stays as a second
line. A `StepUp` flow with no session still proves (auth's §7 tests); whether
it should need one is a Decision on the board.

### F69 — a speaker's edit could overwrite an organiser's change (bug, medium; Confab) — closed 2026-12-01

`EditOwnTalk` read the talk, checked its state, then ran the whole-row
`UpdateTalk` and deleted every slide not in the list it had read: an
organiser accepting, scheduling or adding a deck between the read and the
write was written over. It now runs one `UpdateOwnTalk` statement that
changes only the speaker's fields and only `WHERE state = 'submitted'`
(`TestSpeakerScope`). `MyTalkSave` also stops showing a 404 or a failed save
as a form error.

### F70 — the API key guard (security, medium; Confab) — closed 2026-12-01

- A suspended or removed owner's keys kept working while their groups
  remained: the guard now asks the directory.
- Every error from verifying a key was a 401, so an outage told a partner to
  give up. Only `ErrKeyInvalid` is a 401 now, and a key of the wrong shape
  (a NUL byte in the prefix was a database error) is refused before the
  database sees it.
- A valid key sent to a public route was refused with 403 while no key got
  200; it passes now.
- `Admit` verified the key, and wrote `last_used_at`, once per route. It
  verifies once, and `last_used_at` is written at most once a minute and only
  for an admitted request.

### F71 — the one-time key page could lose the key (bug, low; Confab) — closed 2026-12-01

The key was created, then the page rendered the table: a table-fragment
request, or a failed listing, dropped the key for good. The page with a key
now sets `Cache-Control: no-store` first and renders whatever happens.

### F72 — the call-for-papers jobs (bug, high; Confab) — closed 2026-12-01

- The settings page called `ScheduleCFP` on every save, which forgot the
  sent notices and queued the reminder job again: saving any setting in the
  last three days before the closing mailed every speaker a second time. It
  does nothing when the date is unchanged.
- A date moved while the job was running was lost (`Schedule` skips a running
  job and the handler then found "not yet" and finished). A handler may now
  return `Moved{At}`, and the runner queues the job again for that date.
- A handler's panic took the server down, and a job whose lease ended on its
  last attempt was claimed again for ever. A panic is the job's error, a
  lease that ends with the attempts spent fails the job, and each outcome
  names its attempt so a run that outlived its lease can't overwrite the
  claim that replaced it.

### F73 — the reminders (bug, medium; Confab) — closed 2026-12-01

- `withdraw` forgot the message id before cancelling, and called any error "none": a rejected speaker's reminder could still go out. It cancels first
  and forgets only on success or on messages' own "gone" and "not queued".
- Two accepts at once queued two reminders, one never cancellable: the one
  that loses the insert is cancelled.
- One speaker's bad address stopped the closing notice for every later
  speaker on each retry: the failures are joined and the rest are sent.
- The closing notice named a date; it names the minute and the zone (UTC).

*Not changed:* the notice goes to every speaker with a submitted talk, in any
event, because the call for papers is one setting for the whole app; and the
mail goes in the default locale because a speaker has no locale of its own.

### F74 — the S3 client (bug, medium; Confab) — closed 2026-12-01

The path went to the server in Go's encoding, which leaves `@ + : = $ & , ;`
alone and S3 encodes: a key with one failed with `SignatureDoesNotMatch`. The
fake server now builds the canonical path from the decoded one, as S3 does,
and the client encodes as AWS's `UriEncode`. A key with a `..` segment or a
leading slash is refused before it is signed, a redirect isn't followed (Go
turned a PUT into a GET and called the answer a success), and an object past
32 MiB is an error instead of a truncated read.

### F75 — the development provider (low; Confab) — closed 2026-12-01

`serve` doesn't link `internal/devidp` (`go list -deps .` has no `devidp`;
only `tools/devidp` and the browser tests do), and auth's `oidc` refuses an
`http://` issuer except on localhost. The provider itself redirected to any
`redirect_uri` and took the identity at `/token`, not at `/authorize`: it
now checks the client and the address and keeps the identity it authorised.

### Reviewed and left as it is

- **Any `api_keys.manage` holder may revoke any key**, and sees them all: the
  permission is the administrator's, and a key's creator can't hold more than
  they do. If keys should belong to their creator, that is a rule of the
  application's, not a defect. No expiry either; a key lives until it is
  revoked.
- **Recovery says when a wait is in force** (the one thing `RecoverSend`
  differs on between a known and an unknown address). auth's decoy flow for an
  unknown address counts the same attempts, so the wait is the same for both;
  non-wait errors are now logged instead of silently swallowed.
- **An uninvited speaker can set a password** through recovery. The portal's
  permission is held by the Speakers group, which the invitation joins, so
  the account opens nothing until then.
- **CSRF**: every cookie is SameSite=Lax and the sites now refuse a
  cross-origin unsafe request; the API takes no cookie.
- **One shell for two populations** and **`Invite` partial failure**: a staff
  invitation that fails after the staff row is written leaves an address
  nobody can invite again (Confab has no way to delete a staff row, and none
  for a re-invite). F76 (low, Confab): a re-invite action for a staff
  member who hasn't accepted. Closed 2026-12-01, below.

### F76 closed: pending invitations (2026-12-01)

`/admin/staff/pending` lists the staff invitations nobody has accepted, with
**Send again** and **Withdraw**, both POSTs (neozp D9) needing `staff.manage`.

- **"Pending" is Confab's own flag** (`staff.pending`): set when an invitation
  is made (before the group join and `Invite`, so a half-made one is listed
  too) and cleared by `AuthActivity` on auth's `password.set` or
  `session.created` for that user. auth has no way to ask whether an invitee
  has accepted, so the app keeps the fact itself.
- **Scope is the invitation's rule:** the caller sees and manages only invitees
  whose groups they could invite into (`mayManageInvitee`); root's stay out
  of a manager's reach.
- **Withdrawing** follows auth's order for deleting a user: the staff row
  (only while still pending, so an acceptance in between wins), then
  `access.RemoveUser`, then `Auth.DeleteUser`, which also drops the links. The
  address can then be invited again; an accepted invitee is refused with 409.
- **Sending again** makes a new invitation; auth can't withdraw the earlier
  link, which stays valid until it expires and goes to the same address.
- No step-up: it is the invite's own authority, no stronger.
- Tests: `TestPendingStaff` (store, the recorder's hook), the scope table in
  `internal/admin/invite_test.go`, and `TestPendingInvitations` (resend, the
  confirmation, withdraw, re-invite, an accepted invitee refused).
- F37 again: the two new routes were linked from the code that declares them,
  so `handlers gen` refused, and the links went out and back in (a Decision on
  the board).

### F61, closed (2026-12-01)

A speaker has a language of mail: `speaker.locale` (empty is the default
language), a select of the translator's locales on the speaker form, an
optional fourth column in the speakers CSV, and a seeded Arabic-speaking
speaker. It is the `messages.Recipient.Locale` of the talk and call-for-papers
reminders, and `Store.UserLocale` is authmessages' `WithLocale` lookup, so the
invitation, recovery and sign-in mails of a speaker are in their language too
(a staff member has none, so the request's language applies). Tests: the
column and lookup, an Arabic subject for both reminders, and the form in the
browser.

Two frictions on the way, neither new: adding the column's label needed F33's
two-stage `make generate` again (handlers' type-check runs before models'
labels exist), and the reminder test needed the messages clock for the
closing date, since its window is checked against that clock.


## Iteration 5: the surface Confab hadn't used (2026-12-01)

neozp's D2 gate asks that Confab use each package's whole surface, and
[the measure](https://github.com/epistemer/neozp/blob/main/docs/surface-coverage-2026-12-01.md)
listed what it didn't. Iteration 5 builds the parts of that list a
conference organiser would really use, with released APIs only.

### Built (closed)

- **Recovery codes at sign-in** (`auth.RecoveryCode`, `MethodRecoveryCode`):
  a user who holds a second factor and has lost it signs in with the password
  and one of the codes shown at enrolment; each works once. A form of its own
  on the code page, `POST /sign-in/recovery`. `TestRecoveryCodeAndDevices`
  proves a code works and a spent one is refused.
- **Remembered browsers** (`Auth.Devices`, `ForgetDevice`): the security page
  lists them with when they were last used and expire, and "Forget" is a POST.
  Forgetting one brings the second proof back (same test).
- **ui/remote for speakers**: the hand-written `SearchSpeakers` query, its
  `speakerLabels` and its search handler are one `remote.New(...)` of speaker
  views (`h.speakerSource()`), which labels the talk form's select, the talks
  table's filter and the palette, and is the search route's whole handler.
- **messages/smtp**: `TestSMTPDelivery` runs the app with the SMTP transport
  against an in-test server on the loopback (no TLS, which `smtp` allows only
  for a loopback host without credentials) and signs in with the code it
  received; the dev outbox stays empty.
- **messages/webpush**: staff subscribe a browser on the security page
  (`push.js`, `sw.js`; the key, subscribe and unsubscribe routes), a submitted
  talk pushes a notification to every subscribed browser, and a push service
  that answers 410 has the subscription removed by messages' Recorder.
  `TestWebPush` has a fake push service that holds the subscription's keys and
  decrypts the RFC 8291 body, so it checks the VAPID header, `aes128gcm`, TTL,
  and what the notification says.

### F77 — Web Push's keys are required by every command that uses the messages group (friction, low; messagesschema) — closed 2026-12-05 (messagesschema v0.3.0 and messages v0.4.0: only serve asks for the push keys)

`messagesschema.WebPush()` marks the VAPID keys and the contact URI
`Required()`, and the generated settings then require them from `serve`,
`seed` and anything else that uses the group, though only `serve` pushes. An
app that wants push as an option has no way to leave it off: omitting the
group stops `webpush.Config` from being satisfied, and a deployment without
push must still invent a key pair. Confab put a development pair in
`dev.env`; the browser tests get it from the environment too.

*Would help:* the subgroup not marking its keys required, with `webpush.New`
refusing a missing key (so a deployment that sends push fails when it starts),
or an `Optional()` on the group. A schema addition in messagesschema: epistemer's
call.

### F78 — a remote source's label is one column (friction, low; ui/remote) — closed 2026-12-05 (ui v0.10.0: remote.Label; the speaker search shows Name <email>)

The hand-written search answered "Name <email>" so two speakers with the same
name could be told apart; `remote.New(list, key, label)` takes one label
column. The search still matches both columns (`Search(sc.Name, sc.Email)`),
but a suggestion reads as the name alone.

*Would help:* a label built from the row (`remote.Label(func(R) string)`), or
a second column joined in brackets. An API addition: epistemer's call.

### F79 — SMS has no flow worth building here (observation; auth, messages)

`MethodSMSCode` makes a phone a second factor and `messages.SMS` a channel, and
the speaker has a `phone` column. Confab does not use it: a conference tool's
speakers already receive mail, the second factors it offers (a passkey, an
authenticator app, recovery codes) are stronger than a text, and a fake SMS
transport would test the plumbing without any behaviour a person could have
an opinion about. Left unused on purpose: the measure should count it as a
feature Confab shouldn't use, not a gap.

### Built, part 2 (closed)

- **cfgx kinds the schema hadn't used**, each a setting a deployment really
  has: `server.public_url` is a URL (the getter is a `*url.URL`, and a value
  without a scheme is refused at start); `storage.max_slide_size` is a byte
  size (`20MiB`, with a range, read by the talk form's file rule); and the
  photo store's endpoint and its two keys are a cross-key rule,
  `AllOrNone`. `TestSettingsRules` runs `confab config validate` over eight
  cases. A list kind (`Strings`, `Ints`) and a `Location` weren't added: no
  Confab behaviour asked for one, and a setting made up for the measure would
  be a feature nobody uses.
- **errors' RateLimited and Unavailable kinds**: the API key guard counts the
  wrong keys a client presents (ten a minute) and answers the next with
  `ErrKeyRateLimited` (kind `RateLimited`, a 429 with the seconds to wait),
  and a database that can't answer is `ErrKeyUnavailable` (kind `Unavailable`,
  a 503 a partner's client retries) rather than a bare 500.
  `TestFailureLimiter`, `TestKeyErrorKinds` and the e2e subtest
  "too many wrong keys".
- **i18n's Orphans and Prune**: the translations page says when texts have
  gone from the app and offers to remove their translations. The POST is a
  step-up action (it drops every language's text for them), and the toast says
  how many went. `TestPruneNeedsAFreshProof`.

### F80 — a flash isn't shown to a page loaded by `fetch(..., {redirect: 'manual'})` (observation; handlers/middleware)

Writing the prune test, a `fetch` that posted with a manual redirect and a
navigation after it showed no toast, while the same POST made by a submitted
form did. A form is how a person does it, so the test submits one; nothing
needs fixing, but a test that posts by `fetch` and then looks for a flash
should not expect it to appear.

### Left unused on purpose

These are in the measure's "unused" lists and would be contrived here: auth's
SMS second factor (F79), htmz's embed (ui serves it), `ui/icons`' other 2,549
icons, cfgx's file-valued and location keys, errors' `Def` values and
`Internal` kind, i18n's `DeleteLocale` (a conference app doesn't retire a
language), and the kernel's providers, which ui's components use for it.

## Trying Confab by hand (epistemer, 2026-12-05)

### F81 — a link copied from a development .eml is wrong, and the error doesn't say why (friction, medium; messages/dir, Confab) — closed 2026-12-05

epistemer could not finish a staff invitation: "the token is always invalid".
The invitation flow itself works: with curl, and in the browser tests
(`TestStaffInvitation`), a link decoded as a mail client decodes it is
accepted, a password chosen and the sign-in made. What differs is the dev
transport: `messages.dir` writes the message as a quoted-printable `.eml`, so
the file reads `...accept?token=3DSEu2...` (the `=` of `?token=` is `=3D`) and
cuts a long line with a `=`, in the host as well (`http://localho=` / `st:8099/...`).
A token taken from the file as it is, `3D<token>` or `=3D<token>`, answers
401 "the code or the link is wrong, used or expired", which is also what a
used or expired link says. Confab's e2e helper decoded the whole file as one
quoted-printable stream, which hid this.

Fixed in Confab: `internal/mailview` decodes a message the way a mail client
does (each MIME part by its own Content-Transfer-Encoding) and lists the links
a person sees; `make mail` prints the development mail through it;
the e2e helpers use it; `TestInvitationLinkAsMailed` follows the link as the
mail has it, asserts that both parts carry the same working link, and that
the two raw forms are refused. The README says not to copy a link out of the
file.

*Would help (not decided; messages' dev transport):* `dir` also writing a
decoded `<id>.txt` next to the `.eml`, so a person can read the mail without a
tool; or `7bit`/`8bit` for the text part. And an error page that tells an
unused-but-malformed token from a used one: auth answers one error for both
on purpose (no oracle), so that is not asked.

### F82 — every group is "Reviewers": the app has one group and no way to make another (gap, medium; Confab) — closed 2026-12-05 (a groups page: list, create, rename, set permissions, delete an empty group; epistemer, D16)

The invite page lists the groups a staff member may invite into. A fresh
database has `Root` and `Reviewers` (the seed makes it), the speakers' group
the portal invitation joins, and nothing else, so every non-root group the
page shows is "Reviewers". There is no page to create, rename or give
permissions to a group; the admin has no permission matrix either. Not a bug
in the invitation, a missing feature: a groups page (list, create, rename,
grant and revoke permissions, with step-up) is the follow-up; epistemer's call
whether to build it.

### F83 — a time setting is "text" to the store, so a page can't offer a date input by itself (friction, low; cfgx) — closed 2026-12-05 (cfgx v0.5.0: KeyInfo.Format; the settings page reads it)

The settings pages (one per top-level group with a mutable key, nested groups
as fieldsets) are built from cfgx's own description of the keys
(`store.Keys` and `List`: path, kind, enum, current value). Each kind has
its input: bool a checkbox, int a number, an enum a select, a duration, string
or URL a text input. `cfp.closes_at` is `dsl.Text[time.Time]`, whose kind is
"text": nothing says it holds a time, so the app names it in `timeKeys` to
get a date-and-time input. *Would help (an API addition, cfgx's call):* a
`KeyInfo.Format` hint ("time") for `dsl.Text[T]` when T is `time.Time`, or a
Go type name.

## Adopting the releases of 2026-12-02 to 2026-12-05 (2026-12-05)

Confab moved onto cfgx v0.5.0, i18n v0.5.0, genx v0.3.0, models v0.6.0,
messages v0.5.0 (messagesschema v0.3.0, authmessages v0.2.0, webpush v0.2.0),
auth v0.5.0 (passkey v0.4.0, apikey v0.1.0), handlers v0.6.0 (authguard,
openapi, cmd v0.6.0) and ui v0.10.1. A finding is done when Confab deletes its
workaround; what went:

- `internal/api/keyguard.go` and `keylimit.go` (and tests), `internal/confab/apikeys.go`
  (and test), the `api_key` table, its view and queries: auth/apikey and
  `authguard.WithAPIKeys` do it (F56).
- `internal/admin/assets/webauthn.js`: `passkey.Script` (F54), and the TOTP page's
  hand-drawn secret: `components.QR`.
- `requireFresh` and the four hand-written stale checks: `//h:within 5m` and the
  error page's ErrStale redirect (F52).
- `timeKeys` in the settings pages: `KeyInfo.Format` (F83).
- The two-stage `make generate` for a stale models file: `after:` on the
  settings and routes producers (F33, genx v0.3.0).
- A dev VAPID pair in the root test: only `serve` asks for push keys (F77).

### F84 — a route's window is the directive's, and an app can't set it (friction, low; handlers)

`//h:within 5m` is fixed in the source, but Confab keeps the window a setting
(`security.step_up_window`), and its browser tests set it to four seconds to
meet a stale proof without waiting five minutes. handlers has no way to scale
a window, so `windowguard.go` wraps the guard: a route asks for the shorter of
its own window and the setting's. It works, in 40 lines; a window that only
ever shortens is the right rule.

*Would help:* a documented way for an app to give `Within` windows at start
(a named window, `//h:within step-up`, resolved by the guard from an option).
An API addition: handlers' call, in a Decision on the board.

### F87 — a stale proof hides the action it guards, with nothing to click (friction, medium; handlers, ui)

`//h:within`'s `Admit` doesn't admit a route whose proof is stale (the design
says so, so ui's actions can react), and ui's actions are simply absent when the
guard doesn't admit them. A person whose proof is five minutes old finds the
Delete action gone from the events table, and no hint why: worse than the old
click-then-step-up. Confab's guard wrapper answers `Admit` without the window,
so the action stays and the click meets the step-up.

*Would help:* the action shown as "confirm it's you" (the decision's words), or
`Admit` taking the window out by an option. An API question for handlers and ui,
in a Decision on the board.

### F85 — auth/apikey has no listing, so the keys page lost its table (observation; auth/apikey, ui)

The hand-written keys were a Postgres view under a ui table: search, sort,
paging. `apikey.Store.ListAll` returns a slice, so the page is a static table
(a few partner keys are a few rows). A table over a slice would be a ui
addition (a `listing.Source` over memory); nothing is asked for yet.

### F86 — `handlers gen` still stops when an existing builder's parameter type changes (friction, low; handlers)

v0.6.0's `gen` tolerates a link to a builder that doesn't exist yet. Changing
the revoke route's `{id}` from `int64` to `string` still failed ("cannot use
k.ID (variable of type string) as int64 value in argument to ApiKeysRevoke"),
because the old builder exists with the old signature. The dance was one
step: point the link at a literal, generate, put it back.

*Would help:* the same "not yet" for any type error that is only a use of a
generated builder. Part of F37's decision; recorded so that decision can say
whether it covers a changed signature.

### F33, closed

`after: [github.com/epistemer/models:labels, …:enums, …:views, …:pgx]` on the
settings, admin-routes and portal-routes producers: removing `api_key_view`
regenerated models first and cfgx's producer type-checked a fresh package, the
case that broke twice in iteration 1.

### The groups page (D16) — closed 2026-12-05

`/admin/groups` (`internal/admin/groups.go`, `groups.templ`): the groups with their
member counts and permissions, a form to create one, and a page per group to
rename it, set its permissions and delete it when it has no members. Each
change is a POST behind `//h:within 5m`. A person changes only a group no
stronger than themselves (the invite page's rule): never root or the speakers'
group (the portal makes that one by name, so renaming it would make a second
at the next start), never one holding a permission they lack, and they give
only permissions they hold; a name already taken (any case) is refused.
`TestGroupsAreEditedWithinTheEditorsOwnPermissions` and `TestGroups` cover it.

Adding the routes needed one `make generate`, with the links to the new
builders in the same edit: handlers v0.6.0's tolerance for a builder that
doesn't exist yet (F37) at work.

### F88 — TestTOTP used its whole 90 s browser budget on a cold CI runner (observation; Confab's tests)

On the first CI run of the groups page (example#30, 2026-12-05) `TestTOTP` failed
after 91.98 s at the wait for `#recovery-codes` after the finish click; the same
commit passed on `main`'s own run. What the log shows: the sign-in mail was
delivered at the server's start and nothing else was logged for 90 s, and in the
same run `TestOrganiserFlow`'s sign-in alone took 20 s, so the runner was slow.
What it rules out: the test already computes the *next* 30-second step's code
for its second sign-in (replay protection never makes it wait for a step), the
`.ui-qr-secret` wait before it had passed, and the finish route has no
`//h:within` window. The cause isn't proven; the budget was the limit.

Fixed by making it bounded and readable rather than guessed at: each test gets
three minutes (`browser`), and `doWithin` gives the enrolment steps 45 seconds
of their own and, on a failure, prints the URL and the page text, which a
test that ran out of its whole budget couldn't (its browser is gone by then). If
it fails again, the page says why.

**Looked into again (2026-12-05, a separate pass): the cause is still not
proven, and four causes are ruled out by experiment.** Against the pre-merge CI
log: line 189 is the `t.Fatal` after the enrolment finish step, so the failing
wait was `#recovery-codes` after the finish click, and the server logged
nothing for 90 s. Reproduction attempts on the same tree:
- *CPU starvation*: the test pinned to one core (`taskset -c 0`,
  `GOMAXPROCS=1`) with four busy loops on the same core, 12 runs, 12 passes
  (27 s a run against 9 s idle).
- *The TOTP step boundary*: the finish code computed 300 ms before a 30-second
  boundary, 8 runs, 8 passes. This also follows from auth's rule
  (`totpMatch` accepts the step before, now and the step after, and only a step
  later than the credential's last one), and the sign-in code is already the
  next step's.
- *Replay or the window* at sign-in: not reached in the failing run.
- *The finish route*: no `//h:within` on it, and the same route passes in 20+
  other runs.
What remains is the runner: a Chrome tab that died or stalled leaves chromedp
waiting on an element that never comes, silent until the budget ends. The first CI
run on this runner already printed Chrome crash traces (before `--no-sandbox`).
Not proven, so the fix is to make that case loud and immediate rather than
silent: `browser` listens to `Inspector.targetCrashed` and fails the test the
moment the tab dies (a deliberate `chrome://crash` fails in 0.4 s with "Chrome's
tab crashed; nothing the app did"), and on CI Chrome gets
`--disable-dev-shm-usage` for a small `/dev/shm`. The three-minute budget stays:
a cold runner needs it (a sign-in took 20 s). If it fails again with that
message, it was the browser; if it fails with the page text `doWithin` prints,
that text is the next clue. Status: observation, instrumented; closed only if it
doesn't recur in the next dozen CI runs.

**Recurred (2026-12-11, the nightly, example#34).** `TestTOTP` failed again at
the same wait, and this time `doWithin` printed the page: still
`/admin/account/totp`, the enrolment form with its key, the code field and
Verify, and no error message. So the finish request either never left the
browser or never answered; a wrong or replayed code would have come back with
an error on that page. Serve logged nothing after the sign-in mail, as on
2026-12-05. The tab was alive: `doWithin` read its text, and the crash
listener didn't fire.
On 2026-12-09 the nightly's `TestRecoveryCodeAndDevices` ran out the same way
(`security_test.go:389`, context deadline exceeded), and the 2026-12-10
nightly was green. A rerun of the nightly on 2026-12-12
(https://github.com/epistemer/example/actions/runs/48919333804) passed every
browser test, `TestTOTP` in 5.1 s. Not reproduced, so still not proven; the
next clue is whether the finish click reaches the server, which serve's log
doesn't show. Status: observation, open; it recurred inside the dozen runs.

## The nightly of 2026-12-11 (example#34)

The nightly against neozp's default branches
(https://github.com/epistemer/example/actions/runs/48705957337) failed two
steps: the clean-tree check after `make generate`, and `make e2e` (`TestTOTP`,
F88 above). Reproduced on 2026-12-12 as README.md's "How CI runs" says, with
the modules moved to their default branches of that morning: `make generate`
changes the same files, and `make check migrate test` passes.

### F89 — Confab's generated settings lag auth's released settings schema (observation, low; auth/authschema)

`authschema` v0.4.0, a released tag, adds four keys for auth v0.6.0's features:
`auth.session.max` (most live sessions a user may hold, 0 for no cap),
`auth.confirm.lifetime` (2m), `auth.pin.length` (6) and `auth.pin.tries` (5).
Confab requires `authschema` v0.3.0 and auth v0.5.0, so moving to the default
branches regenerates `.env.example`, `cfgx.lock.json`, `confab.example.yaml`,
`confab.schema.json`, `docs/CONFIG.md` and `internal/settings/zz_settings*`
(now also `zz_settings.labels.json` and `zz_settings_i18n.go`, with cfgx's
default branch). Only additions: the other keys' indexes shift. Nothing in
neozp is wrong; the nightly will stay red on this step until Confab adopts
auth v0.6.0 or later with `authschema` v0.4.0 and commits the regenerated files.
