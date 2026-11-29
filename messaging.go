package main

import (
	"log/slog"

	"github.com/epistemer/auth"
	"github.com/epistemer/i18n"
	"github.com/epistemer/messages"
	"github.com/epistemer/messages/authmessages"
	"github.com/epistemer/messages/wire"

	"github.com/epistemer/example/internal/admin"
)

// messagingConfig is what openMessages reads: messages's own settings, the
// email transport's, and where the store file lives.
type messagingConfig interface {
	messages.Config
	messages.OutboxConfig
	wire.EmailConfig
}

// openMessages opens the outbox, its own bbolt file (messages.outbox), so a
// Send never runs inside one of the store's transactions,
// and returns the delivery loop with auth's Sender on top of it. Confab has
// no recovery or invitation routes yet, so Links is empty. close closes the
// outbox file; call it after Run returns or Flush.
func openMessages(cfg messagingConfig, tr *i18n.Translator, log *slog.Logger) (m *messages.Messages, sender auth.Sender, close func() error, err error) {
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
	m, err = messages.New(db, cfg, tr,
		messages.WithTransport(messages.Email, email),
		messages.WithLogger(log),
	)
	if err != nil {
		return nil, nil, nil, err
	}
	sender, err = authmessages.New(m, authmessages.Links{}, authmessages.WithTitle(admin.L10nBrand))
	if err != nil {
		return nil, nil, nil, err
	}
	return m, sender, db.Close, nil
}
