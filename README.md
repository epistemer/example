# Confab — the neozp example app

Confab is a conference organiser's back office built on every released
neozp package: events with venues and ticket tiers, speakers with photos, talks
with slides, a review workflow, a JSON API for partners, settings that
change in the running app, and translations edited in the app (English and
Arabic, right to left).

It has two jobs:

1. **Show what an app on neozp looks like**: declarative (schemas, routes,
   forms and tables are declarations), configurable at run time (theme,
   call-for-papers rules, every text) and typed end to end (an event's id
   can't be passed where a talk's is expected; a route link is a value, not
   a string; settings are getters the compiler checks).
2. **Find what the packages get wrong.** Every difficulty met while
   building it is in [docs/findings.md](docs/findings.md), with a
   workaround and what would have helped.

Where neozp stands after the first iteration, and what comes next:
[docs/neozp-review-2026-11-23.md](docs/neozp-review-2026-11-23.md).

## Run it

Needs Go 1.27 and Docker.

```bash
make db
```

```bash
make migrate
```

```bash
make seed
```

```bash
make serve
```

Open http://localhost:8080 and sign in as `ada@confab.example` with the
password in `dev.env`. The emailed code is written to `outbox/` as
`<id>.eml`, an RFC 5322 message you can open in a mail client. **Don't copy
a link out of the file in a text editor**: the file is quoted-printable, so
`?token=` reads `?token=3D` there and a long line is cut with a `=` at its
end; the token you paste is wrong and Confab answers "the code or the link is
wrong, used or expired". Read the mail with `make mail` (decoded, each link
on a line of its own), or open the `.eml` in a mail client. `dev.env`
selects messages' `dir` transport (`messages.email.transport=dir`,
`messages.dir.path=outbox`); set `smtp` and the `messages.smtp.*` keys to
send real mail. Codes never reach the log, and never touch the outbox's
own bbolt file, `messages.db` next to `confab.db`. Tick "Remember this
device" to skip the code next time (the security page lists such browsers
and forgets them), and keep the recovery codes shown when you add an
authenticator app or a passkey: each signs you in once if you lose it.

Staff can turn on notifications in the browser on the security page: a
submitted talk is pushed to every subscribed browser through messages'
`webpush` transport. `dev.env` holds a VAPID key pair for local development
only (`messages.webpush.*`); a deployment generates its own, and every
command that uses the messages settings needs them.

The API lives at `/api/v1` (spec: [api/openapi.yaml](api/openapi.yaml)):

```bash
curl -s localhost:8080/api/v1/events/gophercon-delta/schedule
```

`make generate` runs every generator, `make check` runs `genx check`,
`handlers vet` and `go vet`, and `make test` runs the tests (some need the
database). CI runs the same targets.

## How CI runs

Two workflows in `.github/workflows` call the Makefile's targets, so a red
step reproduces locally with the same `make` command. A third builds Confab on
three systems.

**CI** (`ci.yml`) runs on every push to `main` and every pull request,
against the neozp versions `go.mod` requires (the tags):

1. `make generate`, then a check that the tree matches the commit,
   untracked files included.
2. `make check`: `templ generate`, `genx check`, `handlers vet -strict ./...`
   and `go vet ./...`.
3. `make migrate`, which applies `db/schema.sql` to a PostgreSQL 16 service
   on `dev.env`'s port, as `make db` does locally.
4. `make test TESTFLAGS='-race -count=1'`, with `dev.env`'s settings.
5. `make e2e`: the browser tests in `e2e/`. Each builds the app, runs
   `migrate`, `seed` and `serve` against a database of its own beside
   `dev.env`'s, and drives Chrome through chromedp. ubuntu-latest has Chrome;
   locally it needs `make db` and a Chrome or Chromium.

**Build** (`build.yml`) runs `go build`, `go vet` and `go test -race` on Linux,
macOS and Windows, on every push to `main` and every pull request. `main`
requires its three checks. The tests that need PostgreSQL or a browser skip
themselves there.

**Names** (`names.yml`) looks for the names of private apps in the files and in a
pull request's commits and text, from a list that is a secret here.

**Nightly** (`nightly.yml`) runs CI's job at 03:17 UTC, and on demand
with `gh workflow run nightly.yml`. First it moves every `github.com/epistemer`
module in Confab's build list to `@HEAD`, its repository's default branch:
`main`, and `master` for htmz. The run's summary lists the version it built
of each module. Pull requests that change CI run it too.

A red nightly is a finding. The workflow opens an issue labelled `nightly`,
or comments on the open one, and a green nightly closes it. Whoever triages
the issue records the finding in [docs/findings.md](docs/findings.md) and on
the neozp board. To reproduce a red nightly, move the modules as it does,
then run the targets against an empty database:

```bash
export GOPRIVATE='github.com/epistemer/*'
```

```bash
go get $(go list -m -f '{{if not .Main}}{{.Path}}@HEAD{{end}}' all | grep '^github.com/epistemer/')
```

```bash
go mod tidy
```

```bash
make generate check migrate test
```

`git checkout go.mod go.sum` puts the tags back.

What CI needed for the tools:

- **sqlc** is a Go tool in `go.mod`'s `tool` block. On Linux with cgo, its
  PostgreSQL parser (pg_query_go) compiles libpg_query from C: 2m25s on a
  cold cache with 4 cores, against 1m50s with `CGO_ENABLED=0`, which uses a
  wasm parser through wazero instead. CI keeps cgo, which `-race` needs. Its
  first run spent 113s in `make generate`, building every tool, and 58s in
  the tests; setup-go caches the builds per `go.sum` for later runs. sqlc
  needs no database: `sqlc.yaml` names none, so `generate` and `diff` read
  `db/schema.sql`.
- **templ, genx and the tools genx runs** (cfgx, `handlers gen` and
  `handlers openapi`, sqlc) are Go tools too, so there is nothing to
  install. templ runs before genx (F31). genx finds its generators through
  `tools.go`'s blank imports (build tag `genx`). No jq, protoc or Node.
- **oapi-codegen** isn't run by genx. `go generate ./...` runs it, and the
  clean-tree check covers its output (F44).
- **The nightly** fetches neozp's modules straight from GitHub
  (`GOPRIVATE`), because sum.golang.org answered 404 for fresh
  pseudo-versions of `main` (2026-11-29). Every other module, and every
  module in the `go.mod` run, goes through the proxy and the checksum
  database. Its move step also turns off git's auto-maintenance: the
  runner's git ran it in the background between the two fetches Go makes
  per repository, and its gc broke the second ("shallow file has changed
  since we read it").

GitHub turns a public repository's scheduled workflows off after 60 days
without activity. If that happens, turn the nightly back on from the
Actions tab.

## How it's built

| Path | What | Package it shows |
|---|---|---|
| `internal/settings/schema` | the configuration: groups, a store, mutable keys, secrets, commands with their own scope | cfgx (+ authschema, themeschema, i18nschema, messagesschema) |
| `db/schema.sql`, `db/query.sql` | tables, enums and three `_view` relations; comments are the English labels | sqlc + models |
| `internal/models` | sqlc's code plus models' labels, enum options, listings and column sets | models, i18n |
| `internal/confab` | the domain: rules between events, speakers and talks; errors people can read | errors |
| `internal/admin` | the back office: `//h:` routes, forms, tables, actions, pages | handlers, ui, auth |
| `internal/admin/adminroutes` | generated: typed URL builders, route labels, permissions | handlers, i18n |
| `api/openapi.yaml`, `internal/api` | the JSON API, its server and generated routes | handlers (openapi), oapi-codegen |
| `messaging.go` | the outbox (`messages.db`), the email transport and auth's Sender | messages, authmessages |
| `genx.yaml` | every generator, in one manifest | genx |

`make generate` runs `go generate ./...`: templ then genx from main.go,
then oapi-codegen from `internal/api`, which genx doesn't run (F44). genx
runs sqlc, cfgx, `handlers gen` and `handlers openapi`, then models' and
handlers' generators, then i18n's labels generator over every `labels/v1`
file.

## What it uses

### Every `//h:` directive

| Directive | Where |
|---|---|
| `key`, `method`, `path`, `desc` | every route |
| `method` GET, POST, PUT, PATCH, DELETE | `talks.move` / `talks.move_put` (PUT), `events.status` (PATCH), `events.delete`, `speakers.delete`, `talks.delete`, `translations.reset` (DELETE) |
| `path` `/` and `{name...}` | `dashboard` (`/`), `file` (`/files/{key...}`), `translations.*` (`/translations/{locale}/keys/{key...}`) |
| `auth public` | sign-in pages, `event_page`, `locale` |
| `auth session` | `sign_out`, `search`, `file` |
| `auth unverified` with a shared `perm` | `dashboard`, `account` (`staff`) |
| `perm` shared by several routes | `events.manage`, `speakers.manage`, `talks.manage`, `talks.review`, `settings.manage`, `translations.manage` |
| `view` | `events`, `speakers`, `talks`, `translations` |
| `search` | `dashboard`, `events`, `events.new`, `speakers`, `speakers.new`, `speakers.import`, `talks`, `talks.new`, `settings`, `translations` |
| `entity` | `events.new`, `events.edit` → `events`; `speakers.*` → `speakers`; `talks.*` → `talks` |
| `body` | `speakers.create` / `.update` (3MiB), `speakers.import_post` (64MiB), `talks.create` / `.update` (110MiB) |
| `param <name> label` | every parameter |

Parameter types: named integers (`ids.EventID`, `ids.SpeakerID`,
`ids.TalkID`), text unmarshalers (`ids.Slug`, `ids.Locale`), enums from
another package (`models.EventStatus`, `models.TalkState`) and a rest
string.

The API covers `security: []`, bearer, `x-auth: session`, `x-permission`,
`x-route-key`, `x-label`, `x-max-body` and the `Error` schema.

### Every form control kind

| Kind | Constructor | Where |
|---|---|---|
| text | `Text` | event name, speaker name, title |
| multiline | `Text().Hint(KindMultiline)` | summary, abstract, biography, translation |
| password | `Text().Raw().Hint(KindPassword)` | sign-in |
| hidden | `Int().Hint(KindHidden)` | the event's version (optimistic locking) |
| number | `Int`, `Float`, `Number[int32]`, `Int().As(minutes)` | quantity, latitude, capacity, duration |
| checkbox | `Checkbox` | online, consent (required = ticked), remember device |
| toggle | `Bool` (three states) | recorded: yes, no or not decided |
| date | `Date` | first and last day, on sale until |
| datetime | `Time(name, layout)` | a talk's start |
| select | `Enum`, `Number[int64]().Options(rows)` | status, level, format, state; the event of a talk |
| multiselect | `Texts().Options(enum options).As(conv)` | topics, read as `[]models.TalkTopic` |
| file | `File` | speakers CSV |
| files | `Files` | speaker photos |
| group | `Group` | venue, active only when not online |
| list | `List` | ticket tiers |
| remote | `Number[int64]().Remote(search, labeler)` | a talk's speaker |
| upload | `Upload` | a speaker's photo |
| uploads | `Uploads` | a talk's slides |

Also `Parsed[T]` (`ids.Slug`, `decimal.Decimal`), `As`, `Placeholder`,
`Help`, `RequiredWith`, `InvalidWith`, `Options`, conditions with `Eq`,
`In`, `Filled`, `Not`, `All` and `Any`, group checks (`Form.Check`), field
errors from the domain (`Field.Fail`), and the rules `MinLen`, `MaxLen`,
`Matches`, `Email`, `URL`, `Phone`, `CountryCode`, `CurrencyCode`,
`PostCode`, `Min`, `Max`, `Between`, `AtLeast`, `AtMost`, `OneOf` (with
`.Err`), `NotBefore`, `NotAfter`, `MinItems`, `MaxItems`, `Each`, `MinSize`,
`MaxSize`, `ContentType`, `Files`, `MaxFiles` and `rule.New`.

### And the rest

- **ui**: the app shell with nav sections, color scheme menu and a
  language switcher; the auth shell; tables over views (search, sort,
  filters, a remote filter, paging, row actions, bulk actions) and over
  i18n's catalogue; actions that are absent when the guard refuses them and
  unavailable with a reason; the action dialog; toasts; replies that
  replace or remove a row; badges, alerts, cards, detail lists, tabs; a
  typed context value (`CurrentTheme`).
- **auth**: password plus emailed code, remembered devices, unverified
  sessions for the dashboard, bearer tokens with refresh for the API,
  permissions and groups (`access.Root`, a "Reviewers" group).
- **i18n**: generated labels from four producers, an Arabic locale seeded
  once, translations edited in the app, white-label branding
  (`branding.title`).
- **messages**: auth's emails through `authmessages`, rendered in the
  reader's locale (an Arabic sign-in code subject is seeded), delivered by
  a loop that runs beside the server and drains on shutdown; `seed`
  flushes before it exits.
- **errors**: domain errors with kinds and arguments (`Key1`, `Key2`),
  `Wrap`, public messages on pages and in the API's `{"code","message"}`.
- **cfgx**: mutable settings edited on a page and applied at once (theme
  colours, call-for-papers rules), an sqlc enum as a setting, secrets,
  three commands with their own scope.

Since iteration 3 (people), every auth flow runs here: a speaker portal
with resource scope, staff invitations, recovery, passkeys, an authenticator
app, an OpenID Connect provider (a local one in `internal/devidp`), step-up
before a dangerous action (`auth.Within`), an activity page fed by auth's and
messages' recorders, and partner API keys (`X-API-Key`, created at
`/admin/api-keys`). Browser tests for each are in `e2e/`. What each found is
in [docs/findings.md](docs/findings.md); the next iteration is background
work (a job, templated emails, a second file store).
