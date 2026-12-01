package confab_test

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/epistemer/i18n"
	"github.com/epistemer/i18n/i18ntest"
	"github.com/epistemer/messages"
	"github.com/epistemer/messages/messagestest"
	"github.com/shopspring/decimal"
	bolt "go.etcd.io/bbolt"

	"github.com/epistemer/example/internal/confab"
	"github.com/epistemer/example/internal/ids"
	"github.com/epistemer/example/internal/models"
)

type mailCfg struct{}

func (mailCfg) MessagesRetryAttempts() int            { return 3 }
func (mailCfg) MessagesRetryMaxAge() time.Duration    { return 90 * 24 * time.Hour }
func (mailCfg) MessagesAttemptTimeout() time.Duration { return time.Minute }
func (mailCfg) MessagesRetention() time.Duration      { return time.Hour }
func (mailCfg) MessagesMaxSize() int                  { return 1 << 20 }
func (mailCfg) MessagesEmailFromAddress() string      { return "confab@confab.example" }
func (mailCfg) MessagesEmailFromName() string         { return "Confab" }
func (mailCfg) MessagesEmailDomain() string           { return "confab.example" }

// mail is a store wired to a messages outbox on a settable clock.
type mail struct {
	s   *confab.Store
	m   *messages.Messages
	out *messagestest.Outbox
	clk *messagestest.Clock
}

func newMail(t *testing.T) *mail {
	t.Helper()
	s := open(t)
	db, err := bolt.Open(t.TempDir()+"/outbox.db", 0o600, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	clk := messagestest.NewClock(time.Now())
	out := messagestest.New()
	tr := i18ntest.New(t, i18n.Locale{Code: "en"})
	if err := tr.CreateLocale(i18n.Locale{Code: "ar", NativeName: "العربية", RTL: true}); err != nil {
		t.Fatal(err)
	}
	for key, text := range map[string]string{
		confab.L10nTalkReminderSubject.K(): "محاضرتك في %s تقترب",
		confab.L10nCFPClosingSubject.K():   "يُغلق باب الأوراق في %s",
	} {
		if err := tr.Set("ar", key, text); err != nil {
			t.Fatal(err)
		}
	}
	m, err := messages.New(db, mailCfg{}, tr, messages.WithClock(clk.Now), messages.WithTransport(messages.Email, out))
	if err != nil {
		t.Fatal(err)
	}
	s.SetMailer(m)
	t.Cleanup(func() { s.SetMailer(nil) })
	return &mail{s: s, m: m, out: out, clk: clk}
}

// programme makes an event starting in days, a speaker and a submitted talk.
func (x *mail) programme(t *testing.T, days int) (ids.EventID, ids.SpeakerID, int64, string) {
	t.Helper()
	ctx := context.Background()
	n := time.Now().UnixNano()
	start := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, days)
	ev, err := x.s.CreateEvent(ctx, confab.EventInput{
		Name: "Reminders", Slug: ids.Slug(fmt.Sprintf("rem-%d", n)), Status: models.EventStatusPublished, Online: true,
		StartsOn: start, EndsOn: start.AddDate(0, 0, 1), Capacity: 10, Currency: "EUR",
		Tiers: []confab.Tier{{Name: "Free", Price: decimal.Zero, Quantity: 10}},
	})
	if err != nil {
		t.Fatal(err)
	}
	email := fmt.Sprintf("rem-%d@example.org", n)
	sp, err := x.s.CreateSpeaker(ctx, confab.SpeakerInput{Name: "Layla", Email: email, Country: "EG", Bio: "x"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = x.s.DeleteEvent(context.Background(), int64(ev))
		_ = x.s.DeleteSpeaker(context.Background(), sp)
	})
	talk, err := x.s.CreateTalk(ctx, models.CreateTalkParams{
		EventID: int64(ev), SpeakerID: int64(sp), Title: "Idempotent payments", Abstract: strings.Repeat("a", 60),
		Level: models.TalkLevelBeginner, Format: models.TalkFormatTalk, Topics: []models.TalkTopic{models.TalkTopicGo}, DurationMinutes: 30,
	})
	if err != nil {
		t.Fatal(err)
	}
	return ev, sp, talk, email
}

func TestAcceptedTalkIsRemindedAWeekBefore(t *testing.T) {
	x := newMail(t)
	ctx := context.Background()
	_, _, talk, email := x.programme(t, 30)
	if _, err := x.s.SetState(ctx, []int64{talk}, models.TalkStateAccepted); err != nil {
		t.Fatal(err)
	}
	messagestest.Flush(t, x.m)
	if got := len(x.out.Sent()); got != 0 {
		t.Fatalf("the reminder went out %d times before its week", got)
	}
	x.clk.Advance(24 * 24 * time.Hour) // the 24th day of 30: inside the last week
	messagestest.Flush(t, x.m)
	env := messagestest.AssertSent(t, x.out, "confab.talk_reminder", email)
	if !strings.Contains(env.Text, "Idempotent payments") || !strings.Contains(env.Subject, "Reminders") {
		t.Errorf("reminder: %q / %q", env.Subject, env.Text)
	}
	// Deciding again doesn't queue a second one.
	if _, err := x.s.SetState(ctx, []int64{talk}, models.TalkStateScheduled); err != nil {
		t.Fatal(err)
	}
	x.clk.Advance(time.Hour)
	messagestest.Flush(t, x.m)
	if got := len(x.out.Sent()); got != 1 {
		t.Fatalf("%d reminders after a second decision", got)
	}
}

func TestRejectedTalkLosesItsReminder(t *testing.T) {
	x := newMail(t)
	ctx := context.Background()
	_, _, talk, _ := x.programme(t, 30)
	if _, err := x.s.SetState(ctx, []int64{talk}, models.TalkStateAccepted); err != nil {
		t.Fatal(err)
	}
	if _, err := x.s.SetState(ctx, []int64{talk}, models.TalkStateRejected); err != nil {
		t.Fatal(err)
	}
	x.clk.Advance(25 * 24 * time.Hour)
	messagestest.Flush(t, x.m)
	if got := len(x.out.Sent()); got != 0 {
		t.Fatalf("a rejected talk was reminded (%d sent)", got)
	}
}

func TestReminderOfAPastEventIsSkipped(t *testing.T) {
	x := newMail(t)
	_, _, talk, _ := x.programme(t, -10)
	if _, err := x.s.SetState(context.Background(), []int64{talk}, models.TalkStateAccepted); err != nil {
		t.Fatal(err)
	}
	messagestest.Flush(t, x.m)
	if got := len(x.out.Sent()); got != 0 {
		t.Fatalf("%d reminders for an event that is over", got)
	}
}

type cfp struct {
	closes time.Time
	closed atomic.Int32
}

func (c *cfp) CFPClosesAt() time.Time         { return c.closes }
func (c *cfp) CloseCFP(context.Context) error { c.closed.Add(1); return nil }

func TestCFPClosesAndRemindsItsSpeakers(t *testing.T) {
	x := newMail(t)
	ctx := context.Background()
	_, _, _, email := x.programme(t, 60)
	closes := time.Now().Add(10 * 24 * time.Hour)
	c := &cfp{closes: closes}
	clk := &clock{t: time.Now()}
	r := &confab.JobRunner{Store: x.s, Now: clk.Now, Handlers: x.s.CFPHandlers(c, clk.Now)}
	if err := x.s.ScheduleCFP(ctx, closes); err != nil {
		t.Fatal(err)
	}
	if n, _ := r.RunDue(ctx); n != 0 {
		t.Fatal("a job ran before its date")
	}
	clk.Add(7*24*time.Hour + time.Minute) // three days before closing
	if n, _ := r.RunDue(ctx); n != 1 {
		t.Fatalf("the reminder job: ran %d", n)
	}
	messagestest.Flush(t, x.m)
	env := messagestest.AssertSent(t, x.out, "confab.cfp_closing", email)
	if !strings.Contains(env.Text, "1 talk") {
		t.Errorf("notice: %q", env.Text)
	}
	if c.closed.Load() != 0 {
		t.Fatal("the call closed early")
	}
	// Running the reminder again mails nobody twice.
	if n, err := x.s.RemindCFPClosing(ctx, closes); err != nil || n != 0 {
		t.Fatalf("second reminder: %d, %v", n, err)
	}
	// Saving the settings again, the date unchanged, plans nothing anew: the
	// reminder that went out isn't armed again.
	if err := x.s.ScheduleCFP(ctx, closes); err != nil {
		t.Fatal(err)
	}
	if j, err := x.s.JobOf(ctx, confab.JobCFPRemind, "cfp"); err != nil || j.State != "done" {
		t.Fatalf("the reminder job after a save with the same date: %+v, %v", j, err)
	}
	if n, _ := r.RunDue(ctx); n != 0 {
		t.Fatalf("a save ran %d job(s) again", n)
	}
	clk.Add(3 * 24 * time.Hour)
	if n, _ := r.RunDue(ctx); n != 1 || c.closed.Load() != 1 {
		t.Fatalf("closing job: ran %d, closed %d times", n, c.closed.Load())
	}
	// Moving the date forgets the notice and plans both jobs again.
	if err := x.s.ScheduleCFP(ctx, closes.Add(48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if j, err := x.s.JobOf(ctx, confab.JobCFPClose, "cfp"); err != nil || j.State != "queued" || !j.RunAt.Equal(closes.Add(48*time.Hour).Truncate(time.Microsecond)) {
		t.Fatalf("the closing job after a move: %+v, %v", j, err)
	}
	if err := x.s.ScheduleCFP(ctx, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if _, err := x.s.JobOf(ctx, confab.JobCFPClose, "cfp"); err == nil {
		t.Fatal("an emptied date left the closing job")
	}
}

// The date moves later while the closing job is already due: the job doesn't
// close the call early, it asks to run again at the new date.
func TestCFPClosingFollowsADateMovedLater(t *testing.T) {
	x := newMail(t)
	ctx := context.Background()
	closes := time.Now().Add(time.Hour)
	c := &cfp{closes: closes}
	clk := &clock{t: closes.Add(time.Minute)}
	r := &confab.JobRunner{Store: x.s, Now: clk.Now, Handlers: x.s.CFPHandlers(c, clk.Now)}
	if err := x.s.ScheduleCFP(ctx, closes); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = x.s.ScheduleCFP(context.Background(), time.Time{}) })
	later := closes.Add(48 * time.Hour)
	c.closes = later // moved while the old date's job is due
	if n, _ := r.RunDue(ctx); n == 0 {
		t.Fatal("the due job didn't run")
	}
	if c.closed.Load() != 0 {
		t.Fatal("the call closed before its new date")
	}
	j, err := x.s.JobOf(ctx, confab.JobCFPClose, "cfp")
	if err != nil || j.State != "queued" || !j.RunAt.Equal(later.Truncate(time.Microsecond)) {
		t.Fatalf("the closing job: %+v, %v; want queued at the new date", j, err)
	}
}
