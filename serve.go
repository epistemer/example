package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
	"github.com/epistemer/auth/apikey"
	"github.com/epistemer/auth/oidc"
	"github.com/epistemer/auth/passkey"
	"github.com/epistemer/cfgx"
	"github.com/epistemer/handlers"
	"github.com/epistemer/handlers/authguard"
	"github.com/epistemer/handlers/middleware"
	"github.com/epistemer/handlers/openapi"
	"github.com/epistemer/i18n"
	"github.com/epistemer/messages"
	"github.com/epistemer/messages/wire"
	"github.com/epistemer/ui/theme"
	"github.com/sirupsen/logrus"

	"github.com/epistemer/example/internal/admin"
	"github.com/epistemer/example/internal/admin/adminroutes"
	"github.com/epistemer/example/internal/api"
	"github.com/epistemer/example/internal/api/apiroutes"
	"github.com/epistemer/example/internal/confab"
	"github.com/epistemer/example/internal/portal"
	"github.com/epistemer/example/internal/portal/portalroutes"
	"github.com/epistemer/example/internal/settings"
)

// The libraries read the generated settings through their own getter
// interfaces: the compiler checks the schema provides them.
var (
	_ auth.Config      = (*settings.Serve)(nil)
	_ passkey.Config   = (*settings.Serve)(nil)
	_ oidc.Config      = (*settings.Serve)(nil)
	_ theme.Config     = (*settings.Serve)(nil)
	_ i18n.Config      = (*settings.Serve)(nil)
	_ messages.Config  = (*settings.Serve)(nil)
	_ wire.EmailConfig = (*settings.Serve)(nil)
	_ confab.Rules     = (*settings.Serve)(nil)
)

var (
	english = i18n.Locale{Code: "en", NativeName: "English", FlagCode: "gb"}
	arabic  = i18n.Locale{Code: "ar", NativeName: "العربية", FlagCode: "eg", RTL: true}
)

// serve runs the back office until ctx is canceled.
func serve(ctx context.Context, s *settings.Serve, log *logrus.Logger) error {
	db := s.Store().DB() // cfgx's bbolt file: settings, translations, sign-ins

	tr := i18n.New(db, english, s, i18n.WithLogger(slog.Default()))
	if err := tr.Load(); err != nil {
		return err
	}
	if err := seedArabic(tr); err != nil {
		return err
	}

	store, err := confab.Open(ctx, s.DBURL().Reveal())
	if err != nil {
		return err
	}
	defer store.Close()
	files, err := confab.NewFiles(s.StorageFiles())
	if err != nil {
		return err
	}
	if s.PhotosEndpoint() != "" { // speaker photos go to the S3-compatible store
		files.WithPhotos(&confab.S3{
			Endpoint: s.PhotosEndpoint(), Bucket: s.PhotosBucket(), Region: s.PhotosRegion(),
			AccessKey: s.PhotosAccessKey(), SecretKey: s.PhotosSecretKey().Reveal(),
		})
	}

	ac, err := access.New(db, access.WithOwner(store.TalkOwner))
	if err != nil {
		return err
	}
	if _, err := confab.EnsureGroup(ctx, ac, confab.SpeakersGroup, portalroutes.PermPortalTalks, confab.PermTalkEdit); err != nil {
		return err
	}
	th, err := theme.New(adminroutes.Prefix+"/ui/", s)
	if err != nil {
		return err
	}

	var flashOpts []middleware.FlashOption
	if s.AuthCookieInsecure() { // plain HTTP in development, as auth's cookies
		flashOpts = append(flashOpts, middleware.FlashInsecure())
	}
	h := &admin.H{Store: store, Files: files, Access: ac, Theme: th, Tr: tr, Settings: s, Flash: middleware.NewFlash(flashOpts...)}

	pushOpt, err := pushTransport(s)
	if err != nil {
		return err
	}
	m, sender, closeOutbox, err := openMessages(s, mailLinks(s.ServerPublicURL().String()), store.UserLocale, tr, slog.Default(), pushOpt, messages.WithRecorder(confab.MessageActivity{S: store}))
	if err != nil {
		return err
	}
	defer closeOutbox() // after Run has drained: deferred calls run last-in first-out
	store.SetMailer(m)  // talk reminders and the call for papers' notice
	wake := make(chan struct{}, 1)
	h.Wake = wake

	pk, err := passkey.New(s)
	if err != nil {
		return err
	}
	idp, err := oidc.New(s)
	if err != nil {
		return err
	}
	a, err := auth.New(db, s, confab.Directory{S: store}, sender,
		// A passkey signs in alone; the password and the provider are the
		// other first proofs.
		auth.WithMethods(pk, idp),
		auth.WithFirst(auth.MethodPassword, auth.MethodPasskey, "oidc_"+s.AuthOIDCProvider()),
		// Staff may sign in with the password alone to read the dashboard;
		// everything else needs the emailed code too, unless the browser is
		// a remembered device.
		auth.WithPolicy(func(_ context.Context, u auth.User) auth.Policy {
			if _, speaker := confab.SpeakerOf(u.ID); speaker {
				// Speakers edit their own talks only: every sign-in needs
				// the emailed code, unless the device is remembered.
				return auth.Policy{TrustDevices: true}
			}
			return auth.Policy{AllowUnverified: true, TrustDevices: true}
		}),
		auth.WithReject(h.ErrorPage),
		// Every decision auth makes, for the activity page.
		auth.WithRecorder(confab.AuthActivity{S: store}),
	)
	if err != nil {
		return err
	}
	guard := capWithin(authguard.New(a, ac), s.SecurityStepUpWindow())
	// The JSON API's guard also admits a partner key in X-API-Key (F56): auth's
	// store, handlers' guard. The pages' guard never sees a key.
	keys, err := apikey.New(db, apikey.WithPrefix("cfk"))
	if err != nil {
		return err
	}
	apiGuard := api.OwnerGuard{
		Guard: authguard.New(a, ac, authguard.WithAPIKeys(keys, api.KeyHeader)),
		Keys:  keys, Users: confab.Directory{S: store}, Header: api.KeyHeader,
	}
	h.Auth, h.Guard, h.Keys = a, guard, keys
	if err := h.Check(); err != nil {
		return err
	}

	mux := http.NewServeMux()
	adminroutes.Register(mux, h, guard,
		handlers.WithErrors(h.ErrorPage),
		handlers.WithMiddleware(h.Middleware),
	)

	// The speakers' portal: its own routes package and mux, behind the same
	// auth and flash. The permission opens it, the store scopes it.
	ph := &portal.H{Store: store, Auth: a, Access: ac, Guard: guard, Theme: th, Tr: tr, Rules: s, Flash: h.Flash}
	portalMux := http.NewServeMux()
	portalroutes.Register(portalMux, ph, guard,
		handlers.WithErrors(ph.ErrorPage),
		handlers.WithMiddleware(ph.Middleware),
	)

	// The JSON API: its own mux and the bearer carrier, so a cookie never
	// reaches it and a token never reaches the admin.
	spec, err := api.GetSpec()
	if err != nil {
		return err
	}
	apiMux := http.NewServeMux()
	apiSrv := &api.Server{Auth: a, Store: store, Files: files}
	apiroutes.Mount(apiMux, apiGuard, spec, func(rt *openapi.Router) {
		api.HandlerWithOptions(
			api.NewStrictHandlerWithOptions(apiSrv, nil, api.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  rt.RequestError,
				ResponseErrorHandlerFunc: rt.WriteError,
			}),
			api.StdHTTPServerOptions{BaseURL: apiroutes.Prefix, BaseRouter: rt, ErrorHandlerFunc: rt.RequestError},
		)
	})
	h.Routes = handlers.NewTable(adminroutes.Routes, apiroutes.Routes)
	h.Palette = h.NewPalette()

	// The cookie-carried sites refuse an unsafe request another origin sent
	// (Sec-Fetch-Site, then Origin), beside SameSite=Lax on every cookie. The
	// API is out of it: it takes no ambient credentials, and a partner's
	// request has neither header.
	cop := http.NewCrossOriginProtection()
	root := http.NewServeMux()
	root.Handle(apiroutes.Prefix+"/", a.Load(auth.Bearer())(apiMux))
	root.Handle(adminroutes.Prefix+"/", cop.Handler(h.Flash.Middleware(a.Load(auth.Cookie())(mux))))
	root.Handle(portalroutes.Prefix+"/", cop.Handler(h.Flash.Middleware(a.Load(auth.Cookie())(portalMux))))
	root.Handle(adminroutes.Prefix+"/ui/", th)
	root.Handle(adminroutes.Prefix+"/assets/passkey/", admin.PasskeyScript())
	root.Handle(adminroutes.Prefix+"/assets/", admin.Assets())
	root.Handle("GET /{$}", http.RedirectHandler(adminroutes.Dashboard().URL(), http.StatusSeeOther))

	var wg sync.WaitGroup
	defer wg.Wait()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// The delivery loop has its own context, cancelled only after the HTTP
	// server has drained: a code sent by a request that is still completing
	// is queued before the loop stops (findings F43).
	runCtx, stopRun := context.WithCancel(context.WithoutCancel(ctx))
	defer stopRun()
	wg.Go(func() {
		if err := m.Run(runCtx); err != nil {
			log.WithError(err).Error("messages run")
		}
	})
	// The jobs: the call for papers closing at its date (I4). They stop with
	// the server's context; a job cut off is claimed again when its lease
	// ends.
	jobs := &confab.JobRunner{Store: store, Handlers: store.CFPHandlers(cfpControl{s}, time.Now), Log: slog.Default(), Wake: wake}
	wg.Go(func() {
		if err := jobs.Run(ctx); err != nil {
			log.WithError(err).Error("jobs run")
		}
	})
	wg.Go(func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			if err := a.Sweep(ctx); err != nil && ctx.Err() == nil {
				log.WithError(err).Error("auth sweep")
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	})

	ln, err := net.Listen("tcp", s.ServerAddr())
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: tr.Middleware()(root), ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	log.WithField("addr", ln.Addr().String()).Info("listening")
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	log.Info("shutting down")
	// Stop the HTTP server first so in-flight requests finish queuing
	// messages, then stop the loop, which drains what is in flight.
	sctx, done := context.WithTimeout(context.Background(), s.ServerShutdownTimeout())
	defer done()
	err = srv.Shutdown(sctx)
	stopRun()
	return err
}

// seedArabic creates the Arabic locale once, with a few translations, so
// the app shows right-to-left pages. Later edits are people's: they're
// never written again.
func seedArabic(tr *i18n.Translator) error {
	switch err := tr.CreateLocale(arabic); {
	case errors.Is(err, i18n.ErrLocaleExists):
		return nil
	case err != nil:
		return err
	}
	for k, v := range map[string]string{
		"branding.title":                     "كونفاب",
		"messages.auth.sign_in_code.subject": "رمز تسجيل الدخول الخاص بك",
		"messages.auth.sign_in_code.text":    "رمز تسجيل الدخول الخاص بك هو %s.",
		"route.dashboard":                    "لوحة التحكم",
		"route.events":                       "الفعاليات",
		"route.talks":                        "المحاضرات",
		"route.speakers":                     "المتحدثون",
		"route.settings":                     "الإعدادات",
		"route.translations":                 "الترجمات",
		"page.nav.programme":                 "البرنامج",
		"page.nav.admin":                     "الإدارة",
		"page.nav.sign_out":                  "تسجيل الخروج",
		"page.dashboard.welcome":             "مرحبًا بعودتك",
		"enum.talk_state.accepted":           "مقبولة",
	} {
		if err := tr.Set(arabic.Code, k, v); err != nil {
			return err
		}
	}
	return nil
}

// cfpControl is what the call for papers' jobs reach in the settings.
type cfpControl struct{ s *settings.Serve }

func (c cfpControl) CFPClosesAt() time.Time { return c.s.CFPClosesAt() }

// CloseCFP refuses new talks. Settings are this process's own (cfgx's store
// is per instance), so with several replicas the one that ran the job is
// the one that closes: findings F59.
func (c cfpControl) CloseCFP(ctx context.Context) error {
	return c.s.Update(ctx, func(u *settings.Update) error {
		u.SetCFPClosed(true)
		return nil
	}, cfgx.By("job"))
}
