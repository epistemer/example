package e2e

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/jackc/pgx/v5"
)

// pushService is a fake push service and the browser behind it: it holds the
// subscription's private keys, so it can decrypt what messages/webpush sends
// (RFC 8291, aes128gcm) and show what the notification would say.
type pushService struct {
	srv  *httptest.Server
	priv *ecdh.PrivateKey
	auth []byte

	mu   sync.Mutex
	got  []pushed
	gone bool // answer 410: the subscription is dead
}

type pushed struct {
	Header http.Header
	Title  string
	Body   string
	Path   string
}

func newPushService(t *testing.T) *pushService {
	t.Helper()
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p := &pushService{priv: priv, auth: make([]byte, 16)}
	_, _ = rand.Read(p.auth)
	p.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.gone {
			http.Error(w, "gone", http.StatusGone)
			return
		}
		m, err := p.decrypt(body)
		if err != nil {
			t.Errorf("push body: %v", err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		m.Header = r.Header.Clone()
		p.got = append(p.got, m)
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(p.srv.Close)
	return p
}

// subscription is the PushSubscription.toJSON() a browser would post.
func (p *pushService) subscription() string {
	b, _ := json.Marshal(map[string]any{
		"endpoint": p.srv.URL + "/push/abc",
		"keys": map[string]string{
			"p256dh": base64.RawURLEncoding.EncodeToString(p.priv.PublicKey().Bytes()),
			"auth":   base64.RawURLEncoding.EncodeToString(p.auth),
		},
	})
	return string(b)
}

// decrypt opens an aes128gcm body for this subscription (RFC 8291 §3.4).
func (p *pushService) decrypt(body []byte) (pushed, error) {
	var zero pushed
	if len(body) < 86+17 {
		return zero, io.ErrUnexpectedEOF
	}
	salt, idlen := body[:16], int(body[20])
	if idlen != 65 || len(body) < 21+idlen {
		return zero, io.ErrUnexpectedEOF
	}
	asPub, cipherText := body[21:21+idlen], body[21+idlen:]
	pub, err := ecdh.P256().NewPublicKey(asPub)
	if err != nil {
		return zero, err
	}
	secret, err := p.priv.ECDH(pub)
	if err != nil {
		return zero, err
	}
	info := append(append([]byte("WebPush: info\x00"), p.priv.PublicKey().Bytes()...), asPub...)
	prk, err := hkdf.Key(sha256.New, secret, p.auth, string(info), 32)
	if err != nil {
		return zero, err
	}
	cek, err := hkdf.Key(sha256.New, []byte(prk), salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return zero, err
	}
	nonce, err := hkdf.Key(sha256.New, []byte(prk), salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return zero, err
	}
	blk, err := aes.NewCipher([]byte(cek))
	if err != nil {
		return zero, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return zero, err
	}
	plain, err := gcm.Open(nil, []byte(nonce), cipherText, nil)
	if err != nil {
		return zero, err
	}
	plain = bytes.TrimRight(plain, "\x00")
	if len(plain) == 0 || plain[len(plain)-1] != 0x02 {
		return zero, io.ErrUnexpectedEOF
	}
	var m struct {
		Title string `json:"title"`
		Body  string `json:"body"`
		Data  struct {
			Path string `json:"path"`
		} `json:"data"`
	}
	if err := json.Unmarshal(plain[:len(plain)-1], &m); err != nil {
		return zero, err
	}
	return pushed{Title: m.Title, Body: m.Body, Path: m.Data.Path}, nil
}

func (p *pushService) wait(t *testing.T, n int) []pushed {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		p.mu.Lock()
		got := append([]pushed(nil), p.got...)
		p.mu.Unlock()
		if len(got) >= n {
			return got
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatalf("%d push(es) never reached the push service", n)
	return nil
}

// subscriptionRows counts the app's stored push subscriptions.
func subscriptionRows(t *testing.T, a *app) int {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, a.DB)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	var n int
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM push_subscription`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestWebPush: staff subscribe a browser, a talk is submitted, and the
// push service receives an encrypted, VAPID-signed notification that says
// which talk; a service that answers 410 has the subscription dropped.
func TestWebPush(t *testing.T) {
	a := start(t)
	ctx := browser(t)
	signIn(t, ctx, a)
	svc := newPushService(t)

	// The page's own routes: the key a browser subscribes with, then the
	// subscription (here the fake browser's).
	if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/account/security"), chromedp.WaitVisible(`[data-push-toggle]`)); err != nil {
		t.Fatal(err)
	}
	key, err := chromedp.Run(ctx, chromedp.Evaluate[string](`fetch('/admin/account/push/key', {credentials: 'same-origin'}).then(r => r.json()).then(j => j.key)`, chromedp.EvalAwaitPromise))
	if err != nil || len(key) < 80 {
		t.Fatalf("the VAPID key route: %q %v", key, err)
	}
	subscribe := func() {
		t.Helper()
		status, err := chromedp.Run(ctx, chromedp.Evaluate[int](`fetch('/admin/account/push', {method: 'POST', credentials: 'same-origin', headers: {'Content-Type': 'application/json'}, body: `+jsString(svc.subscription())+`}).then(r => r.status)`, chromedp.EvalAwaitPromise))
		if err != nil || status != http.StatusOK {
			t.Fatalf("subscribe: %d %v", status, err)
		}
	}
	subscribe()

	submit := func(title, speaker string) {
		t.Helper()
		form := "event=1&speaker=" + speaker + "&title=" + title + "&abstract=" + strings.Repeat("A talk about things. ", 4) +
			"&level=beginner&format=talk&topics=go&duration=30"
		status, err := chromedp.Run(ctx, chromedp.Evaluate[string](`fetch('/admin/talks', {method: 'POST', credentials: 'same-origin', redirect: 'manual', headers: {'Content-Type': 'application/x-www-form-urlencoded'}, body: `+jsString(form)+`}).then(r => r.status === 422 ? r.text().then(x => 'E' + [...new DOMParser().parseFromString(x, 'text/html').querySelectorAll('[class*=error], [role=alert]')].map(e => e.innerText).join(' | ')) : String(r.status))`, chromedp.EvalAwaitPromise))
		if err != nil || (status != "0" && status != "200" && status != "303") {
			t.Fatalf("submit a talk: %.2000s %v", status, err)
		}
	}
	submit("Pushed+talk", "4")
	got := svc.wait(t, 1)
	m := got[0]
	if !strings.Contains(m.Title, "Pushed talk") || !strings.Contains(m.Body, "Ola Nordmann") || !strings.HasPrefix(m.Path, "/admin/talks/") {
		t.Errorf("the notification says %+v", m)
	}
	if auth := m.Header.Get("Authorization"); !strings.HasPrefix(auth, "vapid ") {
		t.Errorf("not VAPID-signed: %q", auth)
	}
	if m.Header.Get("Content-Encoding") != "aes128gcm" || m.Header.Get("TTL") == "" {
		t.Errorf("headers: %v", m.Header)
	}

	// The push service forgets the subscription (410): the next talk's push is
	// refused for good and the row goes, so a third talk pushes nothing.
	svc.mu.Lock()
	svc.gone = true
	svc.mu.Unlock()
	if subscriptionRows(t, a) != 1 {
		t.Fatalf("the subscription wasn't stored once")
	}
	submit("Second+talk", "3")
	deadline := time.Now().Add(15 * time.Second)
	for {
		if subscriptionRows(t, a) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("a dead subscription was kept")
		}
		time.Sleep(200 * time.Millisecond)
	}
}
