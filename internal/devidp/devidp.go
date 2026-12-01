// Package devidp is a small OpenID Connect provider for development and the
// browser tests: discovery, keys, an authorization endpoint that signs the
// person in at once and redirects back, and a token endpoint that checks the
// code, its PKCE verifier and the client's secret. It signs in one identity,
// the one it was given. Never deploy it: it asks for no password.
package devidp

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"sync"
	"time"

	jose "github.com/go-jose/go-jose/v4"
)

// IdP is the provider. Issuer is the URL it is reached at, which the
// discovery document and the tokens name.
type IdP struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	key          *rsa.PrivateKey
	mu           sync.Mutex
	codes        map[string]grant // code -> what /authorize saw
	sub, email   string
}

// grant is what /authorize decided, held until /token spends it: the identity
// is the one asked for then, not whoever SignInAs set since.
type grant struct{ challenge, nonce, sub, email string }

// New makes a provider for one client. The first identity is sub and email.
func New(issuer, clientID, clientSecret, sub, email string) (*IdP, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	return &IdP{Issuer: issuer, ClientID: clientID, ClientSecret: clientSecret, key: key,
		codes: map[string]grant{}, sub: sub, email: email}, nil
}

// SignInAs changes who the next sign-ins are.
func (p *IdP) SignInAs(sub, email string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sub, p.email = sub, email
}

// Handler serves discovery, /jwks, /authorize and /token.
func (p *IdP) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"issuer": p.Issuer, "authorization_endpoint": p.Issuer + "/authorize",
			"token_endpoint": p.Issuer + "/token", "jwks_uri": p.Issuer + "/jwks",
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &p.key.PublicKey, KeyID: "k", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("/authorize", p.authorize)
	mux.HandleFunc("/token", p.token)
	return mux
}

func (p *IdP) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	redirect, err := url.Parse(q.Get("redirect_uri"))
	if q.Get("client_id") != p.ClientID || err != nil || redirect.Host == "" || redirect.Scheme != "http" && redirect.Scheme != "https" {
		http.Error(w, "invalid_request", http.StatusBadRequest) // never redirect to a stranger's address
		return
	}
	b := make([]byte, 16)
	rand.Read(b)
	code := base64.RawURLEncoding.EncodeToString(b)
	p.mu.Lock()
	p.codes[code] = grant{q.Get("code_challenge"), q.Get("nonce"), p.sub, p.email}
	p.mu.Unlock()
	v := redirect.Query()
	v.Set("code", code)
	v.Set("state", q.Get("state"))
	redirect.RawQuery = v.Encode()
	http.Redirect(w, r, redirect.String(), http.StatusFound)
}

func (p *IdP) token(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	id, secret, _ := r.BasicAuth()
	p.mu.Lock()
	g, ok := p.codes[r.Form.Get("code")]
	delete(p.codes, r.Form.Get("code"))
	p.mu.Unlock()
	sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
	w.Header().Set("Content-Type", "application/json")
	if !ok || id != p.ClientID || secret != p.ClientSecret || base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
		return
	}
	now := time.Now()
	payload, _ := json.Marshal(map[string]any{
		"iss": p.Issuer, "aud": p.ClientID, "sub": g.sub, "nonce": g.nonce, "email": g.email, "email_verified": true,
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
	})
	signer, _ := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: p.key, KeyID: "k"}}, nil)
	jws, _ := signer.Sign(payload)
	raw, _ := jws.CompactSerialize()
	json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "token_type": "Bearer", "id_token": raw})
}
