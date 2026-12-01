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
	// ErrKeyUnavailable is a store that couldn't answer: a 503 a partner's
	// client retries, not a 401 that tells it to give up.
	ErrKeyUnavailable = errors.Key("errors.confab.key_unavailable", "API keys can't be checked right now: try again shortly", errors.Unavailable)
	b32               = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)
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

// wellFormed says a key has the shape NewAPIKey makes: 8 base32 characters,
// then 43 of base64url. Anything else is refused before the database sees
// it (a NUL byte in a text parameter is a database error, not a 401).
func wellFormed(prefix, secret string) bool {
	if len(prefix) != 8 || len(secret) != 43 {
		return false
	}
	for _, c := range prefix {
		if !(c >= 'a' && c <= 'z' || c >= '2' && c <= '7') {
			return false
		}
	}
	for _, c := range secret {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

// VerifyAPIKey answers the key's row for a key a request presented, or
// ErrKeyInvalid for anything else: unknown, malformed, wrong secret,
// revoked. The four look alike to the caller; a database error is not one of
// them. It writes nothing: UsedAPIKey records a use once the request is
// admitted.
func (s *Store) VerifyAPIKey(ctx context.Context, key string) (models.ApiKey, error) {
	rest, ok := strings.CutPrefix(key, "cfk_")
	if !ok {
		return models.ApiKey{}, ErrKeyInvalid
	}
	prefix, secret, ok := strings.Cut(rest, "_")
	if !ok || !wellFormed(prefix, secret) {
		return models.ApiKey{}, ErrKeyInvalid
	}
	k, err := s.GetAPIKeyByPrefix(ctx, prefix)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.ApiKey{}, ErrKeyInvalid
	}
	if err != nil {
		return models.ApiKey{}, ErrKeyUnavailable.Wrap(err)
	}
	sum := sha256.Sum256([]byte(secret))
	if subtle.ConstantTimeCompare(sum[:], k.SecretHash) != 1 || k.RevokedAt != nil {
		return models.ApiKey{}, ErrKeyInvalid
	}
	return k, nil
}

// UsedAPIKey records that an admitted request used k, at most once a minute
// per key: last_used_at is a hint, so a hot key doesn't serialise its
// requests on one row, and a failed write refuses nothing.
func (s *Store) UsedAPIKey(ctx context.Context, k models.ApiKey) {
	now := time.Now()
	if k.LastUsedAt != nil && now.Sub(*k.LastUsedAt) < time.Minute {
		return
	}
	_ = s.TouchAPIKey(ctx, models.TouchAPIKeyParams{ID: k.ID, LastUsedAt: &now})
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
