// Command devidp runs internal/devidp on localhost:9000, the provider
// dev.env points Confab at: `go run ./tools/devidp`, then sign in with
// "Sign in with local" after linking it on the security page. It signs
// whoever asks in as ada-at-the-provider. For development only.
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/epistemer/example/internal/devidp"
)

func main() {
	addr := flag.String("addr", "localhost:9000", "listen address")
	issuer := flag.String("issuer", "http://localhost:9000", "the URL the provider is reached at")
	secret := flag.String("secret", "confab-dev-secret", "the client's secret")
	flag.Parse()
	p, err := devidp.New(*issuer, "confab", *secret, "ada-at-the-provider", "ada@provider.example")
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("dev identity provider on %s (issuer %s); it asks for no password", *addr, *issuer)
	srv := &http.Server{Addr: *addr, Handler: p.Handler(), ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
