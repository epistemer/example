package e2e

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/webauthn"
	"github.com/chromedp/chromedp"
)

// neozp roadmap I3, second part: the second factors an account can hold (a
// passkey, an authenticator app, a provider's identity) and the step-up
// before a dangerous action.

// virtualAuthenticator gives the tab a platform authenticator that remembers
// credentials and approves every request, as a laptop with a fingerprint
// reader would.
func virtualAuthenticator(t *testing.T, ctx context.Context) {
	t.Helper()
	err := chromedp.Do(ctx, chromedp.Func(func(ctx context.Context, tg *chromedp.Target) error {
		if _, err := cdp.Call(ctx, tg, webauthn.Enable, webauthn.EnableParams{}); err != nil {
			return err
		}
		_, err := cdp.Call(ctx, tg, webauthn.AddVirtualAuthenticator, webauthn.AddVirtualAuthenticatorParams{
			Options: &webauthn.VirtualAuthenticatorOptions{
				Protocol:                    webauthn.AuthenticatorProtocolCtap2,
				Transport:                   webauthn.AuthenticatorTransportInternal,
				HasResidentKey:              true,
				HasUserVerification:         true,
				IsUserVerified:              true,
				AutomaticPresenceSimulation: true,
			},
		})
		return err
	}))
	if err != nil {
		t.Fatal(err)
	}
}

// totp is RFC 6238's code (SHA-1, 30 seconds, six digits) for a base32 secret.
func totp(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.ReplaceAll(secret, " ", "")))
	if err != nil {
		t.Fatalf("the TOTP secret %q: %v", secret, err)
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(at.Unix()/30))
	h := hmac.New(sha1.New, key)
	h.Write(msg[:])
	sum := h.Sum(nil)
	off := sum[len(sum)-1] & 0xf
	n := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", n%1_000_000)
}

func signOut(t *testing.T, ctx context.Context, a *app) {
	t.Helper()
	if err := chromedp.Do(ctx,
		chromedp.Navigate(a.URL+"/admin/"),
		chromedp.WaitVisible(`form[action="/admin/sign-out"] button`),
		chromedp.Click(`form[action="/admin/sign-out"] button`),
	); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `location.pathname === '/admin/sign-in'`)
}

func atPath(t *testing.T, ctx context.Context, path string) {
	t.Helper()
	waitFor(t, ctx, `location.pathname === `+jsString(path))
}

func dashboard(t *testing.T, ctx context.Context) {
	t.Helper()
	waitFor(t, ctx, `document.title === 'Dashboard'`)
}

// passwordStep types the email and password on the sign-in page and submits.
func passwordStep(t *testing.T, ctx context.Context, a *app) {
	t.Helper()
	if err := chromedp.Do(ctx,
		chromedp.Navigate(a.URL+"/admin/sign-in"),
		chromedp.WaitVisible(`input[name=email]`),
		chromedp.SendKeys(`input[name=email]`, a.Email),
		chromedp.SendKeys(`input[name=password]`, a.Password),
		chromedp.Click(`form[action="/admin/sign-in"] button[type=submit]`),
	); err != nil {
		t.Fatal(err)
	}
}

func TestPasskey(t *testing.T) {
	a := start(t)
	ctx := browser(t)
	virtualAuthenticator(t, ctx)
	signIn(t, ctx, a)

	// Add one from the security page. The first second factor brings
	// recovery codes, shown once.
	if err := chromedp.Do(ctx,
		chromedp.Navigate(a.URL+"/admin/account/security"),
		chromedp.WaitVisible(`form[data-passkey-add]`),
		chromedp.Click(`form[data-passkey-add] button[type=submit]`),
	); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `!!document.getElementById('recovery-codes') && document.getElementById('recovery-codes').textContent.trim().length > 0`)

	t.Run("sign in by passkey alone", func(t *testing.T) {
		signOut(t, ctx, a)
		if err := chromedp.Do(ctx, chromedp.WaitVisible(`[data-passkey-signin]`), chromedp.Click(`[data-passkey-signin]`)); err != nil {
			t.Fatal(err)
		}
		dashboard(t, ctx)
	})

	t.Run("a passkey as the second proof", func(t *testing.T) {
		signOut(t, ctx, a)
		passwordStep(t, ctx, a)
		// A user with a passkey is asked for it, not for an emailed code.
		atPath(t, ctx, "/admin/sign-in/passkey")
		if err := chromedp.Do(ctx, chromedp.WaitVisible(`[data-passkey-prove]`), chromedp.Click(`[data-passkey-prove]`)); err != nil {
			t.Fatal(err)
		}
		dashboard(t, ctx)
	})

	t.Run("the page lists it", func(t *testing.T) {
		if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/account/security"), chromedp.WaitVisible(`form[data-passkey-add]`)); err != nil {
			t.Fatal(err)
		}
		if got := text(t, ctx); !strings.Contains(got, "passkey") {
			t.Fatalf("the security page doesn't list the passkey:\n%s", got)
		}
	})

	t.Run("remove it", func(t *testing.T) {
		const remove = `form[action^="/admin/account/factors/"][action$="/remove"] button[type=submit]`
		before, err := chromedp.Run(ctx, chromedp.Evaluate[int](`document.querySelectorAll('form[action^="/admin/account/factors/"]').length`))
		if err != nil || before == 0 {
			t.Fatalf("no factor to remove (%d): %v", before, err)
		}
		if err := chromedp.Do(ctx, chromedp.WaitVisible(remove), chromedp.Click(remove)); err != nil {
			t.Fatal(err)
		}
		waitFor(t, ctx, `document.body.innerText.includes('The second factor was removed.')`)
		waitFor(t, ctx, `document.querySelectorAll('form[action^="/admin/account/factors/"]').length === `+fmt.Sprint(before-1))

		// With the passkey gone the second proof is the emailed code again.
		signOut(t, ctx, a)
		passwordStep(t, ctx, a)
		waitFor(t, ctx, `location.pathname === '/admin/sign-in/code'`)
	})
}

func TestTOTP(t *testing.T) {
	a := start(t)
	ctx := browser(t)
	signIn(t, ctx, a)

	// Enroll: the page shows the key; the first code proves the app has it.
	if err := chromedp.Do(ctx,
		chromedp.Navigate(a.URL+"/admin/account/security"),
		chromedp.WaitVisible(`form[action="/admin/account/totp"] button[type=submit]`),
		chromedp.Click(`form[action="/admin/account/totp"] button[type=submit]`),
		chromedp.WaitVisible(`.ui-qr-secret`),
	); err != nil {
		t.Fatal(err)
	}
	secret, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.querySelector('.ui-qr-secret').textContent.replace(/\s+/g, '')`))
	if err != nil || secret == "" {
		t.Fatalf("no TOTP secret on the page: %v", err)
	}
	if err := chromedp.Do(ctx,
		chromedp.SendKeys(`input[name=code]`, totp(t, secret, time.Now())),
		chromedp.Click(`form[action="/admin/account/totp/finish"] button[type=submit]`),
		chromedp.WaitVisible(`#recovery-codes`),
	); err != nil {
		t.Fatal(err)
	}

	// Sign in again: the password, then the app's code, not an emailed one.
	signOut(t, ctx, a)
	since := time.Now()
	passwordStep(t, ctx, a)
	if err := chromedp.Do(ctx, chromedp.WaitVisible(`input[name=code]`)); err != nil {
		t.Fatal(err)
	}
	if !noMail(a, since) {
		t.Error("an emailed code was sent beside the authenticator app's")
	}
	// A code is good once: the next 30-second step is the one still unused.
	if err := chromedp.Do(ctx,
		chromedp.SendKeys(`input[name=code]`, totp(t, secret, time.Now().Add(30*time.Second))),
		chromedp.Click(`form[action="/admin/sign-in/code"] button[type=submit]`),
	); err != nil {
		t.Fatal(err)
	}
	dashboard(t, ctx)
}

func TestProviderIdentity(t *testing.T) {
	a := start(t)
	ctx := browser(t)
	signIn(t, ctx, a)

	// Link the provider's identity from the security page: a round trip to
	// the provider, back to the callback, which finishes the enrollment.
	if err := chromedp.Do(ctx,
		chromedp.Navigate(a.URL+"/admin/account/security"),
		chromedp.WaitVisible(`form[action="/admin/account/oidc"] button[type=submit]`),
		chromedp.Click(`form[action="/admin/account/oidc"] button[type=submit]`),
	); err != nil {
		t.Fatal(err)
	}
	atPath(t, ctx, "/admin/account/security")
	waitFor(t, ctx, `document.body.innerText.includes('ada@provider.example')`)

	// Sign in by the provider. Its sign-in is one factor, so the emailed
	// code still follows.
	signOut(t, ctx, a)
	since := time.Now()
	if err := chromedp.Do(ctx,
		chromedp.WaitVisible(`form[action="/admin/sign-in/oidc"] button[type=submit]`),
		chromedp.Click(`form[action="/admin/sign-in/oidc"] button[type=submit]`),
		chromedp.WaitVisible(`input[name=code]`),
	); err != nil {
		t.Fatal(err)
	}
	m := code.FindStringSubmatch(mail(t, a, "Your sign-in code", since))
	if m == nil {
		t.Fatal("the sign-in email has no code")
	}
	if err := chromedp.Do(ctx,
		chromedp.SendKeys(`input[name=code]`, m[1]),
		chromedp.Click(`form[action="/admin/sign-in/code"] button[type=submit]`),
	); err != nil {
		t.Fatal(err)
	}
	dashboard(t, ctx)

	// Unlink it from the security page: the identity goes from the list, and
	// the provider signs no one in any more.
	if err := chromedp.Do(ctx,
		chromedp.Navigate(a.URL+"/admin/account/security"),
		chromedp.WaitVisible(`form[action^="/admin/account/identities/"][action$="/unlink"] button[type=submit]`),
		chromedp.Click(`form[action^="/admin/account/identities/"][action$="/unlink"] button[type=submit]`),
	); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `document.body.innerText.includes('The sign-in was unlinked.')`)
	waitFor(t, ctx, `!document.body.innerText.includes('ada@provider.example')`)

	// An identity no staff member holds signs no one in.
	signOut(t, ctx, a)
	a.IdP.SignInAs("a-stranger", "stranger@provider.example")
	if err := chromedp.Do(ctx,
		chromedp.WaitVisible(`form[action="/admin/sign-in/oidc"] button[type=submit]`),
		chromedp.Click(`form[action="/admin/sign-in/oidc"] button[type=submit]`),
	); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `location.pathname === '/admin/sign-in/oidc/callback' && document.body.innerText.includes('no account is linked')`)
}

func TestStepUp(t *testing.T) {
	a := start(t)
	ctx := browser(t)
	signIn(t, ctx, a)

	// An event to delete.
	if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/events/new"), chromedp.WaitVisible(`input[name=name]`)); err != nil {
		t.Fatal(err)
	}
	set(t, ctx, `input[name=name]`, "Step-up Conf")
	set(t, ctx, `input[name=slug]`, "step-up-conf")
	set(t, ctx, `select[name=status]`, "draft")
	set(t, ctx, `input[name=starts_on]`, "2027-06-10")
	set(t, ctx, `input[name=ends_on]`, "2027-06-11")
	set(t, ctx, `input[name=capacity]`, "50")
	if err := chromedp.Do(ctx, chromedp.Click(`input[name=online]`)); err != nil {
		t.Fatal(err)
	}
	set(t, ctx, `input[name="tiers[0].price"]`, "10.00")
	set(t, ctx, `input[name="tiers[0].quantity"]`, "50")
	if err := chromedp.Do(ctx, chromedp.Click(`main form button[type=submit]`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `location.pathname.endsWith('/edit')`)

	// The proof made at sign-in goes stale (the window is four seconds here).
	time.Sleep(5 * time.Second)
	if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/events"), chromedp.WaitVisible(`a.ui-link[href$="/edit"]`)); err != nil {
		t.Fatal(err)
	}
	row := eventRow(t, ctx, "Step-up Conf")
	deleteWithConfirm := func() {
		t.Helper()
		rowAction(t, ctx, row, "Delete")
		if err := chromedp.Do(ctx, chromedp.WaitVisible(`button[command=close][value=confirm]`), chromedp.Click(`button[command=close][value=confirm]`)); err != nil {
			t.Fatal(err)
		}
	}
	deleteWithConfirm()

	// The delete is refused for a stale proof: the browser is sent to the
	// step-up, which a POST starts, and the emailed code finishes.
	atPath(t, ctx, "/admin/account/step-up")
	since := time.Now()
	if err := chromedp.Do(ctx,
		chromedp.WaitVisible(`form[action="/admin/account/step-up"] button[type=submit]`),
		chromedp.Click(`form[action="/admin/account/step-up"] button[type=submit]`),
		chromedp.WaitVisible(`input[name=code]`),
	); err != nil {
		t.Fatal(err)
	}
	m := code.FindStringSubmatch(mail(t, a, "Your sign-in code", since))
	if m == nil {
		t.Fatal("the step-up email has no code")
	}
	if err := chromedp.Do(ctx,
		chromedp.SendKeys(`input[name=code]`, m[1]),
		chromedp.Click(`form[action="/admin/account/step-up/proof"] button[type=submit]`),
	); err != nil {
		t.Fatal(err)
	}
	// Back where the person was, with a fresh proof: the delete goes through.
	atPath(t, ctx, "/admin/events")
	if err := chromedp.Do(ctx, chromedp.WaitVisible(`a.ui-link[href$="/edit"]`)); err != nil {
		t.Fatal(err)
	}
	row = eventRow(t, ctx, "Step-up Conf")
	deleteWithConfirm()
	waitFor(t, ctx, `document.body.innerText.includes('The event was deleted.')`)
}

// Adding a second factor needs a fresh proof as removing one does: a new
// factor could answer a step-up. A stale session is sent to the step-up
// instead of being shown an authenticator's secret.
func TestAddingAFactorNeedsAFreshProof(t *testing.T) {
	a := start(t)
	ctx := browser(t)
	signIn(t, ctx, a)
	time.Sleep(5 * time.Second) // the step-up window is four seconds here
	if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/account/security"),
		chromedp.WaitVisible(`form[action="/admin/account/totp"] button[type=submit]`),
		chromedp.Click(`form[action="/admin/account/totp"] button[type=submit]`)); err != nil {
		t.Fatal(err)
	}
	atPath(t, ctx, "/admin/account/step-up")
	if s := text(t, ctx); strings.Contains(s, "Scan") {
		t.Errorf("a stale session was shown the authenticator's secret:\n%s", s)
	}
}

// TestRecoveryCodeAndDevices covers what auth ships and Confab hadn't used
// (neozp D2, iteration 5): a recovery code as the way past a lost second
// factor (good once), and the page of remembered browsers, where one is
// forgotten.
func TestRecoveryCodeAndDevices(t *testing.T) {
	a := start(t)
	ctx := browser(t)
	signIn(t, ctx, a)

	// Enrol an authenticator app, and keep the codes shown once.
	if err := chromedp.Do(ctx,
		chromedp.Navigate(a.URL+"/admin/account/security"),
		chromedp.WaitVisible(`form[action="/admin/account/totp"] button[type=submit]`),
		chromedp.Click(`form[action="/admin/account/totp"] button[type=submit]`),
		chromedp.WaitVisible(`.ui-qr-secret`),
	); err != nil {
		t.Fatal(err)
	}
	secret, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.querySelector('.ui-qr-secret').textContent.replace(/\s+/g, '')`))
	if err != nil || secret == "" {
		t.Fatalf("no TOTP secret: %v", err)
	}
	if err := chromedp.Do(ctx,
		chromedp.SendKeys(`input[name=code]`, totp(t, secret, time.Now())),
		chromedp.Click(`form[action="/admin/account/totp/finish"] button[type=submit]`),
		chromedp.WaitVisible(`#recovery-codes`),
	); err != nil {
		t.Fatal(err)
	}
	shown, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.getElementById('recovery-codes').textContent`))
	if err != nil {
		t.Fatal(err)
	}
	codes := strings.Fields(shown)
	if len(codes) < 2 {
		t.Fatalf("expected recovery codes, got %q", shown)
	}

	// A lost authenticator: the password, then a recovery code.
	useRecovery := func(code string) {
		t.Helper()
		signOut(t, ctx, a)
		passwordStep(t, ctx, a)
		if err := chromedp.Do(ctx,
			chromedp.WaitVisible(`input[name=recovery_code]`),
			chromedp.SendKeys(`input[name=recovery_code]`, code),
			chromedp.Click(`form[action="/admin/sign-in/recovery"] button[type=submit]`),
		); err != nil {
			t.Fatal(err)
		}
	}
	useRecovery(codes[0])
	dashboard(t, ctx)

	// The same code is spent: it is refused, and the page stays on sign-in.
	useRecovery(codes[0])
	waitFor(t, ctx, `document.body.innerText.includes('Error:') && location.pathname.startsWith('/admin/sign-in')`)
	if got := text(t, ctx); strings.Contains(got, "Welcome back") {
		t.Fatalf("a spent recovery code signed in:\n%s", got)
	}

	// A browser the person chose to remember is listed, and forgetting it
	// brings the second proof back. (The refused code left nobody signed in.)
	passwordStep(t, ctx, a)
	waitFor(t, ctx, `!!document.querySelector('input[name=code]') || document.title === 'Dashboard'`)
	if err := chromedp.Do(ctx,
		chromedp.WaitVisible(`input[name=code]`),
		chromedp.SendKeys(`input[name=code]`, totp(t, secret, time.Now().Add(30*time.Second))),
		chromedp.Click(`input[name=remember]`),
		chromedp.Click(`form[action="/admin/sign-in/code"] button[type=submit]`),
	); err != nil {
		t.Fatal(err)
	}
	dashboard(t, ctx)
	if err := chromedp.Do(ctx,
		chromedp.Navigate(a.URL+"/admin/account/security"),
		chromedp.WaitVisible(`form[action$="/forget"] button`),
	); err != nil {
		t.Fatal(err)
	}
	if s := text(t, ctx); !strings.Contains(s, "Remembered browsers") {
		t.Fatalf("no devices section:\n%s", s)
	}
	if err := chromedp.Do(ctx, chromedp.Click(`form[action$="/forget"] button`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `document.body.innerText.includes('The browser was forgotten.') || document.body.innerText.includes('No browser is remembered')`)
	signOut(t, ctx, a)
	passwordStep(t, ctx, a)
	// Forgotten: the second proof is asked for again.
	if err := chromedp.Do(ctx, chromedp.WaitVisible(`input[name=code]`)); err != nil {
		t.Fatalf("a forgotten browser skipped the second proof: %v", err)
	}
}
