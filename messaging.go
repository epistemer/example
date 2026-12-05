package main

import (
	"context"
	"log/slog"
	"net/url"

	"github.com/epistemer/auth"
	"github.com/epistemer/i18n"
	"github.com/epistemer/messages"
	"github.com/epistemer/messages/authmessages"
	"github.com/epistemer/messages/webpush"
	"github.com/epistemer/messages/wire"

	"github.com/epistemer/example/internal/admin"
	"github.com/epistemer/example/internal/admin/adminroutes"
)

// messagingConfig is what openMessages reads: messages's own settings, the
// email transport's, and where the store file lives.
type messagingConfig interface {
	messages.Config
	messages.OutboxConfig
	wire.EmailConfig
}

// pushTransport is the Web Push transport: only serve sends push, so only
// serve asks for the VAPID keys (messages A6, F77): seed and the tests
// open the outbox without them.
func pushTransport(cfg webpush.Config) (messages.Option, error) {
	push, err := webpush.New(cfg)
	if err != nil {
		return nil, err
	}
	return messages.WithTransport(messages.Push, push), nil
}

// openMessages opens the outbox, its own bbolt file (messages.outbox), so a
// Send never runs inside one of the store's transactions,
// and returns the delivery loop with auth's Sender on top of it. links builds the
// URLs of the recovery and invitation messages, and locale (nil for none)
// looks up the language of a user's mail. close closes the
// outbox file; call it after Run returns or Flush.
func openMessages(cfg messagingConfig, links authmessages.Links, locale authmessages.Locale, tr *i18n.Translator, log *slog.Logger, opts ...messages.Option) (m *messages.Messages, sender auth.Sender, close func() error, err error) {
	db, err := messages.OpenOutbox(cfg)
	if err != nil {
		return nil, nil, nil, err
	}
	defer func() {
		if err != nil {
			db.Close()
		}
	}()
	email, err := wire.NewEmailTransport(cfg, log)
	if err != nil {
		return nil, nil, nil, err
	}
	m, err = messages.New(db, cfg, tr, append([]messages.Option{
		messages.WithTransport(messages.Email, email),
		messages.WithLogger(log),
	}, opts...)...)
	if err != nil {
		return nil, nil, nil, err
	}
	amOpts := []authmessages.Option{authmessages.WithTitle(admin.L10nBrand)}
	if locale != nil {
		amOpts = append(amOpts, authmessages.WithLocale(locale))
	}
	sender, err = authmessages.New(m, links, amOpts...)
	if err != nil {
		return nil, nil, nil, err
	}
	return m, sender, db.Close, nil
}

// mailLinks are the URLs the recovery and invitation mails carry: pages of
// the admin whose GET writes nothing (a mail scanner fetches it) and whose
// POST button does the work. base is where people reach the app.
func mailLinks(base string) authmessages.Links {
	link := func(l interface{ URL() string }, token string) (string, error) {
		u, err := url.Parse(base)
		if err != nil {
			return "", err
		}
		u = u.JoinPath(l.URL())
		u.RawQuery = url.Values{"token": {token}}.Encode()
		return u.String(), nil
	}
	return authmessages.Links{
		Recovery: func(_ context.Context, token string) (string, error) {
			return link(adminroutes.RecoverLink(), token)
		},
		Invitation: func(_ context.Context, token string) (string, error) {
			return link(adminroutes.Accept(), token)
		},
	}
}
