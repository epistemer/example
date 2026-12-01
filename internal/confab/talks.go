package confab

import (
	"context"
	"time"

	"github.com/epistemer/errors"
	"github.com/epistemer/i18n"
	"github.com/epistemer/models/listing"
	"github.com/jackc/pgx/v5"

	"github.com/epistemer/example/internal/ids"
	"github.com/epistemer/example/internal/models"
)

// Rules are the call for papers' settings the talk rules read: the
// generated settings.CFP satisfies it.
type Rules interface {
	CFPClosed() bool
	CFPMaxTalks() int
}

type TalkInput struct {
	Event    ids.EventID
	Speaker  ids.SpeakerID
	Title    string
	Abstract string
	Level    models.TalkLevel
	Format   models.TalkFormat
	Topics   []models.TalkTopic
	StartsAt *time.Time
	Duration time.Duration
	Seats    *int32 // workshops only
	Recorded *bool  // nil: not decided yet
}

// CheckTalk runs the rules between a talk, its event and its speaker's
// other talks. talk is 0 for a new one.
func (s *Store) CheckTalk(ctx context.Context, rules Rules, talk ids.TalkID, in TalkInput) error {
	if talk == 0 && rules.CFPClosed() {
		return ErrCFPClosed
	}
	e, err := s.Event(ctx, in.Event)
	if err != nil {
		return err
	}
	_, n, err := s.ListTalkView(ctx, listing.Query{Filters: []listing.Filter{
		{Column: models.TalkViewColumns.EventID.Name, Op: listing.Eq, Value: int64(in.Event)},
		{Column: models.TalkViewColumns.SpeakerID.Name, Op: listing.Eq, Value: int64(in.Speaker)},
		{Column: models.TalkViewColumns.ID.Name, Op: listing.Ne, Value: int64(talk)},
	}, Limit: 1})
	if err != nil {
		return err
	}
	if max := rules.CFPMaxTalks(); int(n) >= max {
		return ErrTooManyTalks.With(max)
	}
	if in.StartsAt == nil {
		return nil
	}
	first, last := e.StartsOn, e.EndsOn.AddDate(0, 0, 1)
	if in.StartsAt.Before(first) || !in.StartsAt.Before(last) {
		return ErrOutsideEvent.With(i18n.StaticDate(first), i18n.StaticDate(e.EndsOn))
	}
	o, err := s.OverlappingTalk(ctx, models.OverlappingTalkParams{
		EventID: int64(in.Event), SpeakerID: int64(in.Speaker), ID: int64(talk),
		StartsAt: *in.StartsAt, EndsAt: in.StartsAt.Add(in.Duration),
	})
	switch {
	case err == nil:
		return ErrOverlap.With(o.Title)
	case errors.Is(err, pgx.ErrNoRows):
		return nil
	}
	return err
}

func (in TalkInput) params() models.CreateTalkParams {
	return models.CreateTalkParams{
		EventID: int64(in.Event), SpeakerID: int64(in.Speaker), Title: in.Title, Abstract: in.Abstract,
		Level: in.Level, Format: in.Format, Topics: in.Topics, StartsAt: in.StartsAt,
		DurationMinutes: int32(in.Duration / time.Minute), Seats: in.Seats, Recorded: in.Recorded,
	}
}

// SaveTalk creates (talk 0) or updates a talk, with its slides: kept
// lists the stored keys to keep, added the new files, already stored.
func (s *Store) SaveTalk(ctx context.Context, rules Rules, talk ids.TalkID, in TalkInput, kept []string, added []File) (ids.TalkID, []string, error) {
	if err := s.CheckTalk(ctx, rules, talk, in); err != nil {
		return 0, nil, err
	}
	var dropped []string
	var created bool
	err := s.tx(ctx, func(q *models.Queries) error {
		p := in.params()
		if talk == 0 {
			id, err := q.CreateTalk(ctx, p)
			if err != nil {
				return err
			}
			talk = ids.TalkID(id)
			created = true
		} else {
			err := q.UpdateTalk(ctx, models.UpdateTalkParams{
				ID: int64(talk), EventID: p.EventID, SpeakerID: p.SpeakerID, Title: p.Title,
				Abstract: p.Abstract, Level: p.Level, Format: p.Format, Topics: p.Topics,
				StartsAt: p.StartsAt, DurationMinutes: p.DurationMinutes, Seats: p.Seats, Recorded: p.Recorded,
			})
			if err != nil {
				return err
			}
		}
		stored, err := q.ListTalkFiles(ctx, int64(talk))
		if err != nil {
			return err
		}
		keep := map[string]bool{}
		for _, k := range kept {
			keep[k] = true
		}
		for _, f := range stored {
			if !keep[f.Key] {
				if err := q.DeleteTalkFile(ctx, models.DeleteTalkFileParams{TalkID: int64(talk), Key: f.Key}); err != nil {
					return err
				}
				dropped = append(dropped, f.Key)
			}
		}
		for _, f := range added {
			err := q.CreateTalkFile(ctx, models.CreateTalkFileParams{
				TalkID: int64(talk), Key: f.Key, Name: f.Name, ContentType: f.ContentType, Size: f.Size,
			})
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, nil, ErrNotSaved.Wrap(err)
	}
	if created {
		s.notifyNewTalk(ctx, int64(talk))
	}
	return talk, dropped, nil
}

func (s *Store) Talk(ctx context.Context, id ids.TalkID) (models.Talk, error) {
	t, err := s.GetTalk(ctx, int64(id))
	return t, missing(err)
}

func (s *Store) TalkView(ctx context.Context, id ids.TalkID) (models.TalkView, error) {
	t, err := s.GetTalkView(ctx, int64(id))
	return t, missing(err)
}

// Schedule moves an accepted talk with a start time to scheduled.
func CanSchedule(t models.TalkView) error {
	if t.State != models.TalkStateAccepted || t.StartsAt == nil {
		return ErrNotScheduled
	}
	return nil
}

func (s *Store) SetState(ctx context.Context, ids []int64, state models.TalkState) (int64, error) {
	n, err := s.SetTalksState(ctx, models.SetTalksStateParams{State: state, Ids: ids})
	if err != nil {
		return n, err
	}
	// The reminders follow the state (reminders.go): a failure to queue one
	// doesn't undo the decision, it is reported to the caller to log.
	if err := s.SyncTalkReminders(ctx, ids, state); err != nil {
		return n, err
	}
	return n, nil
}

// AddSlides stores one more file of a talk's slides.
func (s *Store) AddSlides(ctx context.Context, talk ids.TalkID, f File) error {
	return s.CreateTalkFile(ctx, models.CreateTalkFileParams{
		TalkID: int64(talk), Key: f.Key, Name: f.Name, ContentType: f.ContentType, Size: f.Size,
	})
}

// ErrTalkLocked is a speaker editing a talk the programme committee has
// already decided on.
var ErrTalkLocked = errors.Key("errors.confab.talk_locked", "the committee has decided on this talk: ask the organisers to change it", errors.Conflict)

// SpeakerTalk returns a speaker's own talk. A talk of someone else answers
// ErrNotFound, as a talk that doesn't exist does, so a speaker learns
// nothing about the others' ids. This is the resource scope the portal
// stands on: auth has permissions on kinds of things, not on one talk
// (findings F47).
func (s *Store) SpeakerTalk(ctx context.Context, sp ids.SpeakerID, id ids.TalkID) (models.Talk, error) {
	t, err := s.Talk(ctx, id)
	if err != nil {
		return models.Talk{}, err
	}
	if t.SpeakerID != int64(sp) {
		return models.Talk{}, ErrNotFound
	}
	return t, nil
}

// SpeakerTalks lists a speaker's own talks, newest first.
func (s *Store) SpeakerTalks(ctx context.Context, sp ids.SpeakerID) ([]models.TalkView, error) {
	rows, _, err := s.ListTalkView(ctx, listing.Query{
		Filters: []listing.Filter{{Column: models.TalkViewColumns.SpeakerID.Name, Op: listing.Eq, Value: int64(sp)}},
		Sort:    []listing.Sort{{Column: models.TalkViewColumns.CreatedAt.Name, Desc: true}, {Column: models.TalkViewColumns.ID.Name}},
		Limit:   100,
	})
	return rows, err
}

// OwnTalkEdit is what a speaker may change of their own talk.
type OwnTalkEdit struct {
	Title, Abstract string
	Level           models.TalkLevel
	Topics          []models.TalkTopic
	Duration        time.Duration
}

// EditOwnTalk saves a speaker's changes to their own talk while it is
// still submitted. The event, format, time, seats and slides stay as they
// were.
func (s *Store) EditOwnTalk(ctx context.Context, rules Rules, sp ids.SpeakerID, id ids.TalkID, e OwnTalkEdit) error {
	t, err := s.SpeakerTalk(ctx, sp, id)
	if err != nil {
		return err
	}
	if t.State != models.TalkStateSubmitted {
		return ErrTalkLocked
	}
	if err := s.CheckTalk(ctx, rules, id, TalkInput{
		Event: ids.EventID(t.EventID), Speaker: sp, Title: e.Title, Abstract: e.Abstract, Level: e.Level,
		Format: t.Format, Topics: e.Topics, StartsAt: t.StartsAt, Duration: e.Duration, Seats: t.Seats, Recorded: t.Recorded,
	}); err != nil {
		return err
	}
	// One statement that changes only what the speaker may, and only while
	// the talk is still theirs, so an organiser accepting or scheduling it
	// between the read above and this write isn't written over.
	n, err := s.UpdateOwnTalk(ctx, models.UpdateOwnTalkParams{
		ID: int64(id), SpeakerID: int64(sp), Title: e.Title, Abstract: e.Abstract, Level: e.Level,
		Topics: e.Topics, DurationMinutes: int32(e.Duration / time.Minute),
	})
	if err != nil {
		return ErrNotSaved.Wrap(err)
	}
	if n == 0 {
		// Gone, or no longer submitted: ask again to say which.
		if _, err := s.SpeakerTalk(ctx, sp, id); err != nil {
			return err
		}
		return ErrTalkLocked
	}
	return nil
}
