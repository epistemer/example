package confab_test

import (
	"context"
	"testing"
	"time"

	"github.com/epistemer/auth"

	"github.com/epistemer/example/internal/confab"
	"github.com/epistemer/example/internal/models"
)

// F76: a staff row is pending from its invitation; only a pending row can be
// withdrawn, and auth's first password or session for the user ends it.
func TestPendingStaff(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	id := "u-" + time.Now().Format("1504059999999999")[:16]
	if err := s.UpsertUser(ctx, models.UpsertUserParams{ID: id, Email: id + "@example.org", Name: "Pending"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = s.DeletePendingStaff(ctx, id) })
	pending := func() bool {
		t.Helper()
		rows, err := s.ListPendingStaff(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.ID == id {
				return true
			}
		}
		return false
	}
	if pending() {
		t.Fatal("a row nobody invited is pending")
	}
	if n, err := s.DeletePendingStaff(ctx, id); err != nil || n != 0 {
		t.Fatalf("deleting a row that isn't pending: %d, %v", n, err)
	}
	if err := s.SetStaffPending(ctx, models.SetStaffPendingParams{ID: id, Pending: true}); err != nil {
		t.Fatal(err)
	}
	if !pending() {
		t.Fatal("an invited row isn't pending")
	}
	// auth's events end it: a password set, or a session, by that user.
	rec := confab.AuthActivity{S: s}
	for _, kind := range []string{"password.set", "session.created"} {
		if err := s.SetStaffPending(ctx, models.SetStaffPendingParams{ID: id, Pending: true}); err != nil {
			t.Fatal(err)
		}
		rec.Record(ctx, auth.Event{At: time.Now(), Kind: kind, User: auth.UserID("someone-else")})
		if !pending() {
			t.Fatalf("%s by another user ended the invitation", kind)
		}
		rec.Record(ctx, auth.Event{At: time.Now(), Kind: "code.sent", User: auth.UserID(id)})
		if !pending() {
			t.Fatal("an event that isn't an acceptance ended the invitation")
		}
		rec.Record(ctx, auth.Event{At: time.Now(), Kind: kind, User: auth.UserID(id)})
		if pending() {
			t.Fatalf("%s didn't end the invitation", kind)
		}
		if n, err := s.DeletePendingStaff(ctx, id); err != nil || n != 0 {
			t.Fatalf("withdrawing an accepted invitation: %d, %v", n, err)
		}
	}
	if err := s.SetStaffPending(ctx, models.SetStaffPendingParams{ID: id, Pending: true}); err != nil {
		t.Fatal(err)
	}
	if n, err := s.DeletePendingStaff(ctx, id); err != nil || n != 1 {
		t.Fatalf("withdrawing a pending invitation: %d, %v", n, err)
	}
}
