package e2e

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// TestOrganiserFlow is neozp roadmap I2's browser test: an organiser signs
// in (password and emailed code), creates an event, publishes it from the
// list, and reviews a talk. The publish and review are htmx requests: a
// PATCH and a POST that swap one row and raise a toast.
func TestOrganiserFlow(t *testing.T) {
	a := start(t)
	ctx := browser(t)

	t.Run("sign in", func(t *testing.T) {
		signIn(t, ctx, a)
		waitFor(t, ctx, `document.title === 'Dashboard'`)
	})

	t.Run("create an event", func(t *testing.T) {
		if err := chromedp.Do(ctx,
			chromedp.Navigate(a.URL+"/admin/events/new"),
			chromedp.WaitVisible(`input[name=name]`),
		); err != nil {
			t.Fatal(err)
		}
		set(t, ctx, `input[name=name]`, "E2E Conf")
		set(t, ctx, `input[name=slug]`, "e2e-conf")
		set(t, ctx, `textarea[name=summary]`, "Made by the browser test.")
		set(t, ctx, `select[name=status]`, "draft")
		set(t, ctx, `input[name=starts_on]`, "2027-05-10")
		set(t, ctx, `input[name=ends_on]`, "2027-05-11")
		set(t, ctx, `input[name=capacity]`, "120")
		// An online event takes no venue: the script disables its fields.
		if err := chromedp.Do(ctx, chromedp.Click(`input[name=online]`)); err != nil {
			t.Fatal(err)
		}
		set(t, ctx, `input[name="tiers[0].price"]`, "49.00")
		set(t, ctx, `input[name="tiers[0].quantity"]`, "100")
		if err := chromedp.Do(ctx, chromedp.Click(`main form button[type=submit]`)); err != nil {
			t.Fatal(err)
		}
		waitFor(t, ctx, `location.pathname.endsWith('/edit')`)
		// The toast comes with the page the redirect lands on, and a script
		// shows it, so look until it is there.
		waitFor(t, ctx, `document.body.innerText.includes('The event was created.')`)
	})

	t.Run("publish it from the list", func(t *testing.T) {
		if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/events"), chromedp.WaitVisible(`a.ui-link[href$="/edit"]`)); err != nil {
			t.Fatal(err)
		}
		row := eventRow(t, ctx, "E2E Conf")
		if got := rowText(ctx, row); !strings.Contains(got, "Draft") {
			t.Fatalf("a new event isn't a draft: %q", got)
		}
		rowAction(t, ctx, row, "Publish")
		waitFor(t, ctx, `document.body.innerText.includes('The event was published.')`)
		deadline := time.Now().Add(10 * time.Second)
		for !strings.Contains(rowText(ctx, row), "Published") {
			if time.Now().After(deadline) {
				t.Fatalf("the row didn't change: %q", rowText(ctx, row))
			}
			time.Sleep(150 * time.Millisecond)
		}
		// The public page answers without signing in.
		resp, err := http.Get(a.URL + "/admin/e/e2e-conf")
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("the public page answered %s", resp.Status)
		}
	})

	t.Run("review a talk", func(t *testing.T) {
		if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/talks"), chromedp.WaitVisible(`a.ui-link[href^="/admin/talks/"]`)); err != nil {
			t.Fatal(err)
		}
		row := talkRow(t, ctx, "On call without tears")
		if got := rowText(ctx, row); !strings.Contains(got, "Submitted") {
			t.Fatalf("the seeded talk isn't submitted: %q", got)
		}
		rowAction(t, ctx, row, "Accept")
		deadline := time.Now().Add(10 * time.Second)
		for !strings.Contains(rowText(ctx, row), "Accepted") {
			if time.Now().After(deadline) {
				t.Fatalf("the row didn't change: %q", rowText(ctx, row))
			}
			time.Sleep(150 * time.Millisecond)
		}
	})
}

// TestSpeakerProfile covers the detail page (neozp roadmap I2): tabs, each
// its own route, and a table embedded in one of them whose search swaps only
// its results.
func TestSpeakerProfile(t *testing.T) {
	a := start(t)
	ctx := browser(t)
	signIn(t, ctx, a)

	if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/speakers"), chromedp.WaitVisible(`a.ui-link[href$="/profile"]`)); err != nil {
		t.Fatal(err)
	}
	// The name links to the profile, which opens on the overview.
	if err := chromedp.Do(ctx, chromedp.Click(`a.ui-link[href$="/profile"]`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `location.pathname.endsWith('/profile')`)
	waitFor(t, ctx, `!!document.querySelector('.ui-detail-list, dl')`)
	s := text(t, ctx)
	for _, want := range []string{"Overview", "Email", "Country", "Biography"} {
		if !strings.Contains(s, want) {
			t.Errorf("the overview lacks %q:\n%s", want, s)
		}
	}

	// The Talks tab is the same page with a table of this speaker's talks.
	if err := chromedp.Do(ctx, chromedp.Click(`a[href$="/talks"][role=tab], .ui-tabs a[href$="/talks"]`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `location.pathname.endsWith('/talks') && !!document.querySelector('#speaker-talks-results, [id^=speaker-talks-row-]')`)
	rows, err := chromedp.Run(ctx, chromedp.Evaluate[int](`document.querySelectorAll('[id^=speaker-talks-row-]').length`))
	if err != nil || rows == 0 {
		t.Fatalf("no talks in the embedded table (%d rows): %v\n%s", rows, err, text(t, ctx))
	}
	// Every row is this speaker's: the first talk's speaker isn't offered.
	if strings.Contains(text(t, ctx), "Speaker Name") {
		t.Error("the embedded table still has a speaker column")
	}

	// Searching swaps the results and keeps the tab's URL and tabs.
	before := rows
	set(t, ctx, `#speaker-talks input[name=q]`, "zzzz-no-such-talk")
	if err := chromedp.Do(ctx, chromedp.Click(`#speaker-talks-search`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `document.querySelectorAll('[id^=speaker-talks-row-]').length === 0`)
	if before == 0 {
		t.Fatal("unreachable")
	}
	if got := text(t, ctx); !strings.Contains(got, "Overview") {
		t.Errorf("the tabs went with the swap:\n%s", got)
	}
}

// TestSpeakerLocaleForm is F61: a speaker's language of mail is a select of
// the translator's locales on the speaker form, and it is kept.
func TestSpeakerLocaleForm(t *testing.T) {
	a := start(t)
	ctx := browser(t)
	signIn(t, ctx, a)

	if err := chromedp.Do(ctx, chromedp.Navigate(a.URL+"/admin/speakers/new"), chromedp.WaitVisible(`select[name=locale]`)); err != nil {
		t.Fatal(err)
	}
	opts, err := chromedp.Run(ctx, chromedp.Evaluate[string](
		`[...document.querySelectorAll('select[name=locale] option')].map(o => o.value).join(',')`))
	if err != nil || !strings.Contains(opts, "ar") || !strings.Contains(opts, "en") {
		t.Fatalf("the locale choices: %q (%v)", opts, err)
	}
	set(t, ctx, `input[name=name]`, "Noor Locale")
	set(t, ctx, `input[name=email]`, "noor@example.org")
	set(t, ctx, `input[name=country]`, "EG")
	set(t, ctx, `select[name=locale]`, "ar")
	if err := chromedp.Do(ctx,
		chromedp.Click(`input[name=consent]`),
		chromedp.Click(`main form button[type=submit]`),
	); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, `document.body.innerText.includes('The speaker was saved.')`)
	// Saved: the edit form that the redirect landed on shows it.
	waitFor(t, ctx, `document.querySelector('select[name=locale]').value === 'ar'`)
}
