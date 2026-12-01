package admin

import (
	"slices"
	"testing"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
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
