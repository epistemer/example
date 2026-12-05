package admin

import (
	"testing"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
	"github.com/epistemer/errors"
	bolt "go.etcd.io/bbolt"

	"github.com/epistemer/example/internal/admin/adminroutes"
	"github.com/epistemer/example/internal/confab"
)

// A person changes a group only when it is no stronger than themselves, and
// never root or the speakers' group; and they offer only permissions they hold.
func TestGroupsAreEditedWithinTheEditorsOwnPermissions(t *testing.T) {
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
	mk := func(name string, perms ...*access.Perm) access.Group {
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
	editors := mk("Editors", adminroutes.PermGroupsManage, adminroutes.PermTalksReview)
	weak := mk("Weak", adminroutes.PermTalksReview)
	strong := mk("Strong", adminroutes.PermTalksReview, adminroutes.PermStaffManage)
	speakers := mk(confab.SpeakersGroup)
	const editor, owner auth.UserID = "u-editor", "u-owner"
	if err := ac.Join(ctx, editor, editors.ID); err != nil {
		t.Fatal(err)
	}
	if err := ac.Join(ctx, owner, access.Root); err != nil {
		t.Fatal(err)
	}
	h := &H{Access: ac}
	rootG := access.Group{ID: access.Root, Name: "Root"}
	for _, c := range []struct {
		who  auth.UserID
		g    access.Group
		want error
	}{
		{editor, weak, nil},
		{editor, strong, ErrGroupTooBig},
		{editor, speakers, ErrGroupFixed},
		{editor, rootG, ErrGroupFixed},
		{owner, strong, nil},
		{owner, speakers, ErrGroupFixed},
		{owner, rootG, ErrGroupFixed},
	} {
		got := h.editable(ctx, c.who, c.g)
		if c.want == nil && got != nil || c.want != nil && !errors.Is(got, c.want) {
			t.Errorf("%s editing %q: %v, want %v", c.who, c.g.Name, got, c.want)
		}
	}
	has := func(user auth.UserID) map[string]bool {
		t.Helper()
		opts, err := h.permOptions(ctx, user)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, o := range opts {
			out[o.Value()] = true
		}
		return out
	}
	if got := has(editor); !got["talks.review"] || got["staff.manage"] {
		t.Errorf("the editor is offered %v: talks.review yes, staff.manage no", got)
	}
	if got := has(owner); !got["staff.manage"] || !got["groups.manage"] {
		t.Errorf("the owner is offered %v: every permission", got)
	}
}
