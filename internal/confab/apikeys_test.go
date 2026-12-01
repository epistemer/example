package confab_test

import (
	"context"
	"strings"
	"testing"

	"github.com/epistemer/errors"

	"github.com/epistemer/example/internal/confab"
)

// A key verifies with its own secret only, never shows it again, and stops
// working when revoked.
func TestAPIKeyLifecycle(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	id, key, err := s.NewAPIKey(ctx, "u-test", "lifecycle", []string{"api.talks.read"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Revoke(context.Background(), id) })
	// cfk_<prefix>_<secret>: the secret is base64url, so it may hold "_".
	parts := strings.SplitN(key, "_", 3)
	if len(parts) != 3 || parts[0] != "cfk" || len(parts[1]) != 8 || len(parts[2]) != 43 {
		t.Fatalf("the key's shape: %q", key)
	}
	secret := parts[2]
	k, err := s.VerifyAPIKey(ctx, key)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if k.ID != id || k.Owner != "u-test" || len(k.Scopes) != 1 {
		t.Fatalf("the row: %+v", k)
	}
	if strings.Contains(string(k.SecretHash), secret) {
		t.Fatal("the store holds the secret, not its hash")
	}
	for _, bad := range []string{"", "cfk_", "cfk__", key + "x", key[:len(key)-1], strings.Replace(key, "cfk_", "cfx_", 1), "cfk_nosuchkey_" + secret} {
		if _, err := s.VerifyAPIKey(ctx, bad); !errors.Is(err, confab.ErrKeyInvalid) {
			t.Errorf("verify(%q) = %v, want ErrKeyInvalid", bad, err)
		}
	}
	if err := s.Revoke(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.VerifyAPIKey(ctx, key); !errors.Is(err, confab.ErrKeyInvalid) {
		t.Fatalf("a revoked key verifies: %v", err)
	}
	if err := s.Revoke(ctx, id); !errors.Is(err, confab.ErrNotFound) {
		t.Fatalf("revoking twice: %v, want ErrNotFound", err)
	}
	if _, _, err := s.NewAPIKey(ctx, "u-test", "no scopes", nil); !errors.Is(err, confab.ErrKeyScope) {
		t.Fatalf("a key without scopes: %v", err)
	}
}
