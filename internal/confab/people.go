package confab

import (
	"context"

	"github.com/epistemer/auth"
	"github.com/epistemer/errors"
	"github.com/jackc/pgx/v5"

	"github.com/epistemer/example/internal/models"
)

// Directory is auth's view of the staff table: the app owns its users.
type Directory struct{ S *Store }

func (d Directory) user(s models.Staff) auth.User {
	return auth.User{ID: auth.UserID(s.ID), Name: s.Email, Disabled: s.Disabled}
}

func (d Directory) Find(ctx context.Context, login string) (auth.User, error) {
	s, err := d.S.GetUserByEmail(ctx, login)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.User{}, auth.ErrNoUser
	}
	return d.user(s), err
}

func (d Directory) Get(ctx context.Context, id auth.UserID) (auth.User, error) {
	s, err := d.S.GetUser(ctx, string(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.User{}, auth.ErrNoUser
	}
	return d.user(s), err
}

func (d Directory) Address(ctx context.Context, id auth.UserID, ch auth.Channel) (string, error) {
	if ch != auth.ChannelEmail {
		return "", nil
	}
	s, err := d.S.GetUser(ctx, string(id))
	if err != nil {
		return "", err
	}
	return s.Email, nil
}
