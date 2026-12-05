package e2e

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// TestSettingsRules covers the schema's checks that need no running app:
// the photo store's three keys go together (a cross-key rule), a byte size
// takes a unit and its range, and a URL must be absolute. They are refused
// when the program starts, with every problem named at once.
func TestSettingsRules(t *testing.T) {
	if os.Getenv("CONFAB_E2E") == "" {
		t.Skip("set CONFAB_E2E=1: make e2e")
	}
	bin := t.TempDir() + "/confab"
	if out, err := exec.Command("go", "build", "-o", bin, "..").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	validate := func(env ...string) (string, error) {
		c := exec.Command(bin, "config", "validate")
		c.Env = append(os.Environ(), env...)
		out, err := c.CombinedOutput()
		return string(out), err
	}
	cases := []struct {
		name string
		env  []string
		want string // "" means valid
	}{
		{"defaults", nil, ""},
		{"a unit and a range", []string{"CONFAB_STORAGE_MAX_SLIDE_SIZE=5MiB"}, ""},
		{"too small", []string{"CONFAB_STORAGE_MAX_SLIDE_SIZE=500KB"}, "storage.max_slide_size: must be at least 1MiB"},
		{"not a size", []string{"CONFAB_STORAGE_MAX_SLIDE_SIZE=lots"}, "storage.max_slide_size"},
		{"a bucket without keys", []string{"CONFAB_PHOTOS_ENDPOINT=http://127.0.0.1:9"}, "must be set together or not at all"},
		{"keys without a bucket", []string{"CONFAB_PHOTOS_ACCESS_KEY=k", "CONFAB_PHOTOS_SECRET_KEY=s"}, "must be set together or not at all"},
		{"all three", []string{"CONFAB_PHOTOS_ENDPOINT=http://127.0.0.1:9", "CONFAB_PHOTOS_ACCESS_KEY=k", "CONFAB_PHOTOS_SECRET_KEY=s"}, ""},
		{"a URL that isn't absolute", []string{"CONFAB_SERVER_PUBLIC_URL=confab.example"}, "server.public_url"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := validate(c.env...)
			switch {
			case c.want == "" && err != nil:
				t.Fatalf("refused: %v\n%s", err, out)
			case c.want != "" && err == nil:
				t.Fatalf("accepted, want %q:\n%s", c.want, out)
			case c.want != "" && !strings.Contains(out, c.want):
				t.Fatalf("the message lacks %q:\n%s", c.want, out)
			}
		})
	}
}

// TestPruneNeedsAFreshProof: removing the translations of texts the app no
// longer has (i18n's Orphans and Prune) drops them in every language, so it is
// a step-up action like deleting an event. A fresh proof prunes, and the toast
// says how many; a stale one is sent through the step-up page first.
func TestPruneNeedsAFreshProof(t *testing.T) {
	a := start(t)
	ctx := browser(t)
	signIn(t, ctx, a)
	if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/translations/en"), chromedp.WaitReady("body")); err != nil {
		t.Fatal(err)
	}

	// Stale: the proof made at sign-in is older than the window (four
	// seconds in these tests), so the prune is sent to the step-up page.
	time.Sleep(5 * time.Second)
	got, err := chromedp.Run(ctx, chromedp.Evaluate[string](`fetch('/admin/translations/en/prune', {method: 'POST', credentials: 'same-origin'}).then(r => r.url)`, chromedp.EvalAwaitPromise))
	if err != nil || !strings.Contains(got, "/admin/account/step-up") {
		t.Fatalf("a stale prune went to %q (%v), want the step-up page", got, err)
	}

	// A fresh proof from the step-up (an emailed code), and the prune goes
	// through: the toast on the translations page says how many were removed.
	since := time.Now()
	if err := chromedp.Do(ctx,
		chromedp.Navigate(a.URL+"/admin/account/step-up?next=%2Fadmin%2Ftranslations%2Fen"),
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
	atPath(t, ctx, "/admin/translations/en")
	// Manual redirect, so this request leaves the flash for the page below.
	// As a person does: a form posts, the browser follows the redirect, and
	// the page shows the flash.
	if _, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`(() => { const f = document.createElement('form'); f.method = 'POST'; f.action = '/admin/translations/en/prune'; document.body.append(f); f.submit(); return true; })()`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `document.body.innerText.includes('Texts removed: 0.')`)
	if s := text(t, ctx); !strings.Contains(s, "Texts removed: 0.") {
		t.Fatalf("no toast after a fresh prune:\n%s", s)
	}
}

// TestSettingsPages covers the settings pages (epistemer, 2026-12-05: one
// page per config group): the old address leads to the first page, the nav
// lists a page for each top-level group that has a mutable key, a save
// writes only what changed, and a refused value fails its own field.
func TestSettingsPages(t *testing.T) {
	a := start(t)
	ctx := browser(t)
	signIn(t, ctx, a)

	// /admin/settings leads to the first page.
	if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/settings"), chromedp.WaitVisible(`main form button[type=submit]`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `location.pathname.startsWith('/admin/settings/')`)

	// The nav has a page for each group with a mutable key, and no setting
	// is on two pages.
	pages, err := chromedp.Run(ctx, chromedp.Evaluate[[]string](
		`[...document.querySelectorAll('a.ui-nav-item[href^="/admin/settings/"]')].map(a => a.getAttribute('href'))`))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"/admin/settings/cfp", "/admin/settings/theme", "/admin/settings/i18n", "/admin/settings/messages"} {
		if !slices.Contains(pages, want) {
			t.Errorf("the nav lacks %s: %q", want, pages)
		}
	}
	seen := map[string]string{}
	for _, p := range pages {
		if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+p), chromedp.WaitVisible(`main form button[type=submit]`)); err != nil {
			t.Fatal(err)
		}
		names, err := chromedp.Run(ctx, chromedp.Evaluate[[]string](
			`[...document.querySelectorAll('main form [name]')].map(e => e.name).filter(n => n !== 'csrf')`))
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range names {
			if other, dup := seen[n]; dup && other != p && !strings.Contains(n, "flow") {
				t.Errorf("the field %q is on %s and on %s", n, other, p)
			}
			seen[n] = p
		}
	}

	// Saving a page applies the change at once (that only what changed is
	// written is the unit test's).
	if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/settings/cfp"), chromedp.WaitVisible(`input[name=max_talks]`)); err != nil {
		t.Fatal(err)
	}
	set(t, ctx, `input[name=max_talks]`, "4")
	if err := chromedp.Do(ctx, chromedp.Click(`main form button[type=submit]`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `document.body.innerText.includes('The settings were saved')`)
	if v, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.querySelector('input[name=max_talks]').value`)); err != nil || v != "4" {
		t.Fatalf("max_talks after saving = %q, %v", v, err)
	}
	// A refused value fails its own field and leaves the others as typed.
	if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/settings/theme"), chromedp.WaitVisible(`input[name=brand_color]`)); err != nil {
		t.Fatal(err)
	}
	set(t, ctx, `input[name=brand_color]`, "not a colour")
	if err := chromedp.Do(ctx, chromedp.Click(`main form button[type=submit]`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `!!document.querySelector('.ui-field-error, [data-error], .ui-alert')`)
	if v, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.querySelector('input[name=brand_color]').value`)); err != nil || v != "not a colour" {
		t.Fatalf("the refused value was dropped: %q, %v", v, err)
	}

	// An unknown page is a 404.
	if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/settings/nope"), chromedp.WaitVisible(`.ui-alert`)); err != nil {
		t.Fatal(err)
	}
	if s := text(t, ctx); !strings.Contains(s, "Error 404") {
		t.Fatalf("an unknown settings page:\n%s", s)
	}
}
