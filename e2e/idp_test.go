package e2e

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/epistemer/example/internal/devidp"
)

// idp is the development provider (internal/devidp) on a test server. Its
// issuer says localhost, as the app's passkeys do, and the provider listens
// on the loopback.
type idp struct {
	*devidp.IdP
	srv    *httptest.Server
	issuer string
}

const idpClient, idpSecret = "confab", "confab-e2e-secret"

func newIdP(t *testing.T) *idp {
	t.Helper()
	p, err := devidp.New("", idpClient, idpSecret, "ada-at-the-provider", "ada@provider.example")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(p.Handler())
	t.Cleanup(srv.Close)
	p.Issuer = strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)
	return &idp{IdP: p, srv: srv, issuer: p.Issuer}
}
