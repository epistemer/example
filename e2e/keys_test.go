package e2e

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// neozp roadmap I3, part C: the activity page (auth's and messages'
// Recorders) and partner API keys.

// TestActivity reads the page after a sign-in: auth's decisions and the
// delivery state of the sign-in code, side by side.
func TestActivity(t *testing.T) {
	a := start(t)
	ctx := browser(t)
	signIn(t, ctx, a)

	// Messages' record lands when the loop finishes the delivery, a moment
	// after the sign-in code was sent; reload until the row appears.
	deadline := time.Now().Add(20 * time.Second)
	var got string
	for {
		if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/activity"), chromedp.WaitVisible(`[id^=activity-row-]`)); err != nil {
			t.Fatal(err)
		}
		got = text(t, ctx)
		if strings.Contains(got, "auth.sign_in_code.sent") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the activity page lacks %q after 20s:\n%s", "auth.sign_in_code.sent", got)
		}
		time.Sleep(250 * time.Millisecond)
	}
	for _, want := range []string{"session.created", "code.sent", "proof.accepted", "auth.sign_in_code.sent"} {
		if !strings.Contains(got, want) {
			t.Errorf("the activity page lacks %q:\n%s", want, got)
		}
	}
	// No row holds the code itself.
	if m := code.FindStringSubmatch(mail(t, a, "Your sign-in code", time.Time{})); m != nil && strings.Contains(got, m[1]) {
		t.Error("the activity page shows a sign-in code")
	}
}

// pickScopes selects options of the key form's multi-select.
func pickScopes(t *testing.T, ctx context.Context, values ...string) {
	t.Helper()
	js := `(() => { const s = document.querySelector('select[name=scopes]'); if (!s) return false;
		const want = ` + jsString(strings.Join(values, ",")) + `.split(',');
		for (const o of s.options) o.selected = want.includes(o.value);
		s.dispatchEvent(new Event('change', {bubbles: true})); return true; })()`
	if ok, err := chromedp.Run(ctx, chromedp.Evaluate[bool](js)); err != nil || !ok {
		t.Fatalf("pick scopes: found=%v err=%v", ok, err)
	}
}

func call(t *testing.T, method, url, key string) int {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("X-API-Key", key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

func TestAPIKeys(t *testing.T) {
	// Creating a key asks for a proof from the last few minutes: a window that
	// outlasts the test, so it meets no step-up.
	a := start(t, "CONFAB_SECURITY_STEP_UP_WINDOW=5m")
	ctx := browser(t)
	signIn(t, ctx, a)

	// Create a key that may read talks and nothing else.
	if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/api-keys"), chromedp.WaitVisible(`input[name=name]`)); err != nil {
		t.Fatal(err)
	}
	set(t, ctx, `input[name=name]`, "Partner reader")
	pickScopes(t, ctx, "api.talks.read")
	if err := chromedp.Do(ctx, chromedp.Click(`form[method=post][action="/admin/api-keys"] button[type=submit]`, chromedp.NodeVisible)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `!!document.getElementById('new-api-key') || document.body.innerText.includes('Error')`)
	if got, _ := chromedp.Run(ctx, chromedp.Evaluate[bool](`!document.getElementById('new-api-key')`)); got {
		t.Fatalf("the key form was refused:\n%s", text(t, ctx))
	}
	key, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.getElementById('new-api-key').textContent.trim()`))
	if err != nil || !strings.HasPrefix(key, "cfk_") {
		t.Fatalf("no key shown: %q %v", key, err)
	}
	// The listing shows the prefix, never the key, and the key is shown once:
	// a reload has no #new-api-key.
	if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/api-keys"), chromedp.WaitVisible(`input[name=name]`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `/^api-keys-row-[a-z2-7]+$/.test((document.querySelector("[id^=api-keys-row-]") || {}).id || "")`)
	if page := text(t, ctx); strings.Contains(page, key) || strings.Contains(page, strings.SplitN(key, "_", 3)[2]) {
		t.Fatalf("the listing shows the secret:\n%s", page)
	}
	if got, _ := chromedp.Run(ctx, chromedp.Evaluate[bool](`!!document.getElementById('new-api-key')`)); got {
		t.Fatal("the key is shown again")
	}

	api := a.URL + "/api/v1"
	t.Run("the key reads talks", func(t *testing.T) {
		if got := call(t, "GET", api+"/talks", key); got != http.StatusOK {
			t.Fatalf("GET /talks with the key: %d", got)
		}
	})
	t.Run("and nothing it wasn't given", func(t *testing.T) {
		if got := call(t, "PATCH", api+"/talks/1/state", key); got != http.StatusForbidden {
			t.Errorf("PATCH /talks/1/state with the key: %d, want 403 (talks.review wasn't given)", got)
		}
		// authguard ignores the key header on a session route (a key is not a
		// session), so the request has no session: a 401, not a 403.
		if got := call(t, "GET", api+"/me", key); got != http.StatusUnauthorized {
			t.Errorf("GET /me with the key: %d, want 401 (a key is not a session)", got)
		}
	})
	t.Run("no key, a wrong key", func(t *testing.T) {
		if got := call(t, "GET", api+"/talks", ""); got != http.StatusUnauthorized {
			t.Errorf("no key: %d, want 401", got)
		}
		wrong := key[:len(key)-3] + "xyz"
		if got := call(t, "GET", api+"/talks", wrong); got != http.StatusUnauthorized {
			t.Errorf("a wrong secret: %d, want 401", got)
		}
		if got := call(t, "GET", api+"/talks", "cfk_nosuchkey_secret"); got != http.StatusUnauthorized {
			t.Errorf("an unknown key: %d, want 401", got)
		}
	})

	t.Run("revoke it", func(t *testing.T) {
		row := rowOf(t, ctx, "api-keys-row-", "Partner reader")
		// A plain POST form with a confirmation, no row menu (the list is a
		// static table over auth/apikey, which has no listing to build a ui
		// table on: F85).
		if err := chromedp.Do(ctx, chromedp.Click(`#`+row+` form button[type=submit]`, chromedp.NodeVisible)); err != nil {
			t.Fatal(err)
		}
		if err := chromedp.Do(ctx, chromedp.WaitVisible(`button[command=close][value=confirm]`), chromedp.Click(`button[command=close][value=confirm]`)); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(10 * time.Second)
		for !strings.Contains(rowText(ctx, row), "revoked") {
			if time.Now().After(deadline) {
				t.Fatalf("the row didn't change: %q", rowText(ctx, row))
			}
			time.Sleep(150 * time.Millisecond)
		}
		if got := call(t, "GET", api+"/talks", key); got != http.StatusUnauthorized {
			t.Errorf("a revoked key: %d, want 401", got)
		}
	})

	// Guessing is slowed: after ten wrong keys a client is refused with 429,
	// even for a key that would be right. (Last, because it refuses this
	// client for a minute.)
	t.Run("too many wrong keys", func(t *testing.T) {
		var got int
		for i := 0; i < 14; i++ {
			got = call(t, "GET", api+"/talks", "cfk_nosuchkey_secret")
			if got == http.StatusTooManyRequests {
				break
			}
		}
		if got != http.StatusTooManyRequests {
			t.Errorf("fourteen wrong keys: last answer %d, want 429", got)
		}
	})
}
