package confab

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/epistemer/errors"
	"github.com/epistemer/i18n"
	"github.com/epistemer/messages"
)

// Web Push (neozp roadmap I5): staff who subscribe a browser are told when a
// talk is submitted. messages/webpush delivers; the table push_subscription
// keeps each browser's W3C PushSubscription JSON, which is the push
// recipient's address, and messages' Recorder removes one the push service
// says is gone (a 404 or 410).

var (
	L10nNewTalkSubject = i18n.Key("push.new_talk.subject", "New talk: %s")
	L10nNewTalkText    = i18n.Key("push.new_talk.text", "%s submitted a talk to %s.")

	ErrBadSubscription = errors.Key("errors.confab.bad_subscription", "that isn't a push subscription", errors.Invalid)
)

// NewTalkData is what the notification says; Path is where it opens.
type NewTalkData struct {
	Talk, Speaker, Event string
	Path                 string
}

var NewTalkPush = messages.Declare(messages.Spec[NewTalkData]{
	Key:      "confab.new_talk",
	Channels: messages.Push,
	Subject:  func(ctx context.Context, d NewTalkData) string { return L10nNewTalkSubject.T(ctx, d.Talk) },
	Text:     func(ctx context.Context, d NewTalkData) string { return L10nNewTalkText.T(ctx, d.Speaker, d.Event) },
	Data:     func(_ context.Context, d NewTalkData) map[string]string { return map[string]string{"path": d.Path} },
})

// subscription is the part of a PushSubscription the store checks.
type subscription struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256DH string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// Subscribe keeps a browser's subscription for a user; the same endpoint
// again replaces it (the browser rotated its keys).
func (s *Store) Subscribe(ctx context.Context, user string, raw []byte) error {
	var sub subscription
	if err := json.Unmarshal(raw, &sub); err != nil || sub.Endpoint == "" || sub.Keys.P256DH == "" || sub.Keys.Auth == "" {
		return ErrBadSubscription
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO push_subscription (user_id, endpoint, subscription) VALUES ($1, $2, $3)
		ON CONFLICT (endpoint) DO UPDATE SET user_id = EXCLUDED.user_id, subscription = EXCLUDED.subscription`,
		user, sub.Endpoint, string(raw))
	return err
}

// Unsubscribe removes a user's subscription for an endpoint.
func (s *Store) Unsubscribe(ctx context.Context, user, endpoint string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM push_subscription WHERE user_id = $1 AND endpoint = $2`, user, endpoint)
	return err
}

// Subscribed says whether a user has a browser subscribed.
func (s *Store) Subscribed(ctx context.Context, user string) (bool, error) {
	var have bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM push_subscription WHERE user_id = $1)`, user).Scan(&have)
	return have, err
}

// DropSubscription removes the subscription whose address (its JSON) the
// push service refused for good.
func (s *Store) DropSubscription(ctx context.Context, address string) error {
	var sub subscription
	if json.Unmarshal([]byte(address), &sub) != nil || sub.Endpoint == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM push_subscription WHERE endpoint = $1`, sub.Endpoint)
	return err
}

// notifyNewTalk tells every subscribed browser about a talk that was just
// submitted. A failure to queue a notification never fails the save: the
// talk is saved, and a push is only a nudge.
func (s *Store) notifyNewTalk(ctx context.Context, talk int64) {
	if s.mail == nil {
		return
	}
	rows, err := s.pool.Query(ctx, `SELECT subscription FROM push_subscription`)
	if err != nil {
		slog.ErrorContext(ctx, "push: subscriptions not read", "err", err)
		return
	}
	var subs []string
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err == nil {
			subs = append(subs, raw)
		}
	}
	rows.Close()
	if len(subs) == 0 {
		return
	}
	var d NewTalkData
	err = s.pool.QueryRow(ctx, `SELECT t.title, sp.name, e.name FROM talk t JOIN speaker sp ON sp.id = t.speaker_id JOIN event e ON e.id = t.event_id WHERE t.id = $1`, talk).
		Scan(&d.Talk, &d.Speaker, &d.Event)
	if err != nil {
		slog.ErrorContext(ctx, "push: talk not read", "talk", talk, "err", err)
		return
	}
	d.Path = fmt.Sprintf("/admin/talks/%d", talk)
	msg := NewTalkPush.With(d)
	for _, raw := range subs {
		if _, err := s.mail.Send(ctx, messages.Recipient{Channel: messages.Push, Address: raw}, msg); err != nil {
			slog.ErrorContext(ctx, "push: not queued", "talk", talk, "err", err)
		}
	}
}
