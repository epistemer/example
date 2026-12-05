package e2e

import (
	"context"
	"encoding/json"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/inspector"
	"github.com/epistemer/example/internal/mailview"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

var (
	code = regexp.MustCompile(`sign-in code is ([0-9]{6})`)
	link = regexp.MustCompile(`https?://[^\s"<>]+[?&]token=[A-Za-z0-9_-]+`)
)

// browser returns a Chrome tab context that ends with the test.
func browser(t *testing.T) context.Context {
	t.Helper()
	opts := chromedp.DefaultExecAllocatorOptions[:]
	if os.Getenv("CONFAB_E2E_NO_SANDBOX") != "" {
		// GitHub's ubuntu-24.04 runners forbid the unprivileged user
		// namespaces Chrome's sandbox needs; the runner is thrown away.
		opts = append(opts, chromedp.NoSandbox,
			// A runner's /dev/shm can be small; Chrome then loses tabs.
			chromedp.Flag("disable-dev-shm-usage", true))
	}
	ctx, cancel := chromedp.NewExecAllocator(context.Background(), opts...)
	t.Cleanup(cancel)
	ctx, cancel = chromedp.NewContext(ctx)
	t.Cleanup(cancel)
	// A tab that dies leaves chromedp waiting on an element that will never
	// come, until the budget runs out and says nothing of why (TestTOTP,
	// 2026-12-05, 90 s of silence on a cold runner). Say it at once.
	tabCtx, tabCancel := context.WithCancel(ctx)
	ctx = tabCtx
	t.Cleanup(tabCancel)
	if err := chromedp.Listen(ctx, func(ev any) {
		if _, ok := ev.(*inspector.EventTargetCrashed); ok {
			t.Errorf("Chrome's tab crashed; nothing the app did")
			tabCancel()
		}
	}); err != nil {
		t.Fatalf("listening to the tab: %v", err)
	}
	if err := chromedp.Do(ctx, chromedp.Func(func(ctx context.Context, tg *chromedp.Target) error {
		_, err := cdp.Call(ctx, tg, inspector.Enable, cdp.Empty{})
		return err
	})); err != nil {
		t.Fatalf("watching the tab: %v", err)
	}
	// Three minutes a test: a cold CI runner took 20 s over one sign-in and a
	// whole TestTOTP ran out of 90 s with nothing wrong (2026-12-05).
	ctx, cancel = context.WithTimeout(ctx, 3*time.Minute)
	t.Cleanup(cancel)
	return ctx
}

// mail waits for the newest message in the dir transport's outbox that was
// written after since and has this subject, and returns it as a person reads
// it: each MIME part decoded by its own Content-Transfer-Encoding, the text
// part, then the HTML part (internal/mailview; the raw file is
// quoted-printable and a link copied from it is wrong, F81).
func mail(t *testing.T, a *app, subject string, since time.Time) string {
	t.Helper()
	m := mailMessage(t, a, subject, since)
	return m.Text + "\n" + m.HTML
}

// mailMessage is mail's decoded message itself.
func mailMessage(t *testing.T, a *app, subject string, since time.Time) mailview.Message {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		files, _ := filepath.Glob(filepath.Join(a.Dir, "outbox", "*.eml"))
		var best mailview.Message
		var found bool
		var bestTime time.Time
		for _, f := range files {
			fi, err := os.Stat(f)
			if err != nil || !fi.ModTime().After(since) || !fi.ModTime().After(bestTime) {
				continue
			}
			b, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			m, err := mailview.Parse(b)
			if err != nil || m.Subject != subject {
				continue
			}
			best, found, bestTime = m, true, fi.ModTime()
		}
		if found {
			return best
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("no %q message in the outbox", subject)
	return mailview.Message{}
}

// noMail reports whether no message was written after since (it waits a
// moment, so a message still being delivered shows).
func noMail(a *app, since time.Time) bool {
	time.Sleep(1500 * time.Millisecond)
	files, _ := filepath.Glob(filepath.Join(a.Dir, "outbox", "*.eml"))
	for _, f := range files {
		if fi, err := os.Stat(f); err == nil && fi.ModTime().After(since) {
			return false
		}
	}
	return true
}

// signIn signs the organiser in with the password and the emailed code.
func signIn(t *testing.T, ctx context.Context, a *app) {
	t.Helper()
	signInAs(t, ctx, a, a.Email, a.Password)
}

// signInAs signs a person in with their password and the emailed code, and
// leaves the browser on the page the sign-in sent them to.
func signInAs(t *testing.T, ctx context.Context, a *app, email, password string) {
	t.Helper()
	since := time.Now()
	// The first page Chrome loads on a cold runner sometimes goes away under
	// chromedp ("Could not find node with given id"); the sign-in starts again.
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		// (Not a child context with a timeout: cancelling one closes the tab.)
		err = chromedp.Do(ctx,
			chromedp.Navigate(a.URL+"/admin/sign-in"),
			chromedp.WaitVisible(`input[name=email]`),
			chromedp.SetValue(`input[name=email]`, email),
			chromedp.SetValue(`input[name=password]`, password),
			chromedp.Click(`form[action="/admin/sign-in"] button[type=submit]`),
			chromedp.WaitVisible(`input[name=code]`),
		)
		if err == nil || ctx.Err() != nil {
			break
		}
		t.Logf("sign-in attempt %d: %v", attempt+1, err)
	}
	if err != nil {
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
	waitFor(t, ctx, `!location.pathname.includes('/sign-in')`)
}

// linkIn is the first link with a token in a message.
func linkIn(t *testing.T, msg string) string {
	t.Helper()
	l := link.FindString(msg)
	if l == "" {
		t.Fatalf("no link in the message:\n%s", msg)
	}
	return l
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
		.find(r => /^` + prefix + `[A-Za-z0-9]+$/.test(r.id) && r.innerText.includes(` + jsString(label) + `));
		return r ? r.id : ""; })()`
	id, err := chromedp.Run(ctx, chromedp.Evaluate[string](js))
	if err != nil || id == "" {
		t.Fatalf("no row for %q (%v):\n%s", label, err, text(t, ctx))
	}
	return id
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

// globOutbox lists the dev transport's files.
func globOutbox(a *app) ([]string, error) { return filepath.Glob(filepath.Join(a.Dir, "outbox", "*")) }

// rawMail is the newest message with this subject as the file holds it,
// undecoded: what a person sees opening the .eml in a text editor.
func rawMail(t *testing.T, a *app, subject string, since time.Time) string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(a.Dir, "outbox", "*.eml"))
	var best string
	var bestTime time.Time
	for _, f := range files {
		fi, err := os.Stat(f)
		if err != nil || !fi.ModTime().After(since) || !fi.ModTime().After(bestTime) {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if m, err := mailview.Parse(b); err != nil || m.Subject != subject {
			continue
		}
		best, bestTime = string(b), fi.ModTime()
	}
	if best == "" {
		t.Fatalf("no raw %q message in the outbox", subject)
	}
	return best
}

// doWithin runs browser steps with a limit of their own, and when they fail
// says where the page was and what it showed: a test that ran out of its whole
// budget on a slow runner says nothing of the step that stuck (TestTOTP on
// 2026-12-05). The test's own context stays alive to be read afterwards.
func doWithin(t *testing.T, ctx context.Context, limit time.Duration, steps ...chromedp.Action[chromedp.Void]) {
	t.Helper()
	sub, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	if err := chromedp.Do(sub, steps...); err != nil {
		loc, _ := chromedp.Run(ctx, chromedp.Location())
		t.Fatalf("a step took more than %v or failed: %v\nat %s\n%s", limit, err, loc, text(t, ctx))
	}
}
