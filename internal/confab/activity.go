package confab

import (
	"context"
	"log/slog"
	"time"

	"github.com/epistemer/auth"
	"github.com/epistemer/messages"

	"github.com/epistemer/example/internal/models"
)

// The activity page's two feeds (neozp roadmap I3, part C): auth's Recorder,
// for every decision auth makes, and messages' Recorder, for the terminal
// state of every message. Both write the activity table. Neither event holds
// a secret, and messages' address is left out: only the kind, the channel,
// the state and the fixed reason.

const recordTimeout = 5 * time.Second

// AuthActivity is auth's Recorder.
type AuthActivity struct{ S *Store }

var _ auth.Recorder = AuthActivity{}

func (a AuthActivity) Record(ctx context.Context, e auth.Event) {
	// The request may end first (a sign-out redirect), but the row must land.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	addr := ""
	if e.Client.Addr.IsValid() {
		addr = e.Client.Addr.String()
	}
	// An invitee who has set a password, or signed in, has accepted: the
	// invitation can no longer be withdrawn (F76). Only staff rows have the
	// flag; the update touches none for anyone else.
	if (e.Kind == "password.set" || e.Kind == "session.created") && e.User != "" {
		if err := a.S.SetStaffPending(ctx, models.SetStaffPendingParams{ID: string(e.User), Pending: false}); err != nil {
			slog.ErrorContext(ctx, "staff: invitation not marked accepted", "user", e.User, "err", err)
		}
	}
	if err := a.S.RecordActivity(ctx, models.RecordActivityParams{
		At: e.At, Source: "auth", Kind: e.Kind, Subject: string(e.User), Method: e.Method, Reason: e.Reason, Addr: addr,
	}); err != nil {
		slog.ErrorContext(ctx, "activity: auth event not recorded", "kind", e.Kind, "err", err)
	}
}

// MessageActivity is messages' Recorder.
type MessageActivity struct{ S *Store }

var _ messages.Recorder = MessageActivity{}

func (m MessageActivity) Record(ctx context.Context, e messages.Event) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	// A push service that says a subscription is gone has it removed
	// (messages' guide: Removing dead subscriptions through Recorder).
	if e.Channel == messages.Push && e.Reason == messages.ReasonUndeliverable {
		if err := m.S.DropSubscription(ctx, e.Address); err != nil {
			slog.ErrorContext(ctx, "push: dead subscription not removed", "err", err)
		}
	}
	// For whom the message is (messages' WithSubject, F58): authmessages tags
	// its own with the user id, and the reminders tag the speaker's; a message
	// with no tag shows its own id.
	subject := e.Subject
	if subject == "" {
		subject = string(e.ID)
	}
	if err := m.S.RecordActivity(ctx, models.RecordActivityParams{
		At: e.At, Source: "messages", Kind: e.Kind + "." + string(e.State), Subject: subject, Method: e.Channel.String(), Reason: e.Reason,
	}); err != nil {
		slog.ErrorContext(ctx, "activity: message event not recorded", "kind", e.Kind, "err", err)
	}
}
