package confab_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/epistemer/auth"
	"github.com/epistemer/messages/messagestest"

	"github.com/epistemer/example/internal/confab"
	"github.com/epistemer/example/internal/ids"
	"github.com/epistemer/example/internal/models"
)

// setLocale gives a speaker a language of mail, keeping the rest.
func setLocale(t *testing.T, s *confab.Store, id ids.SpeakerID, locale string) {
	t.Helper()
	ctx := context.Background()
	sp, err := s.Speaker(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateSpeaker(ctx, id, confab.SpeakerInput{
		Name: sp.Name, Email: sp.Email, Country: sp.Country, Bio: sp.Bio, Phone: sp.Phone, Website: sp.Website, Locale: locale,
	}); err != nil {
		t.Fatal(err)
	}
}

// F61: a speaker's locale is stored, and it is the language of the mail
// auth sends them (authmessages' Locale), and of none for staff.
func TestSpeakerLocaleIsStoredAndLooksUp(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	_, sp, _, _ := (&mail{s: s}).programme(t, 30)
	if sp2, err := s.Speaker(ctx, sp); err != nil || sp2.Locale != "" {
		t.Fatalf("a new speaker's locale: %q, %v", sp2.Locale, err)
	}
	uid := confab.SpeakerUserID(sp)
	if got, err := s.UserLocale(ctx, uid); err != nil || got != "" {
		t.Fatalf("a speaker with none: %q, %v", got, err)
	}
	setLocale(t, s, sp, "ar")
	if got, err := s.UserLocale(ctx, uid); err != nil || got != "ar" {
		t.Fatalf("the speaker's locale: %q, %v", got, err)
	}
	if got, err := s.UserLocale(ctx, auth.UserID("u-ada")); err != nil || got != "" {
		t.Fatalf("staff: %q, %v", got, err)
	}
	if got, err := s.UserLocale(ctx, confab.SpeakerUserID(ids.SpeakerID(1<<40))); err != nil || got != "" {
		t.Fatalf("a speaker who is gone: %q, %v", got, err)
	}
}

// F61: the reminders are rendered in the speaker's language, not the
// default's.
func TestRemindersFollowTheSpeakersLocale(t *testing.T) {
	x := newMail(t)
	ctx := context.Background()
	_, sp, talk, email := x.programme(t, 30)
	setLocale(t, x.s, sp, "ar")
	if _, err := x.s.SetState(ctx, []int64{talk}, models.TalkStateAccepted); err != nil {
		t.Fatal(err)
	}
	x.clk.Advance(24 * 24 * time.Hour)
	messagestest.Flush(t, x.m)
	env := messagestest.AssertSent(t, x.out, "confab.talk_reminder", email)
	if !strings.Contains(env.Subject, "محاضرتك") {
		t.Errorf("the reminder's subject isn't Arabic: %q", env.Subject)
	}

	// The call-for-papers notice too, to a speaker whose talk still waits.
	_, sp2, _, email2 := x.programme(t, 30)
	setLocale(t, x.s, sp2, "ar")
	if _, err := x.s.RemindCFPClosing(ctx, x.clk.Now().Add(10*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	messagestest.Flush(t, x.m)
	if got := messagestest.AssertSent(t, x.out, "confab.cfp_closing", email2); !strings.Contains(got.Subject, "الأوراق") {
		t.Errorf("the CFP notice's subject isn't Arabic: %q", got.Subject)
	}
}
