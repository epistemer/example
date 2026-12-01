package admin

import (
	"slices"
	"testing"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
	"github.com/epistemer/errors"
	bolt "go.etcd.io/bbolt"

	"github.com/epistemer/example/internal/admin/adminroutes"
	"github.com/epistemer/example/internal/confab"
)

// Whoever may invite staff may invite only into groups no stronger than their
// own: root, and a group holding a permission the inviter lacks, stay out.
func TestStaffInviteGroupsStayWithinTheInvitersOwn(t *testing.T) {
	ctx := t.Context()
	db, err := bolt.Open(t.TempDir()+"/access.db", 0o600, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ac, err := access.New(db)
	if err != nil {
		t.Fatal(err)
	}
	grant := func(name string, perms ...*access.Perm) access.Group {
		t.Helper()
		g, err := ac.CreateGroup(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range perms {
			if err := ac.Grant(ctx, g.ID, p); err != nil {
				t.Fatal(err)
			}
		}
		return g
	}
	managers := grant("Managers", adminroutes.PermStaffManage)
	_ = grant("Reviewers", adminroutes.PermTalksReview)
	_ = grant("Both", adminroutes.PermStaffManage, adminroutes.PermTalksReview)
	_ = grant(confab.SpeakersGroup)
	const manager, owner auth.UserID = "u-manager", "u-owner"
	if err := ac.Join(ctx, manager, managers.ID); err != nil {
		t.Fatal(err)
	}
	if err := ac.Join(ctx, owner, access.Root); err != nil {
		t.Fatal(err)
	}
	h := &H{Access: ac}
	names := func(user auth.UserID) []string {
		t.Helper()
		opts, err := h.groupOptionsFor(ctx, user)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, o := range opts {
			out = append(out, o.Label().T(ctx))
		}
		slices.Sort(out)
		return out
	}
	if got, want := names(manager), []string{"Managers"}; !slices.Equal(got, want) {
		t.Errorf("a manager can invite into %v, want %v", got, want)
	}
	if got, want := names(owner), []string{"Both", "Managers", "Reviewers", "Root"}; !slices.Equal(got, want) {
		t.Errorf("the owner can invite into %v, want %v", got, want)
	}
}

// A pending invitation can be managed (sent again, withdrawn) only by someone
// who could have invited into each of its groups: a manager can't touch a
// root invitee's, the owner can touch anyone's, and a group-less row is anyone's.
func TestPendingInvitationsStayWithinTheManagersOwnGroups(t *testing.T) {
	ctx := t.Context()
	db, err := bolt.Open(t.TempDir()+"/access.db", 0o600, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ac, err := access.New(db)
	if err != nil {
		t.Fatal(err)
	}
	managers, err := ac.CreateGroup(ctx, "Managers")
	if err != nil {
		t.Fatal(err)
	}
	if err := ac.Grant(ctx, managers.ID, adminroutes.PermStaffManage); err != nil {
		t.Fatal(err)
	}
	reviewers, err := ac.CreateGroup(ctx, "Reviewers")
	if err != nil {
		t.Fatal(err)
	}
	if err := ac.Grant(ctx, reviewers.ID, adminroutes.PermTalksReview); err != nil {
		t.Fatal(err)
	}
	const manager, owner, inRoot, inManagers, inReviewers, nobody auth.UserID = "u-manager", "u-owner", "u-root", "u-managers", "u-reviewers", "u-nobody"
	for u, g := range map[auth.UserID]access.GroupID{manager: managers.ID, owner: access.Root, inRoot: access.Root, inManagers: managers.ID, inReviewers: reviewers.ID} {
		if err := ac.Join(ctx, u, g); err != nil {
			t.Fatal(err)
		}
	}
	h := &H{Access: ac}
	for _, c := range []struct {
		caller, invitee auth.UserID
		ok              bool
	}{
		{manager, inManagers, true},
		{manager, inReviewers, false}, // a group holding a permission the manager lacks
		{manager, inRoot, false},
		{manager, nobody, true},
		{owner, inRoot, true},
		{owner, inReviewers, true},
	} {
		err := h.mayManageInvitee(ctx, c.caller, c.invitee)
		if c.ok && err != nil || !c.ok && !errors.Is(err, ErrPeopleGroup) {
			t.Errorf("%s managing %s's invitation: %v, ok=%v", c.caller, c.invitee, err, c.ok)
		}
	}
}
