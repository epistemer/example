package confab

import (
	"context"
	"fmt"
	"time"

	"github.com/epistemer/errors"
	"github.com/epistemer/i18n"
	"github.com/epistemer/messages"
	"github.com/jackc/pgx/v5"

	"github.com/epistemer/example/internal/ids"
	"github.com/epistemer/example/internal/models"
)

// Reminders (neozp roadmap I4): mail that waits for a date. A talk's
// reminder is handed to the outbox when the talk is accepted, to be sent a
// week before the event (NotBefore) and not after it (NotAfter), and
// cancelled if the talk stops being accepted. The call for papers' closing
// notice is sent by a job. The `reminder` table remembers the message ids.

// Mailer is the part of messages the store uses.
type Mailer interface {
	Send(ctx context.Context, to messages.Recipient, msg messages.Message) (messages.ID, error)
	Cancel(ctx context.Context, id messages.ID) error
}

// SetMailer lets the store send reminders; without one it sends none.
func (s *Store) SetMailer(m Mailer) { s.mail = m }

var (
	L10nBrand = i18n.Key("branding.title", "Confab")

	L10nTalkReminderSubject = i18n.Key("mail.talk_reminder.subject", "Your talk at %s is coming up")
	L10nTalkReminderText    = i18n.Key("mail.talk_reminder.text", "Hello %s, your talk %q at %s starts on %s. We look forward to it.")
	L10nCFPClosingSubject   = i18n.Key("mail.cfp_closing.subject", "The call for papers closes on %s")
	L10nCFPClosingText      = i18n.Key("mail.cfp_closing.text", "Hello %s, the call for papers closes on %s. You have %d talk(s) still waiting for a decision: you can change them until then.")
)

type TalkReminderData struct {
	Speaker, Talk, Event string
	Starts               time.Time
}

type CFPClosingData struct {
	Speaker string
	Talks   int
	Closes  time.Time
}

var TalkReminder = messages.Declare(messages.Spec[TalkReminderData]{
	Key:      "confab.talk_reminder",
	Channels: messages.Email,
	Subject:  func(ctx context.Context, d TalkReminderData) string { return L10nTalkReminderSubject.T(ctx, d.Event) },
	Text: func(ctx context.Context, d TalkReminderData) string {
		return L10nTalkReminderText.T(ctx, d.Speaker, d.Talk, d.Event, day(d.Starts))
	},
	HTML: func(ctx context.Context, d TalkReminderData) messages.Renderer {
		return messages.EmailLayout(L10nBrand, L10nTalkReminderSubject.T(ctx, d.Event),
			L10nTalkReminderText.T(ctx, d.Speaker, d.Talk, d.Event, day(d.Starts)), "")
	},
})

var CFPClosing = messages.Declare(messages.Spec[CFPClosingData]{
	Key:      "confab.cfp_closing",
	Channels: messages.Email,
	Subject: func(ctx context.Context, d CFPClosingData) string {
		return L10nCFPClosingSubject.T(ctx, moment(d.Closes))
	},
	Text: func(ctx context.Context, d CFPClosingData) string {
		return L10nCFPClosingText.T(ctx, d.Speaker, moment(d.Closes), d.Talks)
	},
	HTML: func(ctx context.Context, d CFPClosingData) messages.Renderer {
		return messages.EmailLayout(L10nBrand, L10nCFPClosingSubject.T(ctx, moment(d.Closes)),
			L10nCFPClosingText.T(ctx, d.Speaker, moment(d.Closes), d.Talks), "")
	},
})

func day(t time.Time) string { return t.UTC().Format("2006-01-02") }

// moment is a time to the minute and the zone (UTC): the call for papers
// closes at an instant, and a bare date would put it on the wrong day for
// whoever isn't in UTC.
func moment(t time.Time) string { return t.UTC().Format("2006-01-02 15:04 UTC") }

const (
	kindTalk = "talk_reminder"
	kindCFP  = "cfp_closing"
	// leadTime is how long before an event its speakers are reminded.
	leadTime = 7 * 24 * time.Hour
)

// SyncTalkReminders makes the reminders match the talks' new state: an
// accepted or scheduled talk has one, any other doesn't.
func (s *Store) SyncTalkReminders(ctx context.Context, talks []int64, state models.TalkState) error {
	if s.mail == nil {
		return nil
	}
	wanted := state == models.TalkStateAccepted || state == models.TalkStateScheduled
	for _, id := range talks {
		if wanted {
			if err := s.remind(ctx, id); err != nil {
				return err
			}
			continue
		}
		if err := s.withdraw(ctx, kindTalk, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) remind(ctx context.Context, talk int64) error {
	var have bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM reminder WHERE kind = $1 AND ref = $2)`, kindTalk, talk).Scan(&have); err != nil || have {
		return err
	}
	t, err := s.Talk(ctx, ids.TalkID(talk))
	if err != nil {
		return err
	}
	e, err := s.Event(ctx, ids.EventID(t.EventID))
	if err != nil {
		return err
	}
	sp, err := s.Speaker(ctx, ids.SpeakerID(t.SpeakerID))
	if err != nil {
		return err
	}
	now := time.Now()
	end := e.EndsOn.UTC().Add(24 * time.Hour)
	if !end.After(now) {
		return nil // the event is over: nothing to remind of
	}
	msg := TalkReminder.With(TalkReminderData{Speaker: sp.Name, Talk: t.Title, Event: e.Name, Starts: e.StartsOn}).NotAfter(end).WithSubject(string(SpeakerUserID(ids.SpeakerID(sp.ID))))
	if at := e.StartsOn.UTC().Add(-leadTime).Add(9 * time.Hour); at.After(now) {
		msg = msg.NotBefore(at)
	}
	id, err := s.mail.Send(ctx, messages.Recipient{Channel: messages.Email, Address: sp.Email, Name: sp.Name, Locale: sp.Locale}, msg)
	if err != nil {
		return fmt.Errorf("remind of talk %d: %w", talk, err)
	}
	tag, err := s.pool.Exec(ctx, `INSERT INTO reminder (kind, ref, message_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, kindTalk, talk, string(id))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		// A concurrent sync queued one first (a double click on Accept): ours
		// is the duplicate, and nothing else would ever cancel it.
		_ = s.mail.Cancel(ctx, id)
	}
	return nil
}

// withdraw cancels a reminder that hasn't gone out and forgets it. A
// message already sent or claimed can't be cancelled: that is no error, and
// the record goes. Any other failure keeps the record, so the next sync
// cancels it: a rejected talk must not get "we look forward to it".
func (s *Store) withdraw(ctx context.Context, kind string, ref int64) error {
	var id string
	err := s.pool.QueryRow(ctx, `SELECT message_id FROM reminder WHERE kind = $1 AND ref = $2`, kind, ref).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // none
	}
	if err != nil {
		return err
	}
	if err := s.mail.Cancel(ctx, messages.ID(id)); err != nil &&
		!errors.Is(err, messages.ErrNotQueued) && !errors.Is(err, messages.ErrNotFound) {
		return err
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM reminder WHERE kind = $1 AND ref = $2 AND message_id = $3`, kind, ref, id)
	return err
}

// RemindCFPClosing mails every speaker with a talk still waiting for a
// decision that the call for papers closes at closes. Repeating it mails
// nobody twice.
func (s *Store) RemindCFPClosing(ctx context.Context, closes time.Time) (int, error) {
	if s.mail == nil {
		return 0, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT sp.id, sp.name, sp.email, sp.locale, count(*)
		  FROM talk t JOIN speaker sp ON sp.id = t.speaker_id
		 WHERE t.state = 'submitted'
		   AND NOT EXISTS (SELECT 1 FROM reminder r WHERE r.kind = $1 AND r.ref = sp.id)
		 GROUP BY sp.id ORDER BY sp.id`, kindCFP)
	if err != nil {
		return 0, err
	}
	type who struct {
		id          int64
		name, email string
		locale      string
		talks       int
	}
	var todo []who
	for rows.Next() {
		var w who
		if err := rows.Scan(&w.id, &w.name, &w.email, &w.locale, &w.talks); err != nil {
			rows.Close()
			return 0, err
		}
		todo = append(todo, w)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	n := 0
	var failed []error
	for _, w := range todo {
		id, err := s.mail.Send(ctx, messages.Recipient{Channel: messages.Email, Address: w.email, Name: w.name, Locale: w.locale},
			CFPClosing.With(CFPClosingData{Speaker: w.name, Talks: w.talks, Closes: closes}).NotAfter(closes).WithSubject(string(SpeakerUserID(ids.SpeakerID(w.id)))))
		if err != nil {
			// One speaker's bad address must not hold back the others: the
			// retry reaches whoever has no reminder yet.
			failed = append(failed, fmt.Errorf("remind speaker %d: %w", w.id, err))
			continue
		}
		// A crash between the send and this insert sends the notice again
		// on the retry: at-least-once, noted in findings.
		if _, err := s.pool.Exec(ctx, `INSERT INTO reminder (kind, ref, message_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, kindCFP, w.id, string(id)); err != nil {
			return n, err
		}
		n++
	}
	return n, errors.Join(failed...)
}

// ResetCFPReminders forgets the closing notices (and cancels those still
// waiting), for when the closing date moves.
func (s *Store) ResetCFPReminders(ctx context.Context) error {
	if s.mail == nil {
		return nil
	}
	rows, err := s.pool.Query(ctx, `SELECT ref FROM reminder WHERE kind = $1`, kindCFP)
	if err != nil {
		return err
	}
	var refs []int64
	for rows.Next() {
		var r int64
		if err := rows.Scan(&r); err != nil {
			rows.Close()
			return err
		}
		refs = append(refs, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range refs {
		if err := s.withdraw(ctx, kindCFP, r); err != nil {
			return err
		}
	}
	return nil
}

// The closing job's names.
const (
	JobCFPClose  = "cfp.close"
	JobCFPRemind = "cfp.remind"
	jobCFPKey    = "cfp"
	// remindBefore is how long before the closing the speakers are told.
	remindBefore = 72 * time.Hour
)

// CFPControl is what the call for papers' jobs reach: the setting the
// organiser changes, and closing the call.
type CFPControl interface {
	CFPClosesAt() time.Time
	CloseCFP(ctx context.Context) error
}

// ScheduleCFP (re)plans the closing for the date in the setting: the
// closing, and the reminder three days before it. A zero date withdraws
// both. The reminders already queued for the old date are forgotten, but only
// when the date has moved: the settings page calls this on every save, and a
// save that leaves the date alone must neither re-arm a reminder that was
// sent nor forget the notices it queued.
func (s *Store) ScheduleCFP(ctx context.Context, closes time.Time) error {
	closes = closes.Truncate(time.Microsecond) // what the job table keeps
	cur, err := s.JobOf(ctx, JobCFPClose, jobCFPKey)
	switch {
	case err == nil && !closes.IsZero() && cur.State != "failed" && cur.RunAt.Equal(closes):
		return nil // the same date, already planned
	case errors.Is(err, ErrNotFound) && closes.IsZero():
		return nil // no date, nothing planned
	case err != nil && !errors.Is(err, ErrNotFound):
		return err
	}
	if err := s.ResetCFPReminders(ctx); err != nil {
		return err
	}
	if closes.IsZero() {
		if err := s.Unschedule(ctx, JobCFPClose, jobCFPKey); err != nil {
			return err
		}
		return s.Unschedule(ctx, JobCFPRemind, jobCFPKey)
	}
	// A job being run now is left alone (Schedule says so with false): its
	// handler sees the new date and asks to be run again at it (Moved).
	if _, err := s.Schedule(ctx, JobCFPClose, jobCFPKey, closes); err != nil {
		return err
	}
	if _, err := s.Schedule(ctx, JobCFPRemind, jobCFPKey, closes.Add(-remindBefore)); err != nil {
		return err
	}
	return nil
}

// CFPHandlers are the two jobs. Both are safe to repeat: closing an
// already closed call changes nothing, and the reminder skips whoever
// already has one.
func (s *Store) CFPHandlers(c CFPControl, now func() time.Time) map[string]JobHandler {
	return map[string]JobHandler{
		JobCFPClose: func(ctx context.Context, j Job) error {
			// The date may have moved after the job was claimed: a later one
			// means run again then (Schedule skipped this job while it ran).
			at := c.CFPClosesAt()
			switch {
			case at.IsZero():
				return nil
			case at.After(now()):
				return Moved{At: at}
			}
			return c.CloseCFP(ctx)
		},
		JobCFPRemind: func(ctx context.Context, j Job) error {
			at := c.CFPClosesAt()
			if at.IsZero() || !at.After(now()) {
				return nil
			}
			if due := at.Add(-remindBefore); due.After(now()) {
				return Moved{At: due} // the closing moved later since this was planned
			}
			_, err := s.RemindCFPClosing(ctx, at)
			return err
		},
	}
}
