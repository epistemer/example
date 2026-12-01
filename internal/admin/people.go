package admin

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"slices"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
	"github.com/epistemer/errors"
	"github.com/epistemer/handlers/middleware"
	"github.com/epistemer/i18n"
	"github.com/epistemer/models/option"
	"github.com/epistemer/ui/actions"
	"github.com/epistemer/ui/components"
	"github.com/epistemer/ui/forms"
	"github.com/epistemer/ui/forms/rule"
	"github.com/epistemer/ui/icons"

	"github.com/epistemer/example/internal/admin/adminroutes"
	"github.com/epistemer/example/internal/confab"
	"github.com/epistemer/example/internal/ids"
	"github.com/epistemer/example/internal/models"
)

// The people routes (neozp roadmap I3): inviting staff and speakers,
// accepting an invitation, and recovering an account. The two links that
// arrive by mail land on pages whose GET writes nothing: the page renders a
// form holding the token, and only its POST calls auth's Accept or Follow
// (neozp D10, auth A29), because mail scanners fetch GETs.

var (
	L10nPeopleInvite     = i18n.Key("page.people.invite", "Invite")
	L10nPeopleInvited    = i18n.Key("page.people.invited", "An invitation was sent to %s.")
	L10nPeopleName       = i18n.Key("page.people.name", "Name")
	L10nPeopleGroup      = i18n.Key("page.people.group", "Group")
	L10nPeopleAccept     = i18n.Key("page.people.accept", "Accept the invitation")
	L10nPeopleAcceptText = i18n.Key("page.people.accept_text", "You were invited to Confab. Accepting lets you choose a password.")
	L10nPeopleSetBtn     = i18n.Key("page.people.set_password", "Set the password")
	L10nPeopleNewPw      = i18n.Key("page.people.new_password", "New password")
	L10nPeoplePwSet      = i18n.Key("page.people.password_set", "The password is set. Sign in with it.")
	L10nPeopleForgot     = i18n.Key("page.people.forgot", "Forgot your password?")
	L10nPeopleSendLink   = i18n.Key("page.people.send_link", "Send a recovery link")
	L10nPeopleSent       = i18n.Key("page.people.sent", "If that address has an account, we emailed it a link to choose a new password.")
	L10nPeopleFollow     = i18n.Key("page.people.follow", "Choose a new password")
	L10nPeopleFollowText = i18n.Key("page.people.follow_text", "Continue to choose a new password for your account.")
	L10nPeopleInviteSp   = i18n.Key("page.people.invite_speaker", "Invite to the portal")
	L10nPeopleInviteSpQ  = i18n.Key("page.people.invite_speaker_done", "The speaker was invited to the portal.")
	ErrPeopleHasAccount  = errors.Key("errors.confab.has_account", "this address already has an account", errors.Conflict)
	ErrPeopleGroup       = errors.Key("errors.confab.invite_group", "you can't invite into that group", errors.Forbidden)
)

// InviteForm asks who joins the staff and which group they join.
type InviteForm struct {
	*forms.Form
	Email *forms.Field[string]
	Name  *forms.Field[string]
	Group *forms.Field[string]
}

func NewInviteForm(groups []option.SelectOption) *InviteForm {
	f := &InviteForm{Form: forms.New()}
	f.Email = f.Text("email").Label(L10nEmail).Required().Is(rule.Email())
	f.Name = f.Text("name").Label(L10nPeopleName).Required().Is(rule.MaxLen(120))
	f.Group = f.Text("group").Label(L10nPeopleGroup).Required().Options(groups...)
	return f
}

// RecoverForm asks for the address to send the link to.
type RecoverForm struct {
	*forms.Form
	Email *forms.Field[string]
}

func NewRecoverForm() *RecoverForm {
	f := &RecoverForm{Form: forms.New()}
	f.Email = f.Text("email").Label(L10nEmail).Required().Is(rule.Email())
	return f
}

// PasswordForm chooses the new password of an accepted invitation or a
// followed recovery link.
type PasswordForm struct {
	*forms.Form
	Password *forms.Field[string]
}

func NewPasswordForm() *PasswordForm {
	f := &PasswordForm{Form: forms.New()}
	f.Password = f.Text("password").Raw().Hint(forms.KindPassword).Label(L10nPeopleNewPw).Required()
	return f
}

// groupOptions are the groups the signed-in staff member can invite into.
func (h *H) groupOptions(r *http.Request) ([]option.SelectOption, error) {
	sess, ok := auth.From(r.Context())
	if !ok {
		return nil, auth.ErrNoSession
	}
	return h.groupOptionsFor(r.Context(), sess.User)
}

// groupOptionsFor lists the groups caller may invite staff into: never the
// speakers' group, which only the portal invitation joins, and never a group
// that holds a permission the caller lacks. Root holds every permission, so
// only a member of root may invite into it. Without this check, anyone who
// may invite staff could invite themselves a second account in root.
func (h *H) groupOptionsFor(ctx context.Context, caller auth.UserID) ([]option.SelectOption, error) {
	gs, err := h.Access.Groups(ctx)
	if err != nil {
		return nil, err
	}
	mine, err := h.Access.GroupsOf(ctx, caller)
	if err != nil {
		return nil, err
	}
	inRoot := slices.ContainsFunc(mine, func(g access.Group) bool { return g.ID == access.Root })
	var out []option.SelectOption
	for _, g := range gs {
		if g.Name == confab.SpeakersGroup || g.ID == access.Root && !inRoot {
			continue
		}
		if !inRoot {
			perms, err := h.Access.Granted(ctx, g.ID)
			if err != nil {
				return nil, err
			}
			if slices.ContainsFunc(perms, func(p *access.Perm) bool { return h.Access.Check(ctx, caller, p) != nil }) {
				continue
			}
		}
		out = append(out, option.Static(string(g.ID), g.Name))
	}
	return out, nil
}

//h:key staff.invite
//h:method GET
//h:path /staff/invite
//h:perm staff.manage Invite staff
//h:search
//h:desc Invite staff
func (h *H) StaffInvite(w http.ResponseWriter, r *http.Request) error {
	opts, err := h.groupOptions(r)
	if err != nil {
		return err
	}
	return h.page(w, r, http.StatusOK, adminroutes.L10nStaffInvite, invitePage(NewInviteForm(opts)))
}

//h:key staff.invite_send
//h:method POST
//h:path /staff/invite
//h:perm staff.manage
//h:desc Send a staff invitation
func (h *H) StaffInviteSend(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	opts, err := h.groupOptions(r)
	if err != nil {
		return err
	}
	f := NewInviteForm(opts)
	if !f.Submit(ctx, r) {
		return h.page(w, r, http.StatusUnprocessableEntity, adminroutes.L10nStaffInvite, invitePage(f))
	}
	// The options bind the form, but only this check binds a posted body.
	if !slices.ContainsFunc(opts, func(o option.SelectOption) bool { return o.Value() == f.Group.Value() }) {
		f.Group.Fail(ErrPeopleGroup)
		return h.page(w, r, http.StatusUnprocessableEntity, adminroutes.L10nStaffInvite, invitePage(f))
	}
	email := f.Email.Value()
	switch _, err := (confab.Directory{S: h.Store}).Find(ctx, email); {
	case err == nil:
		f.Email.Fail(ErrPeopleHasAccount)
		return h.page(w, r, http.StatusUnprocessableEntity, adminroutes.L10nStaffInvite, invitePage(f))
	case !errors.Is(err, auth.ErrNoUser):
		return err
	}
	id := newStaffID()
	if err := h.Store.UpsertUser(ctx, models.UpsertUserParams{ID: id, Email: email, Name: f.Name.Value()}); err != nil {
		return err
	}
	// Pending from here: if Join or Invite fails, the row shows on the
	// pending page, where the invitation can be sent again or withdrawn (F76).
	if err := h.Store.SetStaffPending(ctx, models.SetStaffPendingParams{ID: id, Pending: true}); err != nil {
		return err
	}
	if err := h.Access.Join(ctx, auth.UserID(id), access.GroupID(f.Group.Value())); err != nil {
		return err
	}
	if _, err := h.Auth.Invite(ctx, auth.UserID(id)); err != nil {
		return err
	}
	h.Flash.Add(ctx, middleware.LevelSuccess, L10nPeopleInvited, email)
	return middleware.Redirect(w, r, adminroutes.StaffInvite())
}

func newStaffID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return "u-" + hex.EncodeToString(b[:])
}

var InviteSpeaker = actions.New(L10nPeopleInviteSp).Icon(icons.Send())

//h:key speakers.invite
//h:method POST
//h:path /speakers/{id}/invite
//h:perm speakers.manage
//h:param id label Speaker number
//h:desc Invite a speaker to the portal
func (h *H) SpeakersInvite(w http.ResponseWriter, r *http.Request, id ids.SpeakerID) error {
	ctx := r.Context()
	sp, err := h.Store.Speaker(ctx, id)
	if err != nil {
		return err
	}
	// One login resolves to one account, and staff come first: a speaker
	// whose address a staff account holds would be shadowed behind it and
	// locked out of the portal.
	user := confab.SpeakerUserID(id)
	switch u, err := (confab.Directory{S: h.Store}).Find(ctx, sp.Email); {
	case err == nil && u.ID != user:
		return ErrPeopleHasAccount
	case err != nil && !errors.Is(err, auth.ErrNoUser):
		return err
	}
	g, err := h.speakersGroup(r)
	if err != nil {
		return err
	}
	if err := h.Access.Join(ctx, user, g); err != nil {
		return err
	}
	if _, err := h.Auth.Invite(ctx, user); err != nil {
		return err
	}
	return components.Reply(w, r).Toast(L10nPeopleInviteSpQ).Else(adminroutes.Speakers())
}

func (h *H) speakersGroup(r *http.Request) (access.GroupID, error) {
	gs, err := h.Access.Groups(r.Context())
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(gs, func(g access.Group) bool { return g.Name == confab.SpeakersGroup })
	if i < 0 {
		return "", errors.New("the speakers' group doesn't exist")
	}
	return gs[i].ID, nil
}

// noStore keeps what a token's page shows out of caches and Referer headers.
func noStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
}

//h:key accept
//h:method GET
//h:path /accept
//h:auth public
//h:desc Accept an invitation
func (h *H) Accept(w http.ResponseWriter, r *http.Request) error {
	noStore(w)
	return render(w, r, http.StatusOK, authPage(r, adminroutes.L10nAccept, tokenForm(adminroutes.AcceptStart(), r.URL.Query().Get("token"), L10nPeopleAcceptText, L10nPeopleAccept)))
}

//h:key accept.start
//h:method POST
//h:path /accept
//h:auth public
//h:desc Accept an invitation (the button)
func (h *H) AcceptStart(w http.ResponseWriter, r *http.Request) error {
	flow, err := h.Auth.Accept(r.Context(), r.PostFormValue("token"))
	if err != nil {
		return err
	}
	flow.Write(w)
	http.Redirect(w, r, adminroutes.NewPassword().URL(), http.StatusSeeOther)
	return nil
}

//h:key password
//h:method GET
//h:path /password
//h:auth public
//h:desc Choose a password
func (h *H) NewPassword(w http.ResponseWriter, r *http.Request) error {
	if _, ok := auth.FlowToken(r.Context()); !ok {
		http.Redirect(w, r, adminroutes.SignIn().URL(), http.StatusSeeOther)
		return nil
	}
	noStore(w)
	return render(w, r, http.StatusOK, passwordPage(r, NewPasswordForm()))
}

//h:key password.set
//h:method POST
//h:path /password
//h:auth public
//h:desc Set the password
func (h *H) NewPasswordSet(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	token, ok := auth.FlowToken(ctx)
	if !ok {
		return auth.ErrFlowExpired
	}
	f := NewPasswordForm()
	if !f.Submit(ctx, r) {
		return render(w, r, http.StatusUnprocessableEntity, passwordPage(r, f))
	}
	res, err := h.Auth.Finish(ctx, token, auth.NewPassword(f.Password.Value()))
	if err != nil {
		if errors.Is(err, auth.ErrFlowExpired) || errors.Is(err, auth.ErrNotReady) {
			return err
		}
		f.Password.Fail(err) // a weak password: the flow stays as it was
		return render(w, r, http.StatusUnprocessableEntity, passwordPage(r, f))
	}
	res.Write(w)
	h.Flash.Add(ctx, middleware.LevelSuccess, L10nPeoplePwSet)
	http.Redirect(w, r, adminroutes.SignIn().URL(), http.StatusSeeOther)
	return nil
}

//h:key recover
//h:method GET
//h:path /recover
//h:auth public
//h:desc Recover an account
func (h *H) Recover(w http.ResponseWriter, r *http.Request) error {
	return render(w, r, http.StatusOK, recoverPage(r, NewRecoverForm(), false))
}

//h:key recover.send
//h:method POST
//h:path /recover
//h:auth public
//h:desc Send a recovery link
func (h *H) RecoverSend(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	f := NewRecoverForm()
	if !f.Submit(ctx, r) {
		return render(w, r, http.StatusUnprocessableEntity, recoverPage(r, f, false))
	}
	// A known and an unknown address answer alike (auth's §5.1.3); only a
	// wait in force is said.
	flow, err := h.Auth.Recover(ctx, f.Email.Value())
	if err == nil {
		_, err = h.Auth.Challenge(ctx, flow.Token, auth.MethodEmailLink)
	}
	if errors.Is(err, auth.ErrTooManyAttempts) {
		return err
	}
	if err != nil && !errors.Is(err, auth.ErrNoUser) {
		// The answer stays the same (it must not tell a known address from
		// an unknown one), but an outage must not vanish.
		slog.ErrorContext(ctx, "admin: recovery link", "err", err)
	}
	return render(w, r, http.StatusOK, recoverPage(r, NewRecoverForm(), true))
}

//h:key recover.link
//h:method GET
//h:path /recover/link
//h:auth public
//h:desc Follow a recovery link
func (h *H) RecoverLink(w http.ResponseWriter, r *http.Request) error {
	noStore(w)
	return render(w, r, http.StatusOK, authPage(r, adminroutes.L10nRecoverLink, tokenForm(adminroutes.RecoverFollow(), r.URL.Query().Get("token"), L10nPeopleFollowText, L10nPeopleFollow)))
}

//h:key recover.follow
//h:method POST
//h:path /recover/link
//h:auth public
//h:desc Follow a recovery link (the button)
func (h *H) RecoverFollow(w http.ResponseWriter, r *http.Request) error {
	flow, err := h.Auth.Follow(r.Context(), r.PostFormValue("token"))
	if err != nil {
		return err
	}
	if !flow.Ready {
		// An account with a second factor must prove it after the link
		// (flow.Offers); Confab's accounts have none yet.
		return auth.ErrNotReady
	}
	flow.Write(w)
	http.Redirect(w, r, adminroutes.NewPassword().URL(), http.StatusSeeOther)
	return nil
}
