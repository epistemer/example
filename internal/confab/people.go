package confab

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
	"github.com/epistemer/errors"
	"github.com/jackc/pgx/v5"

	"github.com/epistemer/example/internal/ids"
	"github.com/epistemer/example/internal/models"
)

// Two populations sign in through one auth: staff (the staff table, ids
// "u-...") and speakers (the speaker table, ids "s-<number>"). auth has one
// Directory per instance, so Directory answers for both, and the id says
// which a user is. A speaker's account exists when they have a row, but
// they can sign in only after an invitation gave them a password.

const speakerPrefix = "s-"

// SpeakerUserID is the auth user id of a speaker.
func SpeakerUserID(id ids.SpeakerID) auth.UserID {
	return auth.UserID(speakerPrefix + strconv.FormatInt(int64(id), 10))
}

// SpeakerOf reads a speaker's id out of an auth user id; ok is false for
// staff (and for anything else).
func SpeakerOf(u auth.UserID) (ids.SpeakerID, bool) {
	rest, ok := strings.CutPrefix(string(u), speakerPrefix)
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(rest, 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return ids.SpeakerID(n), true
}

// Directory is auth's view of both populations: the app owns its users.
type Directory struct{ S *Store }

func staffUser(s models.Staff) auth.User {
	return auth.User{ID: auth.UserID(s.ID), Name: s.Email, Disabled: s.Disabled}
}

func speakerUser(s models.Speaker) auth.User {
	return auth.User{ID: SpeakerUserID(ids.SpeakerID(s.ID)), Name: s.Email}
}

func (d Directory) Find(ctx context.Context, login string) (auth.User, error) {
	if s, err := d.S.GetUserByEmail(ctx, login); err == nil {
		return staffUser(s), nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return auth.User{}, err
	}
	sp, err := d.S.GetSpeakerByEmail(ctx, login)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.User{}, auth.ErrNoUser
	}
	if err != nil {
		return auth.User{}, err
	}
	return speakerUser(sp), nil
}

func (d Directory) Get(ctx context.Context, id auth.UserID) (auth.User, error) {
	if sid, ok := SpeakerOf(id); ok {
		sp, err := d.S.GetSpeaker(ctx, int64(sid))
		if errors.Is(err, pgx.ErrNoRows) {
			return auth.User{}, auth.ErrNoUser
		}
		if err != nil {
			return auth.User{}, err
		}
		return speakerUser(sp), nil
	}
	s, err := d.S.GetUser(ctx, string(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.User{}, auth.ErrNoUser
	}
	if err != nil {
		return auth.User{}, err
	}
	return staffUser(s), nil
}

func (d Directory) Address(ctx context.Context, id auth.UserID, ch auth.Channel) (string, error) {
	if ch != auth.ChannelEmail {
		return "", nil
	}
	if sid, ok := SpeakerOf(id); ok {
		sp, err := d.S.GetSpeaker(ctx, int64(sid))
		if errors.Is(err, pgx.ErrNoRows) {
			return "", auth.ErrNoUser
		}
		return sp.Email, err
	}
	s, err := d.S.GetUser(ctx, string(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return "", auth.ErrNoUser
	}
	return s.Email, err
}

// SpeakersGroup is the group every invited speaker joins: it holds the
// portal's permission and the one to edit their own talks.
const SpeakersGroup = "Speakers"

// PermTalkEdit is the permission to edit one's own talk (auth A31, F47): the
// speakers' group holds it, and auth/access.CanOn also asks that TalkOwner
// names the speaker. The store's SpeakerTalk check stays under it, as a second
// guard in the data layer.
var PermTalkEdit = access.ScopedPermission("talk.edit", "Edit one's own talks", "talk")

// TalkOwner is access.WithOwner's Owner func: the user who owns a talk, its
// speaker, or "" for a talk that doesn't exist or a kind that isn't a talk.
func (s *Store) TalkOwner(ctx context.Context, kind, id string) (auth.UserID, error) {
	if kind != "talk" {
		return "", nil
	}
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return "", nil
	}
	t, err := s.Talk(ctx, ids.TalkID(n))
	if errors.Is(err, ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return SpeakerUserID(ids.SpeakerID(t.SpeakerID)), nil
}

// EnsureGroup returns the group of this name, creating it the first time, and
// grants it the permissions every time (a grant that is already there changes
// nothing), so a permission added in a later release reaches a group made by
// an earlier one. serve calls it at start, so the portal's group exists
// before anyone is invited into it.
func EnsureGroup(ctx context.Context, ac *access.Access, name string, perms ...*access.Perm) (access.Group, error) {
	gs, err := ac.Groups(ctx)
	if err != nil {
		return access.Group{}, err
	}
	var g access.Group
	if i := slices.IndexFunc(gs, func(g access.Group) bool { return g.Name == name }); i >= 0 {
		g = gs[i]
	} else if g, err = ac.CreateGroup(ctx, name); err != nil {
		return access.Group{}, err
	}
	for _, p := range perms {
		if err := ac.Grant(ctx, g.ID, p); err != nil {
			return access.Group{}, err
		}
	}
	return g, nil
}

// UserLocale is the language of the mail auth sends a user (authmessages'
// Locale): a speaker's own, "" for staff and for a speaker who has none,
// which falls back to the request's language and then the default.
func (s *Store) UserLocale(ctx context.Context, u auth.UserID) (string, error) {
	sid, ok := SpeakerOf(u)
	if !ok {
		return "", nil
	}
	sp, err := s.GetSpeaker(ctx, int64(sid))
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return sp.Locale, err
}
