package admin

import (
	"context"
	"log/slog"
	"net/http"
	"slices"

	"github.com/epistemer/auth"
	"github.com/epistemer/errors"
	"github.com/epistemer/handlers/middleware"
	"github.com/epistemer/i18n"
	"github.com/epistemer/models/option"
	"github.com/jackc/pgx/v5"

	"github.com/epistemer/example/internal/admin/adminroutes"
	"github.com/epistemer/example/internal/confab"
	"github.com/epistemer/example/internal/ids"
	"github.com/epistemer/example/internal/models"
)

// Pending invitations (F76): a staff invitation whose invitee hasn't set a
// password or signed in can be sent again or withdrawn. The row is "pending"
// from the invitation until auth reports the first password or session
// (confab.AuthActivity clears it), so an account that has been used can't be
// removed here. Both actions are POSTs (neozp D9), need staff.manage, and
// reach only invitees in groups the caller may invite into (the rule of
// invitations: no stronger than the caller's own).

var (
	L10nPendingTitle     = i18n.Key("page.staff.pending", "Pending invitations")
	L10nPendingNone      = i18n.Key("page.staff.pending_none", "Nobody is waiting to accept an invitation.")
	L10nPendingSince     = i18n.Key("page.staff.pending_since", "Invited")
	L10nPendingResend    = i18n.Key("page.staff.pending_resend", "Send again")
	L10nPendingRemove    = i18n.Key("page.staff.pending_remove", "Withdraw")
	L10nPendingRemoveQ   = i18n.Key("page.staff.pending_remove_question", "Withdraw this invitation? The account is deleted and the address can be invited again.")
	L10nPendingResent    = i18n.Key("page.staff.pending_resent", "The invitation was sent again to %s.")
	L10nPendingRemoved   = i18n.Key("page.staff.pending_removed", "The invitation to %s was withdrawn.")
	L10nPendingBack      = i18n.Key("page.staff.pending_back", "Invite someone")
	ErrPendingNotPending = errors.Key("errors.confab.not_pending", "that person has already accepted their invitation", errors.Conflict)
)

// pendingStaff returns the pending invitee id, if the caller may manage them:
// the row must be pending, and each group the invitee joined must be one the
// caller could invite into.
func (h *H) pendingStaff(ctx context.Context, caller auth.UserID, id ids.StaffID) (models.Staff, error) {
	s, err := h.Store.GetUser(ctx, string(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Staff{}, confab.ErrNotFound
	}
	if err != nil {
		return models.Staff{}, err
	}
	if !s.Pending {
		return models.Staff{}, ErrPendingNotPending
	}
	if err := h.mayManageInvitee(ctx, caller, auth.UserID(s.ID)); err != nil {
		return models.Staff{}, err
	}
	return s, nil
}

func (h *H) mayManageInvitee(ctx context.Context, caller, invitee auth.UserID) error {
	opts, err := h.groupOptionsFor(ctx, caller)
	if err != nil {
		return err
	}
	mine, err := h.Access.GroupsOf(ctx, invitee)
	if err != nil {
		return err
	}
	for _, g := range mine {
		if !slices.ContainsFunc(opts, func(o option.SelectOption) bool { return o.Value() == string(g.ID) }) {
			return ErrPeopleGroup
		}
	}
	return nil
}

//h:key staff.pending
//h:method GET
//h:path /staff/pending
//h:perm staff.manage
//h:view
//h:desc Pending invitations
func (h *H) StaffPending(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	sess, ok := auth.From(ctx)
	if !ok {
		return auth.ErrNoSession
	}
	rows, err := h.Store.ListPendingStaff(ctx)
	if err != nil {
		return err
	}
	// Only the invitees the caller may manage: the rest aren't theirs to see.
	var mine []models.Staff
	for _, s := range rows {
		if err := h.mayManageInvitee(ctx, sess.User, auth.UserID(s.ID)); err == nil {
			mine = append(mine, s)
		} else if !errors.Is(err, ErrPeopleGroup) {
			return err
		}
	}
	return h.page(w, r, http.StatusOK, L10nPendingTitle, pendingPage(mine))
}

//h:key staff.reinvite
//h:method POST
//h:path /staff/{id}/reinvite
//h:perm staff.manage
//h:param id label Staff member
//h:desc Send an invitation again
func (h *H) StaffReinvite(w http.ResponseWriter, r *http.Request, id ids.StaffID) error {
	ctx := r.Context()
	sess, ok := auth.From(ctx)
	if !ok {
		return auth.ErrNoSession
	}
	s, err := h.pendingStaff(ctx, sess.User, id)
	if err != nil {
		return err
	}
	// auth has no way to withdraw a link: an earlier invitation stays valid
	// until it expires, and it goes to the same address.
	if _, err := h.Auth.Invite(ctx, auth.UserID(s.ID)); err != nil {
		return err
	}
	h.Flash.Add(ctx, middleware.LevelSuccess, L10nPendingResent, s.Email)
	return middleware.Redirect(w, r, adminroutes.StaffPending())
}

//h:key staff.remove
//h:method POST
//h:path /staff/{id}/remove
//h:perm staff.manage
//h:param id label Staff member
//h:desc Withdraw an invitation
func (h *H) StaffRemove(w http.ResponseWriter, r *http.Request, id ids.StaffID) error {
	ctx := r.Context()
	sess, ok := auth.From(ctx)
	if !ok {
		return auth.ErrNoSession
	}
	s, err := h.pendingStaff(ctx, sess.User, id)
	if err != nil {
		return err
	}
	// auth's order for deleting a user: out of the directory first (and only
	// while still pending, so an acceptance in between wins), then the
	// memberships, then auth's own records, links included.
	n, err := h.Store.DeletePendingStaff(ctx, s.ID)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrPendingNotPending
	}
	if err := h.Access.RemoveUser(ctx, auth.UserID(s.ID)); err != nil {
		slog.ErrorContext(ctx, "staff: memberships of a withdrawn invitation remain", "user", s.ID, "err", err)
		return err
	}
	// A removed account's API keys stop with it (apikey: RevokeOwner when a user
	// is deleted or disabled).
	if _, err := h.Keys.RevokeOwner(ctx, auth.UserID(s.ID)); err != nil {
		slog.ErrorContext(ctx, "staff: API keys of a withdrawn invitation remain", "user", s.ID, "err", err)
		return err
	}
	if err := h.Auth.DeleteUser(ctx, auth.UserID(s.ID)); err != nil {
		slog.ErrorContext(ctx, "staff: auth's records of a withdrawn invitation remain", "user", s.ID, "err", err)
		return err
	}
	h.Flash.Add(ctx, middleware.LevelSuccess, L10nPendingRemoved, s.Email)
	return middleware.Redirect(w, r, adminroutes.StaffPending())
}
