package e2e

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

var code = regexp.MustCompile(`sign-in code is ([0-9]{6})`)

// browser returns a Chrome tab context that ends with the test.
func browser(t *testing.T) context.Context {
	t.Helper()
	opts := chromedp.DefaultExecAllocatorOptions[:]
	if os.Getenv("CONFAB_E2E_NO_SANDBOX") != "" {
		// GitHub's ubuntu-24.04 runners forbid the unprivileged user
		// namespaces Chrome's sandbox needs; the runner is thrown away.
		opts = append(opts, chromedp.NoSandbox)
	}
	ctx, cancel := chromedp.NewExecAllocator(context.Background(), opts...)
	t.Cleanup(cancel)
	ctx, cancel = chromedp.NewContext(ctx)
	t.Cleanup(cancel)
	ctx, cancel = context.WithTimeout(ctx, 90*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// emailedCode waits for the sign-in email the dir transport writes and
// returns its code.
func emailedCode(t *testing.T, a *app) string {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		files, _ := filepath.Glob(filepath.Join(a.Dir, "outbox", "*.eml"))
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			// quoted-printable soft breaks can split the digits.
			text := regexp.MustCompile(`=\r?\n`).ReplaceAll(b, nil)
			if m := code.FindSubmatch(text); m != nil {
				return string(m[1])
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("no sign-in email in the outbox")
	return ""
}

// signIn signs the organiser in with the password and the emailed code.
func signIn(t *testing.T, ctx context.Context, a *app) {
	t.Helper()
	if err := chromedp.Do(ctx,
		chromedp.Navigate(a.URL+"/admin/sign-in"),
		chromedp.WaitVisible(`input[name=email]`),
		chromedp.SendKeys(`input[name=email]`, a.Email),
		chromedp.SendKeys(`input[name=password]`, a.Password),
		chromedp.Click(`form[action="/admin/sign-in"] button[type=submit]`),
		chromedp.WaitVisible(`input[name=code]`),
	); err != nil {
		t.Fatal(err)
	}
	c := emailedCode(t, a)
	if err := chromedp.Do(ctx,
		chromedp.SendKeys(`input[name=code]`, c),
		chromedp.Click(`form[action="/admin/sign-in/code"] button[type=submit]`),
	); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `!location.pathname.includes('/sign-in')`)
}

// waitFor evaluates a JavaScript expression until it is true. A page that
// navigates meanwhile just means another try.
func waitFor(t *testing.T, ctx context.Context, expr string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if ok, err := chromedp.Run(ctx, chromedp.Evaluate[bool](expr)); err == nil && ok {
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatalf("still false after 20s: %s", expr)
}

// set fills an input the way a person does: the value, then the events a
// browser sends.
func set(t *testing.T, ctx context.Context, sel, value string) {
	t.Helper()
	js := `(() => { const e = document.querySelector(` + jsString(sel) + `); if (!e) return false;
		e.value = ` + jsString(value) + `;
		e.dispatchEvent(new Event('input', {bubbles: true}));
		e.dispatchEvent(new Event('change', {bubbles: true}));
		return true; })()`
	if ok, err := chromedp.Run(ctx, chromedp.Evaluate[bool](js)); err != nil || !ok {
		t.Fatalf("set %s: found=%v err=%v", sel, ok, err)
	}
}

func jsString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// text is the visible text of the page.
func text(t *testing.T, ctx context.Context) string {
	t.Helper()
	s, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.body.innerText`))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// rowAction opens a table row's actions menu and presses the item with this
// text, as a person does.
func rowAction(t *testing.T, ctx context.Context, row, item string) {
	t.Helper()
	if err := chromedp.Do(ctx,
		chromedp.WaitVisible(`#`+row+`-actions`),
		chromedp.Click(`#`+row+`-actions`),
		chromedp.WaitVisible(`#`+row+`-actions-menu`),
	); err != nil {
		t.Fatalf("open %s's menu: %v", row, err)
	}
	js := `(() => { const b = [...document.querySelectorAll('#` + row + `-actions-menu button')]
		.find(b => b.textContent.trim() === ` + jsString(item) + `);
		if (!b) return false; b.click(); return true; })()`
	if ok, err := chromedp.Run(ctx, chromedp.Evaluate[bool](js)); err != nil || !ok {
		t.Fatalf("%s has no %q action: found=%v err=%v", row, item, ok, err)
	}
}

// rowText is a table row's text, "" while the row isn't there.
func rowText(ctx context.Context, row string) string {
	s, err := chromedp.Run(ctx, chromedp.Evaluate[string](
		`(() => { const r = document.getElementById(`+jsString(row)+`); return r ? r.innerText : ""; })()`))
	if err != nil {
		return ""
	}
	return s
}

// eventRow is the id of the events table's row whose name link says name.
func eventRow(t *testing.T, ctx context.Context, name string) string {
	return rowOf(t, ctx, "events-row-", name)
}

// talkRow is the id of the talks table's row whose title link says title.
func talkRow(t *testing.T, ctx context.Context, title string) string {
	return rowOf(t, ctx, "talks-row-", title)
}

func rowOf(t *testing.T, ctx context.Context, prefix, label string) string {
	t.Helper()
	js := `(() => { const r = [...document.querySelectorAll('[id^=` + jsString(prefix)[1:len(jsString(prefix))-1] + `]')]
		.find(r => /^` + prefix + `[0-9]+$/.test(r.id) && r.innerText.includes(` + jsString(label) + `));
		return r ? r.id : ""; })()`
	id, err := chromedp.Run(ctx, chromedp.Evaluate[string](js))
	if err != nil || id == "" {
		t.Fatalf("no row for %q (%v):\n%s", label, err, text(t, ctx))
	}
	return id
}
