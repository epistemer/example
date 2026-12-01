// Package schema declares confab's settings. After a change, run
// go generate ./... to update the generated code, the example config,
// its JSON Schema and docs/CONFIG.md.
package schema

import (
	"time"

	"github.com/epistemer/auth/authschema"
	"github.com/epistemer/cfgx/dsl"
	"github.com/epistemer/i18n/i18nschema"
	"github.com/epistemer/messages"
	"github.com/epistemer/messages/messagesschema"
	"github.com/epistemer/ui/theme/themeschema"

	"github.com/epistemer/example/internal/models"
)

var Log = dsl.Group("log", "Logging",
	dsl.Enum("level", "Minimum log level", "debug", "info", "warn", "error").Default("info"),
	dsl.Enum("format", "Output format", "text", "json").Default("text"),
)

var Server = dsl.Group("server", "HTTP server",
	dsl.String("addr", "Address to listen on").Default("localhost:8080"),
	dsl.URL("public_url", "Address people reach the app at").Default("http://localhost:8080"),
	dsl.Duration("shutdown_timeout", "How long to wait for requests to finish when stopping").Default(10*time.Second),
)

var bolt = dsl.Path("bolt", "Store file: settings, translations and sign-ins").Default("confab.db")

var Storage = dsl.Group("storage", "Storage",
	bolt,
	dsl.Path("files", "Directory of uploaded files").Default("files"),
	dsl.ByteSize("max_slide_size", "Largest slide file a speaker may attach").Default(20<<20).Range(1<<20, 100<<20),
)

// Photos is where speaker photos live: on disk when endpoint is empty, else
// in an S3-compatible bucket (path-style, so MinIO and the like work).
var (
	photoEndpoint  = dsl.String("endpoint", "S3-compatible endpoint, such as https://s3.example.org; empty keeps photos on disk")
	photoAccessKey = dsl.String("access_key", "Access key id")
	photoSecretKey = dsl.Secret("secret_key", "Secret access key")
)

// The three belong together: a bucket without its keys, or keys without a
// bucket, is a mistake worth refusing when the program starts.
var Photos = dsl.Group("photos", "Speaker photo store",
	photoEndpoint,
	dsl.String("bucket", "Bucket name").Default("confab-photos"),
	dsl.String("region", "Region the requests are signed for").Default("us-east-1"),
	photoAccessKey,
	photoSecretKey,
).Rules(dsl.AllOrNone(photoEndpoint, photoAccessKey, photoSecretKey))

var DB = dsl.Group("db", "Database",
	dsl.Secret("url", "PostgreSQL connection URL").Required(),
).GoName("DB")

// The library groups: each pins its own names, so the generated settings
// satisfy auth.Config, theme.Config, i18n.Config, messages.Config and
// wire.EmailConfig.
var (
	Auth     = authschema.Group(authschema.Passkey(), authschema.OIDC())
	Theme    = themeschema.Group()
	I18n     = i18nschema.Group()
	Messages = messagesschema.GroupWith(messagesschema.Defaults{
		Transport:   messages.EmailTransportDir,
		FromAddress: "confab@confab.example",
		FromName:    "Confab",
	}, messagesschema.DirAt("outbox"), messagesschema.SMTP(), messagesschema.WebPush())
)

// CFP is the call for papers: settings an organiser changes in the running
// app (Mutable), on the settings page.
var CFP = dsl.Group("cfp", "Call for papers",
	dsl.Bool("closed", "Refuse new talks").Mutable(),
	dsl.Text[time.Time]("closes_at", "When the call for papers closes by itself (empty: never)", time.Time{}).Mutable(),
	dsl.Int("max_talks", "Talks a speaker may give at one event").Default(3).Range(1, 10).Mutable(),
	dsl.Enum("default_level", "Level a new talk starts at",
		models.TalkLevelBeginner, models.TalkLevelIntermediate, models.TalkLevelAdvanced).
		Default(models.TalkLevelBeginner).Mutable(),
	dsl.Duration("default_duration", "Length a new talk starts at").Default(30*time.Minute).Range(5*time.Minute, 4*time.Hour).Mutable(),
).GoName("CFP")

// Security holds the one setting step-up reads.
var Security = dsl.Group("security", "Security",
	dsl.Duration("step_up_window", "How long a proof of the second factor stays fresh for dangerous actions").
		Default(5*time.Minute).Range(time.Second, time.Hour),
)

// Demo seeds an organiser who holds every permission.
var Demo = dsl.Group("demo", "Demo data",
	dsl.String("email", "Organiser's email address").Default("ada@confab.example"),
	dsl.String("name", "Organiser's name").Default("Ada Organiser"),
	dsl.Secret("password", "Organiser's password").Required(),
)

var App = dsl.App("confab", "Confab, a conference organiser's back office",
	Log, Server, Storage, Photos, DB, Auth, Security, Theme, I18n, Messages, CFP, Demo).
	ConfigFile("confab", ".").
	Global(Log).
	Store(bolt).
	Labels()

var (
	Serve   = dsl.Command("Serve").Uses(Server, Storage, Photos, DB, Auth, Security, Theme, I18n, Messages, CFP)
	Migrate = dsl.Command("Migrate").Uses(DB)
	Seed    = dsl.Command("Seed").Uses(Storage, DB, Auth, Messages, Demo).WithStore()
)
