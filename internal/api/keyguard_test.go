package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/epistemer/auth"
	"github.com/epistemer/auth/access"
	"github.com/epistemer/errors"
	"github.com/epistemer/handlers"
	"github.com/jackc/pgx/v5"
	bolt "go.etcd.io/bbolt"

	"github.com/epistemer/example/internal/api"
	"github.com/epistemer/example/internal/api/apiroutes"
	"github.com/epistemer/example/internal/confab"
	"github.com/epistemer/example/internal/models"
)

// A key's scope is the least of what it names and what its owner holds.
func TestKeyGuardOwnerLosesThePermission(t *testing.T) {
	url := os.Getenv("CONFAB_DB_URL")
	if url == "" {
		t.Skip("CONFAB_DB_URL isn't set: run `make db migrate` and `make test`")
	}
	ctx := context.Background()
	store, err := confab.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	raw, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close(context.Background()) })
	db, err := bolt.Open(filepath.Join(t.TempDir(), "a.db"), 0o600, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ac, err := access.New(db)
	if err != nil {
		t.Fatal(err)
	}
	g, err := ac.CreateGroup(ctx, "Readers")
	if err != nil {
		t.Fatal(err)
	}
	if err := ac.Grant(ctx, g.ID, apiroutes.PermApiTalksRead); err != nil {
		t.Fatal(err)
	}
	const owner = auth.UserID("u-guard")
	if err := store.UpsertUser(ctx, models.UpsertUserParams{ID: string(owner), Email: "guard@example.org", Name: "Guard"}); err != nil {
		t.Fatal(err)
	}
	if err := ac.Join(ctx, owner, g.ID); err != nil {
		t.Fatal(err)
	}
	id, key, err := store.NewAPIKey(ctx, string(owner), "guard", []string{"api.talks.read"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Revoke(context.Background(), id) })

	guard := &api.KeyGuard{Store: store, Access: ac} // no inner guard: a key never reaches it
	read := handlers.Route{Key: "api.list_talks", Auth: handlers.Permission, Permission: "api.talks.read"}
	review := handlers.Route{Key: "api.talks.review", Auth: handlers.Permission, Permission: "talks.review"}
	session := handlers.Route{Key: "api.get_me", Auth: handlers.Session}
	public := handlers.Route{Key: "api.health", Auth: handlers.Public}
	req := func(k string) *http.Request {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set(api.KeyHeader, k)
		return r
	}

	if err := guard.Check(req(key), read); err != nil {
		t.Fatalf("the key and its owner hold the permission: %v", err)
	}
	if err := guard.Check(req(key), review); !errors.Is(err, auth.ErrForbidden) {
		t.Errorf("a permission the key wasn't given: %v, want ErrForbidden", err)
	}
	if err := guard.Check(req(key), session); !errors.Is(err, auth.ErrForbidden) {
		t.Errorf("a session route: %v, want ErrForbidden", err)
	}
	if err := guard.Check(req(key), public); err != nil {
		t.Errorf("a public route with a valid key: %v, want nil (the header is a client's default)", err)
	}
	for _, bad := range []string{"cfk_nosuchkey_x", "cfk_\x00abcdefg_" + key[13:], "cfk_" + strings.Repeat("a", 8) + "_" + strings.Repeat("A", 43)} {
		if err := guard.Check(req(bad), read); !errors.Is(err, auth.ErrNoSession) {
			t.Errorf("the key %q: %v, want ErrNoSession", bad, err)
		}
	}
	admit, err := guard.Admit(req(key))
	if err != nil || !admit(read) || admit(review) || admit(session) {
		t.Errorf("Admit for a key: read=%v review=%v session=%v err=%v", admit != nil && admit(read), admit != nil && admit(review), admit != nil && admit(session), err)
	}

	// A suspended owner's keys stop, whatever their groups still say.
	if _, err := raw.Exec(ctx, "UPDATE staff SET disabled = true WHERE id = $1", string(owner)); err != nil {
		t.Fatal(err)
	}
	if err := guard.Check(req(key), read); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("a disabled owner's key: %v, want ErrNoSession", err)
	}
	if _, err := raw.Exec(ctx, "UPDATE staff SET disabled = false WHERE id = $1", string(owner)); err != nil {
		t.Fatal(err)
	}

	// The owner leaves the group: the key no longer reads.
	if err := ac.Leave(ctx, owner, g.ID); err != nil {
		t.Fatal(err)
	}
	if err := guard.Check(req(key), read); !errors.Is(err, auth.ErrForbidden) {
		t.Fatalf("after the owner lost the permission: %v, want ErrForbidden", err)
	}
}
