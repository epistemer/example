package confab_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
	"github.com/epistemer/errors"
	"github.com/shopspring/decimal"
	bolt "go.etcd.io/bbolt"

	"github.com/epistemer/example/internal/confab"
	"github.com/epistemer/example/internal/ids"
	"github.com/epistemer/example/internal/models"
)

type openRules struct{}

func (openRules) CFPClosed() bool  { return false }
func (openRules) CFPMaxTalks() int { return 5 }

// A speaker reads and saves their own talks and no one else's: the resource
// scope the portal stands on. A talk of another speaker answers as one that
// doesn't exist.
func TestSpeakerScope(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	stamp := time.Now().Format("150405.000000000")[7:]
	ev, err := s.CreateEvent(ctx, confab.EventInput{
		Name: "Scope", Slug: ids.Slug("scope-" + stamp), Status: models.EventStatusDraft, Online: true,
		StartsOn: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), EndsOn: time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC),
		Capacity: 10, Currency: "EUR", Tiers: []confab.Tier{{Name: "Free", Price: decimal.Zero, Quantity: 10}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.DeleteEvent(context.Background(), int64(ev)) })
	speaker := func(name string) ids.SpeakerID {
		id, err := s.CreateSpeaker(ctx, confab.SpeakerInput{Name: name, Email: name + stamp + "@example.org", Country: "EG"})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Queries.DeleteSpeaker(context.Background(), int64(id)) })
		return id
	}
	ada, bob := speaker("ada"), speaker("bob")
	talk := func(sp ids.SpeakerID) ids.TalkID {
		id, _, err := s.SaveTalk(ctx, openRules{}, 0, confab.TalkInput{
			Event: ev, Speaker: sp, Title: "A talk worth hearing", Abstract: "An abstract that is long enough to pass the rule of fifty characters.",
			Level: models.TalkLevelBeginner, Format: models.TalkFormatTalk, Topics: []models.TalkTopic{models.TalkTopicGo}, Duration: 30 * time.Minute,
		}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	adas, bobs := talk(ada), talk(bob)

	// auth's scoped permission over the store's Owner (F47): the speakers'
	// group holds talk.edit, and CheckOn also asks that the talk is theirs.
	db, err := bolt.Open(t.TempDir()+"/access.db", 0o600, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ac, err := access.New(db, access.WithOwner(s.TalkOwner))
	if err != nil {
		t.Fatal(err)
	}
	g, err := confab.EnsureGroup(ctx, ac, confab.SpeakersGroup, confab.PermTalkEdit)
	if err != nil {
		t.Fatal(err)
	}
	adaU, bobU := confab.SpeakerUserID(ada), confab.SpeakerUserID(bob)
	for _, u := range []auth.UserID{adaU, bobU} {
		if err := ac.Join(ctx, u, g.ID); err != nil {
			t.Fatal(err)
		}
	}
	res := func(id ids.TalkID) auth.Resource {
		return auth.Resource{Kind: "talk", ID: strconv.FormatInt(int64(id), 10)}
	}
	if err := ac.CheckOn(ctx, adaU, confab.PermTalkEdit, res(adas)); err != nil {
		t.Fatalf("her own talk through auth: %v", err)
	}
	if err := ac.CheckOn(ctx, adaU, confab.PermTalkEdit, res(bobs)); !errors.Is(err, auth.ErrForbidden) {
		t.Fatalf("another speaker's talk through auth: %v, want ErrForbidden", err)
	}
	if err := ac.CheckOn(ctx, adaU, confab.PermTalkEdit, res(adas+bobs+1000)); !errors.Is(err, auth.ErrForbidden) {
		t.Fatalf("a talk that doesn't exist: %v, want ErrForbidden", err)
	}
	if o, err := s.TalkOwner(ctx, "event", "1"); err != nil || o != "" {
		t.Fatalf("another kind has an owner: %q %v", o, err)
	}

	if _, err := s.SpeakerTalk(ctx, ada, adas); err != nil {
		t.Fatalf("her own talk: %v", err)
	}
	if _, err := s.SpeakerTalk(ctx, ada, bobs); !errors.Is(err, confab.ErrNotFound) {
		t.Fatalf("another speaker's talk: %v, want ErrNotFound", err)
	}
	edit := confab.OwnTalkEdit{Title: "A better title", Abstract: "An abstract that is long enough to pass the rule of fifty characters.", Level: models.TalkLevelAdvanced, Topics: []models.TalkTopic{models.TalkTopicGo}, Duration: 45 * time.Minute}
	if err := s.EditOwnTalk(ctx, openRules{}, ada, bobs, edit); !errors.Is(err, confab.ErrNotFound) {
		t.Fatalf("editing another speaker's talk: %v, want ErrNotFound", err)
	}
	if b, _ := s.Talk(ctx, bobs); b.Title != "A talk worth hearing" {
		t.Fatalf("another speaker's talk changed: %q", b.Title)
	}
	if err := s.EditOwnTalk(ctx, openRules{}, ada, adas, edit); err != nil {
		t.Fatalf("editing her own talk: %v", err)
	}
	if a, _ := s.Talk(ctx, adas); a.Title != "A better title" || a.DurationMinutes != 45 {
		t.Fatalf("the edit: %+v", a)
	}
	// An edit writes what a speaker may change and nothing else: the time an
	// organiser set and the slides an organiser added stay.
	at := time.Date(2030, 1, 1, 10, 0, 0, 0, time.UTC)
	if _, _, err := s.SaveTalk(ctx, openRules{}, adas, confab.TalkInput{
		Event: ev, Speaker: ada, Title: "A better title", Abstract: edit.Abstract, Level: edit.Level, Format: models.TalkFormatTalk,
		Topics: edit.Topics, StartsAt: &at, Duration: edit.Duration,
	}, nil, []confab.File{{Key: "deck-" + stamp, Name: "deck.pdf", ContentType: "application/pdf", Size: 10}}); err != nil {
		t.Fatal(err)
	}
	edit.Title = "Another title"
	if err := s.EditOwnTalk(ctx, openRules{}, ada, adas, edit); err != nil {
		t.Fatalf("editing after the organiser's change: %v", err)
	}
	if a, _ := s.Talk(ctx, adas); a.Title != "Another title" || a.StartsAt == nil || !a.StartsAt.Equal(at) {
		t.Fatalf("the edit overwrote the organiser's time: %+v", a)
	}
	if fs, _ := s.ListTalkFiles(ctx, int64(adas)); len(fs) != 1 {
		t.Fatalf("the edit changed the slides: %d files", len(fs))
	}
	// Once the committee has decided, the speaker asks the organisers.
	if _, err := s.SetState(ctx, []int64{int64(adas)}, models.TalkStateAccepted); err != nil {
		t.Fatal(err)
	}
	if err := s.EditOwnTalk(ctx, openRules{}, ada, adas, edit); !errors.Is(err, confab.ErrTalkLocked) {
		t.Fatalf("editing a decided talk: %v, want ErrTalkLocked", err)
	}
}

// The two populations share one directory: a speaker's id says so.
func TestSpeakerUserIDs(t *testing.T) {
	id := confab.SpeakerUserID(42)
	if sp, ok := confab.SpeakerOf(id); !ok || sp != 42 {
		t.Fatalf("SpeakerOf(%q) = %v, %v", id, sp, ok)
	}
	for _, staff := range []string{"u-ada", "u-0123", "s-", "s-x", "s--3", ""} {
		if _, ok := confab.SpeakerOf(auth.UserID(staff)); ok {
			t.Errorf("%q is read as a speaker", staff)
		}
	}
}
