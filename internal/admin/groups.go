package admin

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
	"github.com/epistemer/errors"
	"github.com/epistemer/i18n"
	"github.com/epistemer/handlers/middleware"
	"github.com/epistemer/models/option"
	"github.com/epistemer/ui/forms"
	"github.com/epistemer/ui/forms/rule"

	"github.com/epistemer/example/internal/admin/adminroutes"
	"github.com/epistemer/example/internal/confab"
)

// Groups (neozp D16, 2026-12-05): staff groups are made, renamed, given
// permissions and removed here instead of only by the seed. Every change asks
// for a fresh proof (//h:within) and is a POST. A person edits only a group no
// stronger than themselves, as the invite page's rule says (groupOptionsFor):
// never root, never the speakers' group (the portal makes it by name), and not
// one that holds a permission they lack; and they grant only permissions they
// hold.

var (
	L10nGroupName     = i18n.Key("page.groups.name", "Name")
	L10nGroupMembers  = i18n.Key("page.groups.members", "Members")
	L10nGroupPerms    = i18n.Key("page.groups.permissions", "Permissions")
	L10nGroupPermsH   = i18n.Key("page.groups.permissions_help", "You can give a group only permissions you hold yourself.")
	L10nGroupNew      = i18n.Key("page.groups.new", "Create a group")
	L10nGroupRename   = i18n.Key("page.groups.rename", "Rename")
	L10nGroupSave     = i18n.Key("page.groups.save_permissions", "Save permissions")
	L10nGroupDelete   = i18n.Key("page.groups.delete", "Delete this group")
	L10nGroupDeleteQ  = i18n.Key("page.groups.delete_question", "Delete this group? It has no members.")
	L10nGroupCreated  = i18n.Key("page.groups.created", "The group was created.")
	L10nGroupRenamed  = i18n.Key("page.groups.renamed", "The group was renamed.")
	L10nGroupSaved    = i18n.Key("page.groups.saved", "The group's permissions were saved.")
	L10nGroupDeleted  = i18n.Key("page.groups.deleted", "The group was deleted.")
	L10nGroupSystem   = i18n.Key("page.groups.system", "This group is kept by the app: it can't be changed here.")
	L10nGroupNoMember = i18n.Key("page.groups.no_members", "No members.")

	ErrGroupExists   = errors.Key("errors.confab.group_exists", "a group with that name already exists", errors.Conflict)
	ErrGroupFixed    = errors.Key("errors.confab.group_fixed", "that group can't be changed here", errors.Forbidden)
	ErrGroupTooBig   = errors.Key("errors.confab.group_too_strong", "that group holds a permission you don't hold", errors.Forbidden)
	ErrGroupNotEmpty = errors.Key("errors.confab.group_not_empty", "the group still has members: move them first", errors.Conflict)
	ErrGroupPermNot  = errors.Key("errors.confab.group_perm_not_held", "you can't give a group a permission you don't hold", errors.Forbidden)
)

// GroupForm names a group (to create or rename).
type GroupForm struct {
	*forms.Form
	Name *forms.Field[string]
}

func NewGroupForm() *GroupForm {
	f := &GroupForm{Form: forms.New()}
	f.Name = f.Text("name").Label(L10nGroupName).Required().Is(rule.MinLen(2), rule.MaxLen(60))
	return f
}

// PermsForm picks a group's permissions among those the person holds.
type PermsForm struct {
	*forms.Form
	Perms *forms.Field[[]string]
}

func NewPermsForm(opts []option.SelectOption) *PermsForm {
	f := &PermsForm{Form: forms.New()}
	f.Perms = f.Texts("permissions").Label(L10nGroupPerms).Help(L10nGroupPermsH).Options(opts...)
	return f
}

// groupRow is one group on the list.
type groupRow struct {
	Group   access.Group
	Members int
	Perms   []string
	Fixed   bool // root, the speakers' group, or stronger than the person
}

// fixedGroup says a group is the app's, not a person's to change.
func fixedGroup(g access.Group) bool {
	return g.ID == access.Root || g.Name == confab.SpeakersGroup
}

// editable answers whether caller may change g: not a fixed group, and none
// whose permissions they lack (root holds every one, so a member of root may
// change any group that isn't fixed).
func (h *H) editable(ctx context.Context, caller auth.UserID, g access.Group) error {
	if fixedGroup(g) {
		return ErrGroupFixed
	}
	perms, err := h.Access.Granted(ctx, g.ID)
	if err != nil {
		return err
	}
	for _, p := range perms {
		if err := h.Access.Check(ctx, caller, p); err != nil {
			if errors.Is(err, auth.ErrForbidden) {
				return ErrGroupTooBig
			}
			return err
		}
	}
	return nil
}

func (h *H) group(ctx context.Context, id string) (access.Group, error) {
	gs, err := h.Access.Groups(ctx)
	if err != nil {
		return access.Group{}, err
	}
	i := slices.IndexFunc(gs, func(g access.Group) bool { return string(g.ID) == id })
	if i < 0 {
		return access.Group{}, confab.ErrNotFound
	}
	return gs[i], nil
}

// permOptions are the permissions the signed-in person holds, to give.
func (h *H) permOptions(ctx context.Context, caller auth.UserID) ([]option.SelectOption, error) {
	var out []option.SelectOption
	for _, p := range access.Permissions() {
		if p.Kind() != "" {
			continue // a permission about one thing is granted as any, but is not offered here
		}
		if err := h.Access.Check(ctx, caller, p); err != nil {
			if errors.Is(err, auth.ErrForbidden) {
				continue
			}
			return nil, err
		}
		out = append(out, option.Static(p.Key(), p.Key()+": "+p.T(ctx)))
	}
	slices.SortFunc(out, func(a, b option.SelectOption) int { return strings.Compare(a.Value(), b.Value()) })
	return out, nil
}

func (h *H) groupRows(ctx context.Context) ([]groupRow, error) {
	gs, err := h.Access.Groups(ctx)
	if err != nil {
		return nil, err
	}
	rows := make([]groupRow, 0, len(gs))
	for _, g := range gs {
		ms, err := h.Access.Members(ctx, g.ID)
		if err != nil {
			return nil, err
		}
		ps, err := h.Access.Granted(ctx, g.ID)
		if err != nil {
			return nil, err
		}
		keys := make([]string, len(ps))
		for i, p := range ps {
			keys[i] = p.Key()
		}
		slices.Sort(keys)
		rows = append(rows, groupRow{Group: g, Members: len(ms), Perms: keys, Fixed: fixedGroup(g)})
	}
	return rows, nil
}

func (h *H) groupsPage(w http.ResponseWriter, r *http.Request, status int, f *GroupForm) error {
	rows, err := h.groupRows(r.Context())
	if err != nil {
		return err
	}
	return h.page(w, r, status, adminroutes.L10nGroups, groupsPageBody(f, rows))
}

//h:key groups
//h:method GET
//h:path /groups
//h:perm groups.manage Manage groups
//h:search
//h:desc Groups
func (h *H) Groups(w http.ResponseWriter, r *http.Request) error {
	return h.groupsPage(w, r, http.StatusOK, NewGroupForm())
}

//h:key groups.create
//h:method POST
//h:path /groups
//h:perm groups.manage
//h:within 5m
//h:desc Create a group
func (h *H) GroupsCreate(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	f := NewGroupForm()
	if !f.Submit(ctx, r) {
		return h.groupsPage(w, r, http.StatusUnprocessableEntity, f)
	}
	name := strings.TrimSpace(f.Name.Value())
	gs, err := h.Access.Groups(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(gs, func(g access.Group) bool { return strings.EqualFold(g.Name, name) }) {
		f.Name.Fail(ErrGroupExists)
		return h.groupsPage(w, r, http.StatusUnprocessableEntity, f)
	}
	g, err := h.Access.CreateGroup(ctx, name)
	if err != nil {
		return err
	}
	h.Flash.Add(ctx, middleware.LevelSuccess, L10nGroupCreated)
	return middleware.Redirect(w, r, adminroutes.GroupsShow(string(g.ID)))
}

func (h *H) groupPage(w http.ResponseWriter, r *http.Request, status int, g access.Group, nf *GroupForm, pf *PermsForm) error {
	ctx := r.Context()
	sess, _ := auth.From(ctx)
	fixed := fixedGroup(g)
	ed := h.editable(ctx, sess.User, g)
	ms, err := h.Access.Members(ctx, g.ID)
	if err != nil {
		return err
	}
	return h.page(w, r, status, i18n.Static(g.Name), groupPageBody(g, nf, pf, ms, fixed, ed == nil))
}

// groupForms fill the page's two forms from the group's present state.
func (h *H) groupForms(ctx context.Context, caller auth.UserID, g access.Group) (*GroupForm, *PermsForm, error) {
	opts, err := h.permOptions(ctx, caller)
	if err != nil {
		return nil, nil, err
	}
	granted, err := h.Access.Granted(ctx, g.ID)
	if err != nil {
		return nil, nil, err
	}
	keys := make([]string, len(granted))
	for i, p := range granted {
		keys[i] = p.Key()
	}
	nf, pf := NewGroupForm(), NewPermsForm(opts)
	nf.Name.Set(g.Name)
	pf.Perms.Set(keys)
	return nf, pf, nil
}

//h:key groups.show
//h:method GET
//h:path /groups/{id}
//h:perm groups.manage
//h:param id label Group
//h:desc A group
func (h *H) GroupsShow(w http.ResponseWriter, r *http.Request, id string) error {
	ctx := r.Context()
	g, err := h.group(ctx, id)
	if err != nil {
		return err
	}
	sess, _ := auth.From(ctx)
	nf, pf, err := h.groupForms(ctx, sess.User, g)
	if err != nil {
		return err
	}
	return h.groupPage(w, r, http.StatusOK, g, nf, pf)
}

// mutate runs what every change of a group starts with: the group exists and
// the person may change it.
func (h *H) mutate(r *http.Request, id string) (access.Group, auth.UserID, error) {
	ctx := r.Context()
	g, err := h.group(ctx, id)
	if err != nil {
		return g, "", err
	}
	sess, _ := auth.From(ctx)
	return g, sess.User, h.editable(ctx, sess.User, g)
}

//h:key groups.rename
//h:method POST
//h:path /groups/{id}/rename
//h:perm groups.manage
//h:within 5m
//h:param id label Group
//h:desc Rename a group
func (h *H) GroupsRename(w http.ResponseWriter, r *http.Request, id string) error {
	ctx := r.Context()
	g, caller, err := h.mutate(r, id)
	if err != nil {
		return err
	}
	f := NewGroupForm()
	if !f.Submit(ctx, r) {
		_, pf, err := h.groupForms(ctx, caller, g)
		if err != nil {
			return err
		}
		return h.groupPage(w, r, http.StatusUnprocessableEntity, g, f, pf)
	}
	name := strings.TrimSpace(f.Name.Value())
	gs, err := h.Access.Groups(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(gs, func(o access.Group) bool { return o.ID != g.ID && strings.EqualFold(o.Name, name) }) {
		f.Name.Fail(ErrGroupExists)
		_, pf, e := h.groupForms(ctx, caller, g)
		if e != nil {
			return e
		}
		return h.groupPage(w, r, http.StatusUnprocessableEntity, g, f, pf)
	}
	if err := h.Access.RenameGroup(ctx, g.ID, name); err != nil {
		return err
	}
	h.Flash.Add(ctx, middleware.LevelSuccess, L10nGroupRenamed)
	return middleware.Redirect(w, r, adminroutes.GroupsShow(id))
}

//h:key groups.permissions
//h:method POST
//h:path /groups/{id}/permissions
//h:perm groups.manage
//h:within 5m
//h:param id label Group
//h:desc Set a group's permissions
func (h *H) GroupsPermissions(w http.ResponseWriter, r *http.Request, id string) error {
	ctx := r.Context()
	g, caller, err := h.mutate(r, id)
	if err != nil {
		return err
	}
	opts, err := h.permOptions(ctx, caller)
	if err != nil {
		return err
	}
	f := NewPermsForm(opts)
	if !f.Submit(ctx, r) {
		nf, _, err := h.groupForms(ctx, caller, g)
		if err != nil {
			return err
		}
		return h.groupPage(w, r, http.StatusUnprocessableEntity, g, nf, f)
	}
	want := map[string]bool{}
	for _, k := range f.Perms.Value() {
		want[k] = true
	}
	// A group's permissions are set to the ones posted, among the ones this
	// person holds (the form's options): what the group holds beyond those is
	// something the person could not have given, and editable() refused them
	// the group if it held one they lack, so nothing is left outside the list.
	have, err := h.Access.Granted(ctx, g.ID)
	if err != nil {
		return err
	}
	held := map[string]bool{}
	for _, p := range have {
		held[p.Key()] = true
	}
	for _, p := range access.Permissions() {
		switch {
		case want[p.Key()] && !held[p.Key()]:
			if err := h.Access.Check(ctx, caller, p); err != nil {
				return ErrGroupPermNot
			}
			if err := h.Access.Grant(ctx, g.ID, p); err != nil {
				return err
			}
		case !want[p.Key()] && held[p.Key()]:
			if err := h.Access.Withdraw(ctx, g.ID, p); err != nil {
				return err
			}
		}
	}
	h.Flash.Add(ctx, middleware.LevelSuccess, L10nGroupSaved)
	return middleware.Redirect(w, r, adminroutes.GroupsShow(id))
}

//h:key groups.delete
//h:method POST
//h:path /groups/{id}/delete
//h:perm groups.manage
//h:within 5m
//h:param id label Group
//h:desc Delete an empty group
func (h *H) GroupsDelete(w http.ResponseWriter, r *http.Request, id string) error {
	ctx := r.Context()
	g, _, err := h.mutate(r, id)
	if err != nil {
		return err
	}
	ms, err := h.Access.Members(ctx, g.ID)
	if err != nil {
		return err
	}
	if len(ms) > 0 {
		return ErrGroupNotEmpty
	}
	if err := h.Access.DeleteGroup(ctx, g.ID); err != nil {
		return err
	}
	h.Flash.Add(ctx, middleware.LevelSuccess, L10nGroupDeleted)
	return middleware.Redirect(w, r, adminroutes.Groups())
}
