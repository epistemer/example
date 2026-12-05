package e2e

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// neozp roadmap I3, first part: two populations (staff and speakers) sign in
// through one auth; invitations and recovery arrive as mail whose links
// open a page that writes nothing, and a POST button that does the work
// (neozp D10).

const strongPassword = "correct horse battery staple 4719"

// choose selects the option of a select by its text.
func choose(t *testing.T, ctx context.Context, sel, text string) {
	t.Helper()
	js := `(() => { const s = document.querySelector(` + jsString(sel) + `); if (!s) return false;
		const o = [...s.options].find(o => o.text.trim() === ` + jsString(text) + `); if (!o) return false;
		s.value = o.value; s.dispatchEvent(new Event('change', {bubbles: true})); return true; })()`
	if ok, err := chromedp.Run(ctx, chromedp.Evaluate[bool](js)); err != nil || !ok {
		t.Fatalf("choose %q in %s: found=%v err=%v", text, sel, ok, err)
	}
}

// openLink follows an emailed link as a person does: the page it opens
// holds a button, and the button's POST does the work.
func openLink(t *testing.T, ctx context.Context, url, formAction string) {
	t.Helper()
	if err := chromedp.Do(ctx,
		chromedp.Navigate(url),
		chromedp.WaitVisible(`form[action="`+formAction+`"] button[type=submit]`),
	); err != nil {
		t.Fatal(err)
	}
}

// choosePassword is the page both an accepted invitation and a followed
// recovery link end on.
func choosePassword(t *testing.T, ctx context.Context, password string) {
	t.Helper()
	if err := chromedp.Do(ctx,
		chromedp.WaitVisible(`form[action="/admin/password"] input[name=password]`),
		chromedp.SendKeys(`form[action="/admin/password"] input[name=password]`, password),
		chromedp.Click(`form[action="/admin/password"] button[type=submit]`),
		chromedp.WaitVisible(`input[name=email]`),
	); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `location.pathname === '/admin/sign-in'`)
	// The flash that came with the redirect shows on the sign-in page.
	waitFor(t, ctx, `document.body.innerText.includes('The password is set. Sign in with it.')`)
}

func TestStaffInvitation(t *testing.T) {
	a := start(t)
	admin := browser(t)
	signIn(t, admin, a)

	since := time.Now()
	if err := chromedp.Do(admin, chromedp.Navigate(a.URL+"/admin/staff/invite"), chromedp.WaitVisible(`input[name=email]`)); err != nil {
		t.Fatal(err)
	}
	set(t, admin, `input[name=email]`, "grace@example.org")
	set(t, admin, `input[name=name]`, "Grace Hopper")
	choose(t, admin, `select[name=group]`, "Reviewers")
	if err := chromedp.Do(admin, chromedp.Click(`form[action="/admin/staff/invite"] button[type=submit]`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, admin, `document.body.innerText.includes('An invitation was sent to grace@example.org.')`)
	// Inviting the same address twice is refused.
	if err := chromedp.Do(admin, chromedp.Navigate(a.URL+"/admin/staff/invite"), chromedp.WaitVisible(`input[name=email]`)); err != nil {
		t.Fatal(err)
	}
	set(t, admin, `input[name=email]`, "grace@example.org")
	set(t, admin, `input[name=name]`, "Grace Again")
	choose(t, admin, `select[name=group]`, "Reviewers")
	if err := chromedp.Do(admin, chromedp.Click(`form[action="/admin/staff/invite"] button[type=submit]`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, admin, `document.body.innerText.includes('already has an account')`)

	// Grace opens the link in her own browser. Fetching it writes nothing:
	// a scanner that does can't use up the invitation.
	grace := browser(t)
	l := linkIn(t, mail(t, a, "You have been invited", since))
	for range 2 { // the GET twice changes nothing
		openLink(t, grace, l, "/admin/accept")
	}
	if err := chromedp.Do(grace, chromedp.Click(`form[action="/admin/accept"] button[type=submit]`)); err != nil {
		t.Fatal(err)
	}
	choosePassword(t, grace, strongPassword)
	signInAs(t, grace, a, "grace@example.org", strongPassword)
	waitFor(t, grace, `document.title === 'Dashboard'`)

	// A reviewer reads talks and can't change settings.
	if err := chromedp.Do(grace, chromedp.Navigate(a.URL+"/admin/talks"), chromedp.WaitVisible(`a.ui-link[href^="/admin/talks/"]`)); err != nil {
		t.Fatal(err)
	}
	if err := chromedp.Do(grace, chromedp.Navigate(a.URL+"/admin/settings"), chromedp.WaitVisible(`.ui-alert`)); err != nil {
		t.Fatal(err)
	}
	if s := text(t, grace); !strings.Contains(s, "Error 403") {
		t.Fatalf("a reviewer reached the settings:\n%s", s)
	}
	// The invitation is spent: the same link answers an error.
	late := browser(t)
	openLink(t, late, l, "/admin/accept")
	if err := chromedp.Do(late, chromedp.Click(`form[action="/admin/accept"] button[type=submit]`), chromedp.WaitVisible(`.ui-alert`)); err != nil {
		t.Fatal(err)
	}
}

func TestSpeakerPortal(t *testing.T) {
	a := start(t)
	admin := browser(t)
	signIn(t, admin, a)

	// The organiser invites Mei (speaker 3, whose talk is still submitted).
	since := time.Now()
	if err := chromedp.Do(admin, chromedp.Navigate(a.URL+"/admin/speakers"), chromedp.WaitVisible(`#speakers-row-3-actions`)); err != nil {
		t.Fatal(err)
	}
	rowAction(t, admin, "speakers-row-3", "Invite to the portal")
	waitFor(t, admin, `document.body.innerText.includes('The speaker was invited to the portal.')`)

	mei := browser(t)
	l := linkIn(t, mail(t, a, "You have been invited", since))
	openLink(t, mei, l, "/admin/accept")
	if err := chromedp.Do(mei, chromedp.Click(`form[action="/admin/accept"] button[type=submit]`)); err != nil {
		t.Fatal(err)
	}
	choosePassword(t, mei, strongPassword)
	signInAs(t, mei, a, "mei@example.org", strongPassword)
	// Her home is the portal, and it lists her talks only.
	waitFor(t, mei, `location.pathname === '/portal/'`)
	s := text(t, mei)
	if !strings.Contains(s, "Right to left, by design") || strings.Contains(s, "On call without tears") {
		t.Fatalf("the portal's list:\n%s", s)
	}

	// She edits her own talk.
	if err := chromedp.Do(mei, chromedp.Click(`a.ui-link[href="/portal/talks/3"]`), chromedp.WaitVisible(`input[name=title]`)); err != nil {
		t.Fatal(err)
	}
	set(t, mei, `input[name=title]`, "Right to left, by design (revised)")
	// The page arrived by a boosted swap: let htmx settle it before the click,
	// which lands where the button was a moment ago.
	waitFor(t, mei, `!document.querySelector('.htmx-request, .htmx-swapping, .htmx-settling, .htmx-added')`)
	time.Sleep(200 * time.Millisecond)
	// The save is a POST and a redirect, a new document: a marker on this
	// one says when the browser has left it, before the talk is read back.
	_, _ = chromedp.Run(mei, chromedp.Evaluate[bool](`(window.__before = true)`))
	if err := chromedp.Do(mei, chromedp.Click(`main form button[type=submit]`)); err != nil {
		t.Fatal(err)
	}
	// The toast shows for a moment, so the proof is the talk itself: load it
	// again until the saved title is there.
	waitFor(t, mei, `!window.__before`)
	saved := false
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(300 * time.Millisecond) {
		if err := chromedp.Do(mei, chromedp.Navigate(a.URL+"/portal/talks/3"), chromedp.WaitVisible(`input[name=title]`)); err != nil {
			t.Fatal(err)
		}
		if v, err := chromedp.Run(mei, chromedp.Value(`input[name=title]`)); err == nil && v == "Right to left, by design (revised)" {
			saved = true
			break
		}
	}
	if !saved {
		t.Fatalf("the title wasn't saved:\n%s", text(t, mei))
	}

	// Another speaker's talk answers as a talk that doesn't exist, to read
	// and to save; the admin and the API refuse her.
	for _, p := range []string{"/portal/talks/4", "/portal/talks/1", "/portal/talks/999"} {
		if err := chromedp.Do(mei, chromedp.Navigate(a.URL+p), chromedp.WaitVisible(`.ui-alert`)); err != nil {
			t.Fatal(err)
		}
		if got := text(t, mei); !strings.Contains(got, "Error 404") {
			t.Fatalf("%s: not a 404:\n%s", p, got)
		}
	}
	if status := post(t, mei, "/portal/talks/4", "title=Hijacked+title&abstract="+strings.Repeat("x", 60)+"&level=beginner&topics=go&duration=30"); status != 404 {
		t.Fatalf("saving another speaker's talk answered %d, not 404", status)
	}
	for _, p := range []string{"/admin/talks", "/admin/", "/admin/staff/invite"} {
		if err := chromedp.Do(mei, chromedp.Navigate(a.URL+p), chromedp.WaitVisible(`.ui-alert`)); err != nil {
			t.Fatal(err)
		}
		if got := text(t, mei); !strings.Contains(got, "Error 403") {
			t.Fatalf("%s: a speaker isn't refused:\n%s", p, got)
		}
	}
}

// post sends a form from the page, with its cookies, and returns the status.
func post(t *testing.T, ctx context.Context, path, body string) int {
	t.Helper()
	js := `fetch(` + jsString(path) + `, {method: 'POST', credentials: 'same-origin', redirect: 'manual',
		headers: {'Content-Type': 'application/x-www-form-urlencoded'}, body: ` + jsString(body) + `}).then(r => r.status)`
	n, err := chromedp.Run(ctx, chromedp.Evaluate[int](js, chromedp.EvalAwaitPromise))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRecovery(t *testing.T) {
	a := start(t)
	b := browser(t)

	// An unknown address gets the answer a known one does, and no mail.
	since := time.Now()
	recoverFor := func(email string) {
		if err := chromedp.Do(b, chromedp.Navigate(a.URL+"/admin/sign-in"), chromedp.WaitVisible(`input[name=email]`)); err != nil {
			t.Fatal(err)
		}
		if err := chromedp.Do(b, chromedp.Click(`a[href="/admin/recover"]`), chromedp.WaitVisible(`form[action="/admin/recover"] input[name=email]`)); err != nil {
			t.Fatal(err)
		}
		if err := chromedp.Do(b,
			chromedp.SendKeys(`form[action="/admin/recover"] input[name=email]`, email),
			chromedp.Click(`form[action="/admin/recover"] button[type=submit]`),
		); err != nil {
			t.Fatal(err)
		}
		waitFor(t, b, `document.body.innerText.includes('If that address has an account')`)
	}
	recoverFor("nobody@example.org")
	if !noMail(a, since) {
		t.Fatal("an unknown address was sent mail")
	}

	// Ada recovers: the link's page writes nothing, its button sets a new
	// password, and the old password stops working.
	since = time.Now()
	recoverFor(a.Email)
	l := linkIn(t, mail(t, a, "Reset your password", since))
	openLink(t, b, l, "/admin/recover/link")
	if err := chromedp.Do(b, chromedp.Click(`form[action="/admin/recover/link"] button[type=submit]`)); err != nil {
		t.Fatal(err)
	}
	// A password the checker refuses leaves the flow as it was.
	if err := chromedp.Do(b,
		chromedp.WaitVisible(`form[action="/admin/password"] input[name=password]`),
		chromedp.SendKeys(`form[action="/admin/password"] input[name=password]`, "password"),
		chromedp.Click(`form[action="/admin/password"] button[type=submit]`),
		chromedp.WaitVisible(`.ui-field-error, .ui-alert`),
	); err != nil {
		t.Fatal(err)
	}
	choosePassword(t, b, strongPassword)

	c := browser(t)
	signInAs(t, c, a, a.Email, strongPassword)
	waitFor(t, c, `document.title === 'Dashboard'`)
	// The old password is refused.
	d := browser(t)
	if err := chromedp.Do(d,
		chromedp.Navigate(a.URL+"/admin/sign-in"),
		chromedp.WaitVisible(`input[name=email]`),
		chromedp.SendKeys(`input[name=email]`, a.Email),
		chromedp.SendKeys(`input[name=password]`, a.Password),
		chromedp.Click(`form[action="/admin/sign-in"] button[type=submit]`),
		chromedp.WaitVisible(`.ui-alert`),
	); err != nil {
		t.Fatal(err)
	}
}

// invite sends a staff invitation from the signed-in browser.
func invite(t *testing.T, ctx context.Context, a *app, email, name, group string) {
	t.Helper()
	if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/staff/invite"), chromedp.WaitVisible(`input[name=email]`)); err != nil {
		t.Fatal(err)
	}
	set(t, ctx, `input[name=email]`, email)
	set(t, ctx, `input[name=name]`, name)
	choose(t, ctx, `select[name=group]`, group)
	if err := chromedp.Do(ctx, chromedp.Click(`form[action="/admin/staff/invite"] button[type=submit]`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `document.body.innerText.includes('An invitation was sent to `+email+`.')`)
}

// TestPendingInvitations is F76: an invitation that isn't accepted can be sent
// again or withdrawn; one that is accepted can't be withdrawn.
func TestPendingInvitations(t *testing.T) {
	a := start(t)
	admin := browser(t)
	signIn(t, admin, a)

	invite(t, admin, a, "pat@example.org", "Pat Pending", "Reviewers")
	pending := func() string {
		t.Helper()
		if err := chromedp.Do(admin, chromedp.Navigate(a.URL+"/admin/staff/pending"), chromedp.WaitVisible(`.ui-page-title`)); err != nil {
			t.Fatal(err)
		}
		return text(t, admin)
	}
	if s := pending(); !strings.Contains(s, "Pat Pending") || !strings.Contains(s, "pat@example.org") {
		t.Fatalf("the invitation isn't listed:\n%s", s)
	}

	// Send it again: a second message, and a link that works.
	again := time.Now()
	if err := chromedp.Do(admin, chromedp.Click(`form[action$="/reinvite"] button[type=submit]`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, admin, `document.body.innerText.includes('The invitation was sent again to pat@example.org.')`)
	l := linkIn(t, mail(t, a, "You have been invited", again))

	// Withdraw it (after the confirmation): the row and the account go, and
	// the address can be invited again.
	if err := chromedp.Do(admin,
		chromedp.Click(`form[action$="/remove"] button[type=submit]`),
		chromedp.WaitVisible(`#ui-confirm button[value=confirm]`),
		chromedp.Click(`#ui-confirm button[value=confirm]`),
	); err != nil {
		t.Fatal(err)
	}
	waitFor(t, admin, `document.body.innerText.includes('The invitation to pat@example.org was withdrawn.')`)
	if s := text(t, admin); strings.Contains(s, "Pat Pending") {
		t.Fatalf("the withdrawn invitation is still listed:\n%s", s)
	}
	// Its link no longer opens anything: the account is gone.
	late := browser(t)
	openLink(t, late, l, "/admin/accept")
	if err := chromedp.Do(late, chromedp.Click(`form[action="/admin/accept"] button[type=submit]`), chromedp.WaitVisible(`.ui-alert`)); err != nil {
		t.Fatal(err)
	}
	invite(t, admin, a, "pat@example.org", "Pat Again", "Reviewers")

	// Once the invitee has chosen a password, the invitation can't be
	// withdrawn: the row isn't listed and a posted removal is refused.
	since := time.Now()
	invite(t, admin, a, "sam@example.org", "Sam Accepting", "Reviewers")
	pending()
	removal, err := chromedp.Run(admin, chromedp.Evaluate[string](`(() => {
		const card = [...document.querySelectorAll('.ui-card')].find(c => c.innerText.includes('Sam Accepting'));
		const f = card && card.querySelector('form[action$="/remove"]');
		return f ? f.getAttribute('action') : ''; })()`))
	if err != nil || removal == "" {
		t.Fatalf("no removal form for Sam: %q %v", removal, err)
	}
	sam := browser(t)
	openLink(t, sam, linkIn(t, mail(t, a, "You have been invited", since)), "/admin/accept")
	if err := chromedp.Do(sam, chromedp.Click(`form[action="/admin/accept"] button[type=submit]`)); err != nil {
		t.Fatal(err)
	}
	choosePassword(t, sam, strongPassword)
	s := pending()
	if strings.Contains(s, "Sam Accepting") || !strings.Contains(s, "Pat Again") {
		t.Fatalf("an accepted invitation is listed, or a pending one isn't:\n%s", s)
	}
	status, err := chromedp.Run(admin, chromedp.Evaluate[int](
		`fetch(`+jsString(removal)+`, {method: 'POST'}).then(r => r.status)`, chromedp.EvalAwaitPromise))
	if err != nil || status != 409 {
		t.Fatalf("withdrawing an accepted invitation answered %d (%v), want 409", status, err)
	}
	// Sam still signs in.
	signInAs(t, sam, a, "sam@example.org", strongPassword)
	waitFor(t, sam, `document.title === 'Dashboard'`)
}

// TestInvitationLinkAsMailed follows the invitation link exactly as the mail
// has it, the way a person does (epistemer, 2026-12-05: "the token is always
// invalid"). The dir transport's .eml is quoted-printable, so the file shows
// the link as ".../accept?token=3D<token>", with its host cut by a soft line
// break. A mail client decodes that; a person who copies from the raw file
// sends "3D<token>", which is refused, and so is the "=3D" form. Both parts
// of the message, the text and the HTML's href, carry the same working link.
func TestInvitationLinkAsMailed(t *testing.T) {
	a := start(t)
	admin := browser(t)
	signIn(t, admin, a)

	since := time.Now()
	if err := chromedp.Do(admin, chromedp.Navigate(a.URL+"/admin/staff/invite"), chromedp.WaitVisible(`input[name=email]`)); err != nil {
		t.Fatal(err)
	}
	set(t, admin, `input[name=email]`, "margaret@example.org")
	set(t, admin, `input[name=name]`, "Margaret Hamilton")
	choose(t, admin, `select[name=group]`, "Reviewers")
	if err := chromedp.Do(admin, chromedp.Click(`form[action="/admin/staff/invite"] button[type=submit]`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, admin, `document.body.innerText.includes('An invitation was sent to margaret@example.org.')`)

	msg := mailMessage(t, a, "You have been invited", since)
	links := msg.Links()
	if len(links) != 1 {
		t.Fatalf("the invitation should carry one link, in its text and its HTML alike; got %q", links)
	}
	good := links[0]
	if !strings.HasPrefix(good, a.URL+"/admin/accept?token=") {
		t.Fatalf("the link doesn't point at the app: %s (app at %s)", good, a.URL)
	}

	// What the raw file shows is not a link that works.
	raw := rawMail(t, a, "You have been invited", since)
	if !strings.Contains(raw, "token=3D") {
		t.Fatalf("the raw message no longer shows the quoted-printable form this test describes:\n%s", raw)
	}
	token := strings.TrimPrefix(good, a.URL+"/admin/accept?token=")
	for _, wrong := range []string{"3D" + token, "=3D" + token} {
		person := browser(t)
		openLink(t, person, a.URL+"/admin/accept?token="+wrong, "/admin/accept")
		if err := chromedp.Do(person, chromedp.Click(`form[action="/admin/accept"] button[type=submit]`), chromedp.WaitVisible(`.ui-alert`)); err != nil {
			t.Fatal(err)
		}
		if s := text(t, person); !strings.Contains(s, "wrong, used or expired") {
			t.Errorf("a token copied from the raw file (%.12s…) wasn't refused:\n%s", wrong, s)
		}
	}

	// The link as the mail has it works: accept, choose a password, sign in.
	person := browser(t)
	openLink(t, person, good, "/admin/accept")
	if err := chromedp.Do(person, chromedp.Click(`form[action="/admin/accept"] button[type=submit]`)); err != nil {
		t.Fatal(err)
	}
	choosePassword(t, person, strongPassword)
	signInAs(t, person, a, "margaret@example.org", strongPassword)
	waitFor(t, person, `document.title === 'Dashboard'`)
}
