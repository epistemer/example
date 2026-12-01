package confab

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"strings"
	"time"

	"github.com/epistemer/errors"
	"github.com/jackc/pgx/v5"

	"github.com/epistemer/example/internal/models"
)

// Partner API keys (neozp roadmap I3, part C). auth has none (its "Out of
// v0.3" list), so Confab keeps its own, as a real app asking for them:
//
//	cfk_<prefix>_<secret>
//
// The prefix is public and finds the row; the secret is 256 random bits, and
// only its SHA-256 is stored (a fast hash is right for a secret that isn't
// guessable). The key is shown once, at creation. A key names the permissions
// it may use, and the API's guard also asks that its owner still holds them.

var (
	ErrKeyInvalid = errors.Key("errors.confab.key_invalid", "the API key is wrong or was revoked", errors.Unauthenticated)
	ErrKeyScope   = errors.Key("errors.confab.key_scope", "choose at least one permission", errors.Invalid)
	b32           = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)
)

// NewAPIKey creates a key and returns it, once: the store keeps no way to
// read it back.
func (s *Store) NewAPIKey(ctx context.Context, owner, name string, scopes []string) (id int64, key string, err error) {
	if len(scopes) == 0 {
		return 0, "", ErrKeyScope
	}
	p := make([]byte, 5)
	sec := make([]byte, 32)
	if _, err := rand.Read(p); err != nil {
		return 0, "", err
	}
	if _, err := rand.Read(sec); err != nil {
		return 0, "", err
	}
	prefix := b32.EncodeToString(p) // 8 characters
	secret := base64.RawURLEncoding.EncodeToString(sec)
	sum := sha256.Sum256([]byte(secret))
	id, err = s.CreateAPIKey(ctx, models.CreateAPIKeyParams{
		Prefix: prefix, SecretHash: sum[:], Name: name, Owner: owner, Scopes: scopes,
	})
	if err != nil {
		return 0, "", err
	}
	return id, "cfk_" + prefix + "_" + secret, nil
}

// VerifyAPIKey answers the key's row for a key a request presented, or
// ErrKeyInvalid for anything else: unknown, malformed, wrong secret,
// revoked. The three look alike to the caller.
func (s *Store) VerifyAPIKey(ctx context.Context, key string) (models.ApiKey, error) {
	rest, ok := strings.CutPrefix(key, "cfk_")
	if !ok {
		return models.ApiKey{}, ErrKeyInvalid
	}
	prefix, secret, ok := strings.Cut(rest, "_")
	if !ok || prefix == "" || secret == "" {
		return models.ApiKey{}, ErrKeyInvalid
	}
	k, err := s.GetAPIKeyByPrefix(ctx, prefix)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.ApiKey{}, ErrKeyInvalid
	}
	if err != nil {
		return models.ApiKey{}, err
	}
	sum := sha256.Sum256([]byte(secret))
	if subtle.ConstantTimeCompare(sum[:], k.SecretHash) != 1 || k.RevokedAt != nil {
		return models.ApiKey{}, ErrKeyInvalid
	}
	// last_used_at is a hint: a failed write doesn't refuse the request.
	_ = s.TouchAPIKey(ctx, models.TouchAPIKeyParams{ID: k.ID, LastUsedAt: ptrTime(time.Now())})
	return k, nil
}

// Revoke ends a key, once: ErrNotFound for one that is gone or already ended.
func (s *Store) Revoke(ctx context.Context, id int64) error {
	n, err := s.Queries.RevokeAPIKey(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func ptrTime(t time.Time) *time.Time { return &t }
